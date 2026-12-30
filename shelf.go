package main

import (
	"bufio"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"golang.org/x/image/draw"
)

// ---- what is on the shelves ----

type shelf struct {
	name  string
	games []game
	genre bool // L2/R2 stop here
}

var arcadeTitles = map[string]string{
	"kof98": "The King of Fighters '98", "kof2002": "The King of Fighters 2002", "samsho2": "Samurai Shodown II",
	"blazstar": "Blazing Star", "pulstar": "Pulstar", "progear": "Progear", "19xx": "19XX: The War Against Destiny",
	"1944": "1944: The Loop Master",
}

var (
	packNumber = regexp.MustCompile(`^(\d{3} |\d+\) )`)
	brackets   = regexp.MustCompile(`\s*[\(\[][^)\]]*[\)\]]`)
	theAtEnd   = regexp.MustCompile(`^(.*), (The|A)\b(.*)$`)
)

func cleanTitle(file string) string {
	s := strings.TrimSuffix(file, filepath.Ext(file))
	if t := arcadeTitles[s]; t != "" {
		return t
	}
	s = brackets.ReplaceAllString(packNumber.ReplaceAllString(s, ""), "")
	s = strings.TrimPrefix(s, "RPG ")
	s, _, _ = strings.Cut(s, " ~ ") // other names of the same game
	s = theAtEnd.ReplaceAllString(s, "$2 $1$3")
	return strings.Join(strings.Fields(strings.ReplaceAll(s, " - ", ": ")), " ")
}

func loadShelves(suggested []game) (out []shelf) {
	titles := map[string]game{}
	for _, g := range suggested {
		titles[g.path] = g
	}
	mk := func(rel string) game {
		if g, ok := titles[rel]; ok {
			return g
		}
		return game{path: rel, title: cleanTitle(filepath.Base(rel))}
	}
	list := func(file string) (gs []game) {
		for _, l := range strings.Split(readStr(file), "\n") {
			rel := strings.TrimPrefix(strings.TrimSpace(strings.SplitN(l, "\t", 2)[0]), "/Roms/")
			if rel != "" && exists(filepath.Join(root, "Roms", rel)) {
				gs = append(gs, mk(rel))
			}
		}
		return
	}
	// The same game can be on the card as .zip and .gba: keep one, preferring the suggested file.
	unique := func(gs []game) (u []game) {
		at := map[string]int{}
		for _, g := range gs {
			k := g.folder() + "|" + strings.ToLower(g.title)
			if i, dup := at[k]; !dup {
				at[k] = len(u)
				u = append(u, g)
			} else if g.hook != "" {
				u[i] = g
			}
		}
		return
	}
	byTitle := func(gs []game) []game {
		sort.SliceStable(gs, func(a, b int) bool { return strings.ToLower(gs[a].title) < strings.ToLower(gs[b].title) })
		return gs
	}
	add := func(name string, gs []game, genre bool) {
		if len(gs) > 0 {
			out = append(out, shelf{name, gs, genre})
		}
	}

	add("Recent", unique(list(filepath.Join(root, ".userdata/shared/.minui/recent.txt"))), false)
	cols, _ := filepath.Glob(filepath.Join(root, "Collections/*.txt"))
	name := func(f string) string { return strings.TrimSuffix(filepath.Base(f), ".txt") }
	first := map[string]int{"Racing": -2, "Must Play": -1}
	sort.SliceStable(cols, func(a, b int) bool { return first[name(cols[a])] < first[name(cols[b])] })
	for _, f := range cols {
		if !strings.HasPrefix(filepath.Base(f), ".") {
			add(name(f), byTitle(unique(list(f))), name(f) != "Must Play")
		}
	}

	systems := map[string][]game{}
	for _, rel := range cardFiles() {
		if g := mk(rel); strings.Contains(g.folder(), " (") {
			systems[g.system()] = append(systems[g.system()], g)
		}
	}
	var names []string
	for n := range systems {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		add(n, byTitle(unique(systems[n])), false)
	}
	return
}

// ---- covers, loaded in the background ----

const coverW, coverH = 340, 360

type covers struct {
	mu   sync.Mutex
	got  map[string]*photo
	want []game
	wake chan struct{}
	load func(game) *photo
	most int // more than this are not kept
}

func newCovers(load func(game) *photo) *covers {
	c := &covers{got: map[string]*photo{}, wake: make(chan struct{}, 1), load: load, most: 100}
	for i := 0; i < 2; i++ {
		go c.work()
	}
	return c
}

