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
	"slices"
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
	c := &covers{got: map[string]*photo{}, wake: make(chan struct{}, 2), load: load, most: 100}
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
	for range 2 { // one for each worker
		select {
		case c.wake <- struct{}{}:
		default:
		}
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

// loadCover makes the box of a game: its front, and the side that is seen when it is turned.
func loadCover(g game) *photo {
	pic := cover(g)
	box, _ := g.kind(pic)
	edge := edgeColour(pic)
	front := thingNamed("front_"+box).print(pic, edge)
	t := columns(front)
	for x := range t.w { // the plain colours, and where the round corners begin
		for y := range t.h {
			p := front.Pix[y*front.Stride+x*4:]
			t.pix[x*t.h+y] = bgra(int(p[0]), int(p[1]), int(p[2]))
		}
		cut := 0
		for cut < t.h/8 && front.Pix[cut*front.Stride+x*4+3] < 128 {
			cut++
		}
		t.cut = append(t.cut, cut)
	}
	thick, back := 40, edge
	switch box {
	case "jewel", "jewelw":
		thick, back = 20, color.RGBA{26, 30, 28, 255}
	case "psp":
		thick, back = 28, color.RGBA{226, 230, 226, 255}
	case "clam":
		thick, back = 42, color.RGBA{22, 24, 23, 255}
	case "ds":
		thick, back = 30, color.RGBA{22, 24, 23, 255}
	}
	t.side, t.sideW = spine(g.title, back, t.h, thick), thick
	return t
}

// spine is the side of a box with the title along it, column by column from the front to the back.
func spine(title string, back color.RGBA, long, thick int) []uint32 {
	img := image.NewRGBA(image.Rect(0, 0, long, thick)) // lying down
	block(img, img.Rect, back)
	ink := color.RGBA{250, 252, 248, 255}
	if 3*int(back.R)+6*int(back.G)+int(back.B) > 1500 {
		ink = color.RGBA{24, 30, 26, 255}
	}
	f := boldly(float64(min(20, thick*11/20)))
	for r := []rune(title); len(r) > 0; r = r[:len(r)-1] {
		if s := strings.TrimRight(string(r), " :-"); width(f, s) < long-36 {
			text(img, f, ink, 18, thick/2+min(20, thick*11/20)*9/25, s)
			break
		}
	}
	pix := make([]uint32, long*thick)
	for x := range thick {
		for y := range long {
			p := img.Pix[(thick-1-x)*img.Stride+y*4:]
			pix[x*long+y] = bgra(int(p[0]), int(p[1]), int(p[2]))
		}
	}
	return pix
}

// An inside is what a box holds, standing before it once the shelf is at rest.
type inside struct {
	w, h int
	pix  []uint32 // column by column, multiplied by the alpha in the top byte
	foot int      // the row it stands on
	left int      // the column it begins at, beside its shadow
	wide int
}

func loadInside(g game) *inside {
	pic := cover(g)
	_, in := g.kind(pic)
	t := thingNamed("in_" + in)
	big := t.print(pic, inkDark)
	img := smaller(big, 4, 5)
	n := &inside{w: img.Rect.Dx(), h: img.Rect.Dy()}
	n.pix = make([]uint32, n.w*n.h)
	for x := range n.w {
		for y := range n.h {
			p := img.Pix[y*img.Stride+x*4:]
			a := p[3]
			n.pix[x*n.h+y] = uint32(a)<<24 | uint32(min(a, p[0]))<<16 | uint32(min(a, p[1]))<<8 | uint32(min(a, p[2]))
		}
	}
	n.left, n.foot, n.wide = t.solid.Min.X*4/5, t.solid.Max.Y*4/5, t.solid.Dx()*4/5
	return n
}

// ---- drawing ----

type frame []uint32 // W*H pixels in the screen's own order

func bgra(r, g, b int) uint32 { return 0xff000000 | uint32(r)<<16 | uint32(g)<<8 | uint32(b) }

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

// hidden is the row from which each column of a strip is already taken by nearer covers.
type hidden [stripW]int

// drawCover draws the part of a box p places from the middle that is in the strip from this column on.
// Nearer ones come first: they stand lower on the screen, so all that is seen of the ones behind is
// what is above them.
func (f *band) drawCover(t *photo, p float64, from int, taken *hidden) {
	a := math.Max(-1, math.Min(1, p))
	xo := a*272 + (p-a)*112
	z0 := depth + math.Abs(a)*190
	sin, cos := math.Sincos(a * 60 * math.Pi / 180)
	light := uint32(256 * (1 - 0.10*math.Abs(a)))
	shown := uint32(256 * math.Max(0, 1-math.Max(0, math.Abs(p)-3)*0.3))
	half := float64(t.w) / 2
	project := func(x, z float64) float64 { return W/2 + depth*x/z }
	x0, x1 := project(xo-half*cos, z0+half*sin), project(xo+half*cos, z0-half*sin)
	for x := max(from, int(math.Ceil(x0))); x < min(from+stripW, int(math.Ceil(x1))); x++ {
		s := (float64(x) - W/2) / depth
		u := (s*z0 - xo) / (cos + s*sin)
		if col := int(u + half); col >= 0 && col < t.w {
			cut := 0
			if t.cut != nil {
				cut = t.cut[col]
			}
			f.column(t.pix[col*t.h:(col+1)*t.h], cut, x-from, depth/(z0-u*sin), light, shown, taken)
		}
	}
	if t.side == nil || math.Abs(sin) < 0.02 {
		return
	}
	// the side, back from the edge that is nearer
	e := math.Copysign(half, a)
	ex, ez, back := xo+e*cos, z0-e*sin, math.Copysign(1, a)
	x0, x1 = project(ex, ez), project(ex+back*float64(t.sideW)*math.Abs(sin), ez+float64(t.sideW)*cos)
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	light = light * 220 >> 8
	for x := max(from, int(math.Ceil(x0))); x < min(from+stripW, int(math.Ceil(x1))); x++ {
		s := (float64(x) - W/2) / depth
		d := (s*ez - ex) / (back*math.Abs(sin) - s*cos)
		if col := int(d); col >= 0 && col < t.sideW {
			if back < 0 { // so that the title reads the same way on both sides
				col = t.sideW - 1 - col
			}
			f.column(t.side[col*t.h:(col+1)*t.h], 0, x-from, depth/(ez+d*cos), light, shown, taken)
		}
	}
}

// column draws one column of a box, standing on the floor, and its shadow and its image in the floor.
func (f *band) column(src []uint32, cut, x int, scale float64, light, shown uint32, taken *hidden) {
	bottom := horizon - bandTop + floor*scale
	top := bottom - float64(len(src)-cut)*scale
	dv := int(65536 / scale)
	y := max(0, int(math.Ceil(top)))
	v := cut<<16 + int((float64(y)-top)*65536/scale)
	free := taken[x]
	if y >= free {
		return
	}
	taken[x] = y
	dst := f[x*bandH+y : (x+1)*bandH]
	n := max(0, min(free-y, (len(src)<<16-v+dv-1)/dv))
	if shown == 256 {
		for i := range dst[:n] {
			dst[i] = dimmed(src[v>>16], light)
			v += dv
		}
	} else {
		for i := range dst[:n] {
			dst[i] = melt(dst[i], dimmed(src[v>>16], light), shown)
			v += dv
		}
	}
	if free < bandH {
		return
	}
	dst = dst[n:]
	v = (len(src) - 1) << 16
	fade := shown * 256 / 280 * 256 / 80 // over 80 rows, from a quarter
	for i := range dst[:min(80, len(dst), v/dv)] {
		dst[i] = melt(dst[i], dimmed(src[v>>16], light), fade*uint32(80-i)>>10)
		v -= dv
	}
	for i := range dst[:min(12, len(dst))] { // where it touches the floor
		dst[i] = melt(dst[i], 0xff2c3c2c, shown*uint32(12-i)/30)
	}
}

// drawInside draws the part of it that is in the strip; out goes from 0, in its box, to 1.
func (f *band) drawInside(n *inside, edge int, out float64, from int) {
	x0 := edge - n.left - n.wide*2/7 - int((1-out)*46)
	y0 := min(horizon+floor-bandTop+34, bandH-4) - n.foot
	alpha := uint32(256 * math.Min(1, out*1.6))
	for x := max(from, x0); x < min(from+stripW, x0+n.w); x++ {
		src, dst := n.pix[(x-x0)*n.h:(x-x0+1)*n.h], f[(x-from)*bandH:(x-from+1)*bandH]
		for i, p := range src {
			if y := y0 + i; p>>24 != 0 && y >= 0 && y < bandH {
				if p>>24 == 255 && alpha == 256 {
					dst[y] = p
					continue
				}
				a := p >> 24 * alpha >> 8
				q := dimmed(dst[y], 256-a)
				p = dimmed(p, alpha)
				dst[y] = 0xff000000 | (p+q)&0xffffff
			}
		}
	}
}

// dimmed is a pixel at a of 256 parts of its brightness.
func dimmed(p, a uint32) uint32 {
	return 0xff000000 | (p&0xff00ff*a>>8)&0xff00ff | (p&0xff00*a>>8)&0xff00 // the screen shows black where the top byte is 0
}

// paint puts the strip on the page.
func (f *band) paint(page []uint32, from int) {
	for y := 0; y < bandH; y += 4 {
		at := (bandTop+y)*W + from
		a, b := (*[stripW]uint32)(page[at:]), (*[stripW]uint32)(page[at+W:])
		c, d := (*[stripW]uint32)(page[at+2*W:]), (*[stripW]uint32)(page[at+3*W:])
		for i := range stripW {
			p := (*[4]uint32)(f[i*bandH+y:])
			a[i], b[i], c[i], d[i] = p[0], p[1], p[2], p[3]
		}
	}
}

type browser struct {
	shelves    []shelf
	at         int   // shelf
	sel        []int // chosen game on each shelf
	pos        float64
	art        *covers
	back       frame   // everything except the covers
	under      []band  // what is behind them
	buf        [4]band // one for each core
	version    int     // goes up when the text changes
	insides    *lru
	out        float64 // how far what the chosen box holds has come out, 0 to 1
	backFor    [2]int
	backBat    status
	captions   chan caption
	captionDue bool
}

func newBrowser(gs []game) *browser {
	b := &browser{shelves: loadShelves(gs), art: newCovers(loadCover), insides: newInsides(), back: make(frame, W*H), backFor: [2]int{-1, -1}, captions: make(chan caption, 64)}
	b.sel = make([]int, len(b.shelves))
	rm := whiteRoom()
	b.under = make([]band, W/stripW)
	for x := range W {
		for y := range bandH {
			p := rm.Pix[rm.PixOffset(x, bandTop+y):]
			b.under[x/stripW][x%stripW*bandH+y] = bgra(int(p[0]), int(p[1]), int(p[2]))
		}
	}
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
	for _, at := range []int{b.at + 1, b.at - 1} { // and what Down and Up would show
		if at >= 0 && at < len(b.shelves) {
			gs, s := b.shelves[at].games, b.sel[at]
			want = append(want, gs[max(0, s-1):min(len(gs), s+5)]...)
		}
	}
	b.art.need(want)
}

// sleeve stands where a cover is still being loaded, so that the turntable is never empty.
var sleeve = sync.OnceValue(func() *photo { return columns(noArt("", 256, 360)) })

func (b *browser) drawBack(bat status) {
	key := [2]int{b.at, b.sel[b.at]}
	if key == b.backFor && bat == b.backBat {
		return
	}
	sh := b.shelves[b.at]
	if b.backFor[0] != b.at || bat != b.backBat {
		img := image.NewRGBA(image.Rect(0, 0, W, H))
		copy(img.Pix, whiteRoom().Pix)
		heading(img, sh.name, fmt.Sprint(len(sh.games)), leaf, bat)
		x := margin + 1
		for _, n := range [][2]int{{b.at - 1, -1}, {b.at + 1, 1}} { // what Up and Down go to
			if n[0] >= 0 && n[0] < len(b.shelves) {
				arrow(img, x+6, headLine+25, n[1], inkQuiet)
				x = text(img, plainly(20), inkQuiet, x+19, headLine+32, strings.ToLower(b.shelves[n[0]].name)) + 24
			}
		}
		keys(img, [][2]string{{"A", "play"}, {"B", "back"}, {"L1 R1", "jump"}, {"L2 R2", "genre"}, {"Select", "years"}})
		pack(img, b.back)
		b.version++
	}
	b.backFor, b.backBat = key, bat
	b.captionDue = true
	g, info := b.cur(), b.cur().system()
	go func() { b.captions <- caption{key, drawCaption(g.title, info)} }()
}

type caption struct {
	key [2]int
	pix frame // W wide, captionH high
}

const captionTop, captionH = 576, 112

// fitLine makes a title fit on one line: smaller if needed, then cut short.
func fitLine(title string) (float64, string) {
	const room = W - 2*margin - 60
	if width(boldly(40), title) <= room {
		return 40, title
	}
	for r := []rune(title); width(boldly(32), title) > room; {
		r = r[:len(r)-1]
		title = strings.TrimRight(string(r), " :-") + "..."
	}
	return 32, title
}

// drawCaption takes a few frames' worth of time, so it runs beside the animation.
func drawCaption(title, info string) frame {
	img := image.NewRGBA(image.Rect(0, captionTop, W, captionTop+captionH))
	draw.Draw(img, img.Rect, whiteRoom(), img.Rect.Min, draw.Src)
	size, title := fitLine(title)
	text(img, boldly(size), inkDark, (W-width(boldly(size), title))/2, captionTop+48, title)
	text(img, plainly(21), leaf, (W-width(plainly(21), info))/2, captionTop+80, info)
	full := make(frame, W*captionH)
	for i := range full {
		full[i] = bgra(int(img.Pix[i*4]), int(img.Pix[i*4+1]), int(img.Pix[i*4+2]))
	}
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
	var row []placed // near ones first
	for d := range 8 {
		for _, i := range []int{mid - d, mid + d} {
			if i < 0 || i >= len(gs) || (d == 0 && len(row) > 0 && row[len(row)-1].p == float64(i)-b.pos) {
				continue
			}
			t := b.art.get(gs[i])
			if t == nil {
				t = sleeve()
			}
			row = append(row, placed{t, float64(i) - b.pos})
		}
	}
	var in *inside
	edge := 0
	if t := b.art.get(b.cur()); t != nil && b.out > 0 {
		in, edge = b.insides.get(b.cur()), W/2+t.w/2+int((float64(b.sel[b.at])-b.pos)*272)
	}
	parallel(len(b.buf), func(core, _ int) {
		strip, n := &b.buf[core], W/len(b.buf)
		for x := core * n; x < (core+1)*n; x += stripW {
			*strip = b.under[x/stripW]
			var taken hidden
			for i := range taken {
				taken[i] = bandH
			}
			for _, c := range row {
				strip.drawCover(c.t, c.p, x, &taken)
			}
			if in != nil {
				strip.drawInside(in, edge, b.out, x)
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
	n, was := len(b.shelves[b.at].games), b.sel[b.at]
	if b.sel[b.at] = max(0, min(n-1, was+by)); b.sel[b.at] != was {
		b.out = 0
	}
	b.askForCovers()
}

func (b *browser) change(by int) {
	b.at = max(0, min(len(b.shelves)-1, b.at+by))
	b.pos, b.out = float64(b.sel[b.at]), 0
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

// whereIs is the place of a game, if need be as another file of the same game, or -1.
func whereIs(gs []game, g game) int {
	if i := slices.IndexFunc(gs, func(o game) bool { return o.path == g.path }); i >= 0 {
		return i
	}
	return slices.IndexFunc(gs, func(o game) bool { return o.folder() == g.folder() && strings.EqualFold(o.title, g.title) })
}

// find chooses a game: on the shelf that is showing, its genre's, its system's or any other.
func (b *browser) find(g game) {
	at, best := -1, 4
	for i, s := range b.shelves {
		rank := 3
		switch {
		case i == b.at:
			rank = 0
		case s.name == g.genre:
			rank = 1
		case s.name == g.system():
			rank = 2
		}
		if rank < best && whereIs(s.games, g) >= 0 {
			at, best = i, rank
		}
	}
	if at >= 0 {
		b.at, b.sel[at] = at, whereIs(b.shelves[at].games, g)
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
		if !moving && b.insides.get(b.cur()) == nil && b.art.get(b.cur()) != nil {
			b.insides.want(b.cur())
		}
		opening := !moving && b.out < 1 && b.insides.get(b.cur()) != nil
		if n := b.art.count(); n != loaded {
			loaded, redraw = n, true
		}
		if b.newCaption() {
			redraw = true
		}
		if moving || opening || redraw {
			now := time.Now()
			dt := math.Min(now.Sub(last).Seconds(), 0.05)
			b.pos += (target - b.pos) * (1 - math.Exp(-dt*11))
			if math.Abs(target-b.pos) < 0.004 {
				b.pos = target
			}
			if last = now; opening {
				b.out = math.Min(1, b.out+math.Max(dt, 0.008)*(0.4+7*(1-b.out)))
			}
			page := scr.hidden()
			scr.version[page] = b.draw(statusNow(), scr.pages[page], scr.version[page])
			scr.reveal(page)
			frames, busy = frames+1, busy+time.Since(now)
			redraw = false
		}
		wait := 5 * time.Second
		if b.captionDue || b.art.loading() || !moving && b.out < 1 {
			wait = 30 * time.Millisecond
		}
		if moving || opening {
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
		case keyA, keyB, keyY, keySelect, keyStart, keyMenu, keyMode, keyPowerOff:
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

// arrow is a small one, up or down.
func arrow(img *image.RGBA, x, y, way int, c color.RGBA) {
	for i := range 6 {
		block(img, image.Rect(x-i, y+way*(3-i), x+i+1, y+way*(3-i)+1), c)
	}
}

// lru keeps the last few insides; get never waits, it asks for what is not there.
type lru struct {
	mu    sync.Mutex
	got   map[string]*inside
	order []string
	ask   chan game
}

func newInsides() *lru {
	c := &lru{got: map[string]*inside{}, ask: make(chan game, 1)}
	go func() {
		for g := range c.ask {
			if c.get(g) == nil {
				n := loadInside(g)
				c.mu.Lock()
				if c.got[g.path], c.order = n, append(c.order, g.path); len(c.order) > 12 {
					delete(c.got, c.order[0])
					c.order = c.order[1:]
				}
				c.mu.Unlock()
			}
		}
	}()
	return c
}

func (c *lru) get(g game) *inside {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.got[g.path]
}

func (c *lru) want(g game) {
	select {
	case c.ask <- g:
	default:
	}
}