// need asks for these games' covers, nearest first, and drops far-away ones.
func (c *covers) need(gs []game) {
	c.mu.Lock()
	c.want = gs
	if len(c.got) > c.most {
		keep := map[string]bool{}
		for _, g := range gs {
			keep[g.path] = true
		}
		for p := range c.got {
			if !keep[p] {
				delete(c.got, p)
			}
		}
	}
	c.mu.Unlock()
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

func (c *covers) next() (game, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, g := range c.want {
		if _, ok := c.got[g.path]; !ok {
			c.got[g.path] = nil // claimed
			return g, true
		}
	}
	return game{}, false
}

func (c *covers) work() {
	for range c.wake {
		for {
			g, ok := c.next()
			if !ok {
				break
			}
			t := c.load(g)
			c.mu.Lock()
			c.got[g.path] = t
			c.mu.Unlock()
		}
	}
}

func (c *covers) get(g game) *photo {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.got[g.path]
}

// coverPicture is the cover as large as fits in w and h, or nil.
func coverPicture(g game, wide, high int) (img *image.RGBA) {
	if f, err := os.Open(g.art()); err == nil {
		art, err := png.Decode(bufio.NewReader(f))
		f.Close()
		if err == nil && art.Bounds().Dx() > 0 && art.Bounds().Dy() > 0 {
			w, h := wide, art.Bounds().Dy()*wide/art.Bounds().Dx()
			if h > high {
				w, h = art.Bounds().Dx()*high/art.Bounds().Dy(), high
			}
			img = image.NewRGBA(image.Rect(0, 0, max(w, 1), max(h, 1)))
			draw.ApproxBiLinear.Scale(img, img.Bounds(), art, art.Bounds(), draw.Over, nil)
		}
	}
	return
}

func loadCover(g game) *photo {
	img := coverPicture(g, coverW, coverH)
	if img == nil { // no art: a card with the title on it
		img = image.NewRGBA(image.Rect(0, 0, 260, 340))
		draw.Draw(img, img.Bounds(), image.NewUniform(color.RGBA{2, 30, 14, 255}), image.Point{}, draw.Src)
		y := 60
		for _, l := range wrap(face(body), g.title, 220) {
			text(img, face(body), green, 20, y, l)
			y += 34
		}
	}
	b := img.Bounds()
	t := &photo{w: b.Dx(), h: b.Dy(), pix: make([]uint32, b.Dx()*b.Dy())}
	for x := 0; x < t.w; x++ {
		for y := 0; y < t.h; y++ {
			p := img.Pix[y*img.Stride+x*4:]
			if x < 3 || y < 3 || x >= t.w-3 || y >= t.h-3 {
				p = []uint8{dim.R, dim.G, dim.B} // thin frame
			}
			t.pix[x*t.h+y] = bgra(int(vivid[p[0]]), int(vivid[p[1]]), int(vivid[p[2]]))
		}
	}
	return t
}

// ---- drawing ----

type frame []uint32 // W*H pixels in the screen's own order

func bgra(r, g, b int) uint32 { return 0xff000000 | uint32(r)<<16 | uint32(g)<<8 | uint32(b) }

// Pictures look like those on an old television: every fourth line is dark, as on the rest of the
// screen, and every spot shines most in one of the three colours. That takes light away, so vivid
// adds some first, once, when a picture is loaded.
var vivid = func() (t [256]uint8) {
	for l := range t {
		t[l] = uint8(min(255, 1.2*255*math.Pow(float64(l)/255, 0.85)))
	}
	return
}()

var spotDim = [3]uint32{0x00ffff, 0xff00ff, 0xffff00} // what shines less there

// tubeSpot is a pixel in a column with this spotDim, and tubeLine is what row y makes of it.
func tubeSpot(p, less uint32) uint32 { return p - p&less>>2&0x3f3f3f }

func tubeLine(p uint32, y int) uint32 {
	switch y % 4 {
	case 0:
		return 0xff000502 | p>>1&0x7f7f7f
	case 2:
		return 0xff000803 | p
	}
	return 0xff000803 | p - p>>4&0x0f0f0f
}

// tube puts a picture on the screen that way.
func tube(img, pic *image.RGBA) {
	for y := pic.Rect.Min.Y; y < pic.Rect.Max.Y; y++ {
		for x := pic.Rect.Min.X; x < pic.Rect.Max.X; x++ {
			p, q := pic.Pix[pic.PixOffset(x, y):], img.Pix[img.PixOffset(x, y):]
			c := tubeLine(tubeSpot(bgra(int(vivid[p[0]]), int(vivid[p[1]]), int(vivid[p[2]])), spotDim[x%3]), y)
			q[0], q[1], q[2] = uint8(c>>16), uint8(c>>8), uint8(c)
		}
	}
}

func scan(y int) int {
	if y%4 == 0 {
		return 1
	}
	return 0
}

func (f frame) put(img *image.RGBA, top int) {
	for y := 0; y < img.Rect.Dy(); y++ {
		for x := 0; x < W; x++ {
			p := img.Pix[y*img.Stride+x*4:]
			r, g, b := int(p[0]), int(p[1]), int(p[2])
			if scan(y+top) == 1 {
				r, g, b = r/3*2, g/3*2, b/3*2
			}
			f[(y+top)*W+x] = bgra(r, g, b)
		}
	}
}

func strip(h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, W, h))
	draw.Draw(img, img.Bounds(), image.NewUniform(black), image.Point{}, draw.Src)
	return img
}

const (
	horizon = 314.0 // eye level
	floor   = 170.0 // covers stand this far below eye level
	depth   = 900.0
)

// parallel splits 0..n over the four cores.
func parallel(n int, do func(from, to int)) {
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			do(i*n/4, (i+1)*n/4)
		}()
	}
	wg.Wait()
}

// The covers live in rows bandTop..bandTop+bandH. They are drawn
// one screen column after another, which suits the shape, in strips that fit the CPU cache.
const bandTop, bandH, stripW = 104, 472, 16

type band [stripW * bandH]uint32

// drawCover draws the part of a cover p places from the middle that is in the strip from this column on.
func (f *band) drawCover(t *photo, p float64, from int) {
	a := math.Max(-1, math.Min(1, p))
	xo := a*265 + (p-a)*88
	z0 := depth + math.Abs(a)*190
	sin, cos := math.Sincos(a * 65 * math.Pi / 180)
	light := uint32(256 * (1 - 0.42*math.Abs(a)) * math.Max(0, 1-math.Max(0, math.Abs(p)-3)*0.2))
	half := float64(t.w) / 2
	edge := func(u float64) float64 { return W/2 + depth*(xo+u*cos)/(z0-u*sin) }
	x0, x1 := edge(-half), edge(half)
	for x := max(from, int(math.Ceil(x0))); x < min(from+stripW, int(math.Ceil(x1))); x++ {
		s := (float64(x) - W/2) / depth
		u := (s*z0 - xo) / (cos + s*sin)
		col := int(u + half)
		if col < 0 || col >= t.w {
			continue
		}
		scale := depth / (z0 - u*sin)
		src := t.pix[col*t.h : (col+1)*t.h]
		bottom := horizon - bandTop + floor*scale
		top := bottom - float64(t.h)*scale
		dv := int(65536 / scale)
		y := max(0, int(math.Ceil(top)))
		v := int((float64(y) - top) * 65536 / scale)
		dst := f[(x-from)*bandH+y : (x-from+1)*bandH]
		n := min(len(dst), (t.h<<16-v+dv-1)/dv)
		for i := range dst[:n] {
			dst[i] = dimmed(src[v>>16], light)
			v += dv
		}
		dst = dst[n:]
		v = (t.h - 1) << 16
		for i := range dst[:min(90, len(dst), v/dv)] { // reflection
			dst[i] = dimmed(src[v>>16], light*uint32(90-i)>>8)
			v -= dv
		}
	}
}

// dimmed is a pixel at a of 256 parts of its brightness.
func dimmed(p, a uint32) uint32 {
	return (p&0xff00ff*a>>8)&0xff00ff | (p&0xff00*a>>8)&0xff00
}

// paint puts the strip on the page, through the tube, four rows at a time.
func (f *band) paint(page []uint32, from int) {
	var rows [4][stripW]uint32
	for y := 0; y < bandH; y += 4 { // bandTop is a multiple of 4 too
		for i := range stripW {
			c, less := (*[4]uint32)(f[i*bandH+y:]), spotDim[(from+i)%3]
			rows[0][i] = tubeLine(tubeSpot(c[0], less), 0)
			rows[1][i] = tubeLine(tubeSpot(c[1], less), 1)
			rows[2][i] = tubeLine(tubeSpot(c[2], less), 2)
			rows[3][i] = tubeLine(tubeSpot(c[3], less), 3)
		}
		for i := range rows {
			copy(page[(bandTop+y+i)*W+from:], rows[i][:])
		}
	}
}

func pathName(s string) string {
	return strings.ReplaceAll(strings.ToLower(strings.ReplaceAll(s, "'", "")), " ", "_")
}

type browser struct {
	shelves    []shelf
	at         int   // shelf
	sel        []int // chosen game on each shelf
	pos        float64
	art        *covers
	back       frame   // everything except the covers
	buf        [4]band // one for each core
	version    int     // goes up when the text changes
	backFor    [2]int
	backBat    status
	captions   chan caption
	captionDue bool
}

func newBrowser(gs []game) *browser {
	b := &browser{shelves: loadShelves(gs), art: newCovers(loadCover), back: make(frame, W*H), backFor: [2]int{-1, -1}, captions: make(chan caption, 64)}
	b.sel = make([]int, len(b.shelves))
	return b
}

func (b *browser) cur() game { return b.shelves[b.at].games[b.sel[b.at]] }

func (b *browser) askForCovers() {
	gs, s := b.shelves[b.at].games, b.sel[b.at]
	var want []game
	for d := 0; d <= 12; d++ {
		if s+d < len(gs) {
			want = append(want, gs[s+d])
		}
		if d > 0 && s-d >= 0 {
			want = append(want, gs[s-d])
		}
	}
	b.art.need(want)
}

func (b *browser) drawBack(bat status) {
	key := [2]int{b.at, b.sel[b.at]}
	if key == b.backFor && bat == b.backBat {
		return
	}
	sh := b.shelves[b.at]
	if b.backFor[0] != b.at || bat != b.backBat {
		blank := black
		for y := 0; y < H; y++ {
			c := bgra(int(blank.R), int(blank.G), int(blank.B))
			for x := 0; x < W; x++ {
				b.back[y*W+x] = c
			}
		}
		top := strip(104)
		header(top, "encore:~/", pathName(sh.name), "$ ls", bat)
		if b.at > 0 {
			text(top, face(small), dim, margin, 92, "[Up] "+b.shelves[b.at-1].name)
		}
		if b.at < len(b.shelves)-1 {
			down := "[Down] " + b.shelves[b.at+1].name
			text(top, face(small), dim, W-margin-measure(small, down), 92, down)
		}
		b.back.put(top, 0)

		foot := strip(60)
		hints(foot, baseline-696, [][2]string{{"[A]", "play"}, {"[B]", "back"}, {"[L1/R1]", "jump"}, {"[L2/R2]", "genre"}, {"[Start]", "system"}})
		b.back.put(foot, 696)
		b.version++
	}
	b.backFor, b.backBat = key, bat
	b.captionDue = true
	g, info := b.cur(), fmt.Sprintf("%d of %d   %s", b.sel[b.at]+1, len(sh.games), b.cur().system())
	go func() { b.captions <- caption{key, drawCaption(g.title, info)} }()
}

type caption struct {
	key [2]int
	pix frame // W wide, captionH high
}

const captionTop, captionH = 576, 112

// fitLine makes a title fit on one line: smaller if needed, then cut short.
func fitLine(title string) (float64, string) {
	const room = W - 2*margin - 30
	if measure(large, title) <= room {
		return large, title
	}
	for r := []rune(title); measure(medium, title) > room; {
		r = r[:len(r)-1]
		title = strings.TrimRight(string(r), " :-") + "..."
	}
	return medium, title
}

// drawCaption takes a few frames' worth of time, so it runs beside the animation.
func drawCaption(title, info string) frame {
	mid := strip(captionH)
	size, title := fitLine(title)
	x := (W - measure(size, title)) / 2
	cursor(mid, text(mid, face(size), bright, x, 50, title), 50, size)
	text(mid, face(small), dim, (W-measure(small, info))/2, 92, info)
	full := make(frame, W*captionH)
	full.put(mid, 0) // captionTop is a multiple of 4, so the scanlines line up
	return full
}

// newCaption puts a finished caption in place. It reports whether there was one.
func (b *browser) newCaption() bool {
	select {
	case c := <-b.captions:
		if c.key != b.backFor {
			return false
		}
		copy(b.back[captionTop*W:], c.pix)
		b.captionDue = false
		b.version++
		return true
	default:
		return false
	}
}

// draw puts the current view on a page. have is the text version already on that page.
func (b *browser) draw(bat status, page []uint32, have int) int {
	b.drawBack(bat)
	gs := b.shelves[b.at].games
	mid := int(math.Round(b.pos))
	type placed struct {
		t *photo
		p float64
	}
	var row []placed // far ones first, so near ones cover them
	for d := 7; d >= 0; d-- {
		for _, i := range []int{mid - d, mid + d} {
			if i < 0 || i >= len(gs) || (d == 0 && len(row) > 0 && row[len(row)-1].p == float64(i)-b.pos) {
				continue
			}
			if t := b.art.get(gs[i]); t != nil {
				row = append(row, placed{t, float64(i) - b.pos})
			}
		}
	}
	parallel(len(b.buf), func(core, _ int) {
		strip, n := &b.buf[core], W/len(b.buf)
		for x := core * n; x < (core+1)*n; x += stripW {
			clear(strip[:])
			for _, c := range row {
				strip.drawCover(c.t, c.p, x)
			}
			strip.paint(page, x)
		}
	})
	if have != b.version {
		copy(page[:bandTop*W], b.back)
		copy(page[(bandTop+bandH)*W:], b.back[(bandTop+bandH)*W:])
	}
	return b.version
}

func (b *browser) move(by int) {
	n := len(b.shelves[b.at].games)
	b.sel[b.at] = max(0, min(n-1, b.sel[b.at]+by))
	b.askForCovers()
}

func (b *browser) change(by int) {
	b.at = max(0, min(len(b.shelves)-1, b.at+by))
	b.pos = float64(b.sel[b.at])
	b.askForCovers()
}

// changeGenre goes to the next genre shelf, from any shelf, and wraps round.
func (b *browser) changeGenre(by int) {
	n := len(b.shelves)
	for i := 1; i <= n; i++ {
		if at := (b.at + by*i + n*i) % n; b.shelves[at].genre {
			b.change(at - b.at)
			return
		}
	}
}

// goTo puts a game in the middle, as remembered from before it was played.
func (b *browser) goTo(name, path string) {
	for i, s := range b.shelves {
		if s.name != name {
			continue
		}
		b.at = i
		for j, g := range s.games {
			if g.path == path {
				b.sel[i] = j
			}
		}
	}
	b.change(0)
}

// run shows the shelves until a game is chosen or the user leaves.
func (b *browser) run(in *input, scr *screen) (g game, key int) {
	b.change(0)
	in.repeat = true
	defer func() { in.repeat = false }()
	last, loaded, redraw := time.Now(), -1, true
	var frames int
	var busy time.Duration
	for {
		target := float64(b.sel[b.at])
		moving := b.pos != target
		if n := b.art.count(); n != loaded {
			loaded, redraw = n, true
		}
		if b.newCaption() {
			redraw = true
		}
		if moving || redraw {
			now := time.Now()
			dt := math.Min(now.Sub(last).Seconds(), 0.05)
			b.pos += (target - b.pos) * (1 - math.Exp(-dt*11))
			if math.Abs(target-b.pos) < 0.004 {
				b.pos = target
			}
			last = now
			page := scr.hidden()
			scr.version[page] = b.draw(statusNow(), scr.pages[page], scr.version[page])
			scr.reveal(page)
			frames, busy = frames+1, busy+time.Since(now)
			redraw = false
		}
		wait := 5 * time.Second
		if b.captionDue || b.art.loading() {
			wait = 30 * time.Millisecond
		}
		if moving {
			wait = time.Millisecond
		}
		k := in.next(wait)
		if k != 0 && !moving {
			last = time.Now()
		}
		switch k {
		case 0:
			redraw = statusNow() != b.backBat
		case keyLeft:
			b.move(-1)
		case keyRight:
			b.move(1)
		case keyL1:
			b.move(-8)
		case keyR1:
			b.move(8)
		case keyL2:
			b.changeGenre(-1)
			redraw = true
		case keyR2:
			b.changeGenre(1)
			redraw = true
		case keyUp:
			b.change(-1)
			redraw = true
		case keyDown:
			b.change(1)
			redraw = true
		case keyRedraw:
			redraw = true
		case keyA, keyB, keyY, keyStart, keyMenu, keyMode, keyPowerOff:
			if frames > 0 {
				fmt.Fprintf(os.Stderr, "shelf: %d frames, %v each\n", frames, busy/time.Duration(frames))
			}
			return b.cur(), k
		}
	}
}

func (c *covers) count() (n int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, t := range c.got {
		if t != nil {
			n++
		}
	}
	return
}

// loading reports whether a wanted cover is still on its way.
func (c *covers) loading() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, g := range c.want {
		if c.got[g.path] == nil {
			return true
		}
	}
	return false
}
