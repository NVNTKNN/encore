// pick: a start screen for the TrimUI Brick that offers one game at a time.
package main

import (
	"bufio"
	_ "embed"
	"encoding/binary"
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gomonobold"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

const (
	W, H = 1024, 768

	// exit codes read by launch.sh
	exitPlay     = 0
	exitPowerOff = 3
	exitAllGames = 4

	idleSleep = 60 * time.Second
)

//go:embed games.txt
var gamesTxt string

var root = "/mnt/SDCARD"

type game struct{ genre, path, title, hook string }

type stat struct {
	Plays   int     `json:"plays"`
	Minutes float64 `json:"minutes"`
	Last    int64   `json:"last"`     // unix time of last launch
	LastMin float64 `json:"last_min"` // length of that session
	Skips   int     `json:"skips"`    // times passed over since last played
}

func (g game) folder() string { return strings.SplitN(g.path, "/", 2)[0] }
func (g game) system() string {
	f := g.folder()
	name, _, _ := strings.Cut(f, " (")
	if name == "Super Nintendo Entertainment System" { // the card has folders under both names
		return "Super Nintendo"
	}
	return name
}
func tag(folder string) string {
	return strings.TrimSuffix(folder[strings.LastIndex(folder, "(")+1:], ")")
}
func (g game) art() string {
	d, f := filepath.Split(g.path)
	return filepath.Join(root, "Roms", d, ".media", strings.TrimSuffix(f, filepath.Ext(f))+".png")
}
func slotFile(rom string) string { // rom: path under Roms
	return filepath.Join(root, ".userdata/shared/.minui", tag(strings.SplitN(rom, "/", 2)[0]), filepath.Base(rom)+".txt")
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

func loadGames() (gs []game) {
	for _, l := range strings.Split(gamesTxt, "\n") {
		p := strings.Split(l, "|")
		if strings.HasPrefix(l, "#") || len(p) != 4 {
			continue
		}
		if g := (game{p[0], p[1], p[2], p[3]}); exists(filepath.Join(root, "Roms", g.path)) {
			gs = append(gs, g)
		}
	}
	if len(gs) < 20 { // somebody else's card
		return wholeCard()
	}
	return
}

// ---- choosing ----

type picker struct {
	games []game
	stats map[string]*stat
	seq   []int // cards shown so far; Left walks back through them
	at    int
	genre string // set with L2/R2; empty means any
}

// nextGenre steps through: any, then each genre in the order games.txt has them.
func (p *picker) nextGenre(by int) {
	names := []string{""}
	for _, g := range p.games {
		if !slices.Contains(names, g.genre) {
			names = append(names, g.genre)
		}
	}
	at := slices.Index(names, p.genre)
	p.genre = names[(at+by+len(names))%len(names)]
}

func (p *picker) stat(i int) *stat {
	s := p.stats[p.games[i].path]
	if s == nil {
		s = &stat{}
		p.stats[p.games[i].path] = s
	}
	return s
}

// Share of all play time that went to each genre.
func (p *picker) taste() map[string]float64 {
	t, sum := map[string]float64{}, 0.0
	for _, g := range p.games {
		if s := p.stats[g.path]; s != nil {
			t[g.genre] += s.Minutes
			sum += s.Minutes
		}
	}
	for k := range t {
		t[k] /= sum + 1
	}
	return t
}

func (p *picker) choose() int {
	taste := p.taste()
	allowed := 0
	for _, g := range p.games {
		if p.genre == "" || g.genre == p.genre {
			allowed++
		}
	}
	recent := map[int]bool{}
	for i := len(p.seq) - 1; i >= 0 && i >= len(p.seq)-min(40, allowed-1); i-- {
		recent[p.seq[i]] = true
	}
	lastGenre := ""
	if n := len(p.seq); n > 0 {
		lastGenre = p.games[p.seq[n-1]].genre
	}
	w, sum := make([]float64, len(p.games)), 0.0
	for i, g := range p.games {
		if recent[i] || (p.genre != "" && g.genre != p.genre) {
			continue
		}
		s := p.stat(i)
		w[i] = 1 + 2*taste[g.genre]
		if g.genre == lastGenre {
			w[i] *= 0.5 // pressing Right should feel like a change
		}
		if s.Minutes >= 10 {
			w[i] *= 2 // already enjoyed
		}
		for k := 0; k < s.Skips && k < 6; k++ {
			w[i] *= 0.7
		}
		sum += w[i]
	}
	r := rand.Float64() * sum
	for i := range w {
		if r -= w[i]; r < 0 && w[i] > 0 {
			return i
		}
	}
	return rand.Intn(len(p.games))
}

// The first card is the game from the last few days, if it held his attention.
func (p *picker) first() int {
	best, when := -1, time.Now().Add(-7*24*time.Hour).Unix()
	for i := range p.games {
		if s := p.stat(i); s.Last > when && s.LastMin >= 5 {
			best, when = i, s.Last
		}
	}
	if best >= 0 {
		return best
	}
	return p.choose()
}

func (p *picker) reason(i int) string {
	g, s := p.games[i], p.stat(i)
	switch {
	case exists(slotFile(g.path)):
		return "Carry on where you stopped"
	case s.Minutes >= 10:
		return "You enjoyed this before"
	case p.taste()[g.genre] > 0.3:
		return "You play " + strings.ToLower(g.genre) + " the most"
	}
	return "Something different"
}

// ---- drawing ----

var ttf *opentype.Font

type faceKey struct {
	f    *opentype.Font
	size float64
}

var (
	faces  = map[faceKey]font.Face{}
	faceMu sync.Mutex
)

func face(size float64) font.Face { return faceOf(ttf, size) }

// Faces are not safe to share between goroutines, so text() and measure() hold faceMu.
func faceOf(ttf *opentype.Font, size float64) font.Face {
	faceMu.Lock()
	defer faceMu.Unlock()
	k := faceKey{ttf, size}
	if f := faces[k]; f != nil {
		return f
	}
	f, _ := opentype.NewFace(ttf, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingFull})
	faces[k] = f
	return f
}

func measure(size float64, s string) int { return width(face(size), s) }

// Finished letters are kept, because drawing one from its outline is slow on the Brick.
type glyph struct {
	at      image.Rectangle // relative to the pen
	mask    []uint8
	advance int
}

type glyphKey struct {
	f font.Face
	r rune
}

var glyphs = map[glyphKey]*glyph{}

// letter needs faceMu held.
func letter(f font.Face, r rune) *glyph {
	k := glyphKey{f, r}
	g := glyphs[k]
	if g != nil {
		return g
	}
	g = &glyph{}
	dr, mask, mp, adv, _ := f.Glyph(fixed.Point26_6{}, r)
	g.at, g.advance = dr, adv.Round()
	for y := 0; y < dr.Dy(); y++ {
		for x := 0; x < dr.Dx(); x++ {
			_, _, _, a := mask.At(mp.X+x, mp.Y+y).RGBA()
			g.mask = append(g.mask, uint8(a>>8))
		}
	}
	glyphs[k] = g
	return g
}

func width(f font.Face, s string) (w int) {
	faceMu.Lock()
	defer faceMu.Unlock()
	for _, r := range s {
		w += letter(f, r).advance
	}
	return
}

func text(dst *image.RGBA, f font.Face, c color.Color, x, y int, s string) int {
	faceMu.Lock()
	defer faceMu.Unlock()
	r, g, b, _ := c.RGBA()
	for _, ch := range s {
		l := letter(f, ch)
		at := l.at.Add(image.Pt(x, y))
		box := at.Intersect(dst.Rect)
		for py := box.Min.Y; py < box.Max.Y; py++ {
			mask := l.mask[(py-at.Min.Y)*at.Dx():]
			row := dst.Pix[dst.PixOffset(box.Min.X, py):]
			for px := box.Min.X; px < box.Max.X; px++ {
				blend(row[(px-box.Min.X)*4:], r>>8, g>>8, b>>8, uint32(mask[px-at.Min.X]))
			}
		}
		x += l.advance
	}
	return x
}

// blend puts a of 255 parts of an opaque colour on an opaque pixel.
func blend(p []uint8, r, g, b, a uint32) {
	if a == 0 {
		return
	}
	n := 255 - a
	p[0] = uint8((r*a + uint32(p[0])*n) / 255)
	p[1] = uint8((g*a + uint32(p[1])*n) / 255)
	p[2] = uint8((b*a + uint32(p[2])*n) / 255)
	p[3] = 255
}

func wrap(f font.Face, s string, room int) (lines []string) {
	cur := ""
	for _, w := range strings.Fields(s) {
		if t := strings.TrimSpace(cur + " " + w); width(f, t) <= room || cur == "" {
			cur = t
		} else {
			lines, cur = append(lines, cur), w
		}
	}
	return append(lines, cur)
}

var (
	black  = color.RGBA{0, 8, 3, 255}
	bright = color.RGBA{190, 255, 208, 255}
	green  = color.RGBA{88, 240, 130, 255}
	dim    = color.RGBA{58, 204, 104, 255}
	red    = color.RGBA{255, 95, 80, 255}
)

func box(img *image.RGBA, r image.Rectangle, c color.Color) {
	for i := 0; i < 2; i++ {
		q := r.Inset(-i)
		for _, e := range []image.Rectangle{
			{q.Min, image.Pt(q.Max.X, q.Min.Y+1)}, {image.Pt(q.Min.X, q.Max.Y-1), q.Max},
			{q.Min, image.Pt(q.Min.X+1, q.Max.Y)}, {image.Pt(q.Max.X-1, q.Min.Y), q.Max},
		} {
			draw.Draw(img, e, image.NewUniform(c), image.Point{}, draw.Src)
		}
	}
}

// The only text sizes, and the edges both screens share.
const (
	large    = 44.0 // titles
	medium   = 34.0 // titles too long for that
	body     = 28
	small    = 24
	margin   = 48
	baseline = H - 46 // button row
)

// header is the top line: a prompt with the part that changes picked out, and the status.
func header(img *image.RGBA, before, name, after string, st status) {
	x := text(img, face(small), dim, margin, 58, before)
	x = text(img, face(small), bright, x, 58, name)
	text(img, face(small), dim, x, 58, after)
	greenStatus(img, st, face(small))
}

// hints is the row of buttons, spread from margin to margin.
func hints(img *image.RGBA, y int, hs [][2]string) {
	wide := 0
	for _, h := range hs {
		wide += measure(small, h[0]+" "+h[1])
	}
	gap := (W - 2*margin - wide) / (len(hs) - 1)
	x := margin
	for _, h := range hs {
		x = text(img, face(small), bright, x, y, h[0]+" ")
		x = text(img, face(small), dim, x, y, h[1]) + gap
	}
}

// cursor is the block after a title.
func cursor(img *image.RGBA, x, y int, size float64) {
	draw.Draw(img, image.Rect(x+8, y-int(size*0.72), x+8+int(size*0.5), y+4), image.NewUniform(green), image.Point{}, draw.Src)
}

func render(g game, reason, genre string, st status) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, W, H))
	draw.Draw(img, img.Bounds(), image.NewUniform(black), image.Point{}, draw.Src)

	var pic *image.RGBA
	if f, err := os.Open(g.art()); err == nil {
		art, err := png.Decode(bufio.NewReader(f))
		f.Close()
		if err == nil {
			const bx, by, bw, bh = margin + 8, 112, 376, 528
			aw, ah := art.Bounds().Dx(), art.Bounds().Dy()
			w, h := bw, ah*bw/aw
			if h > bh {
				w, h = aw*bh/ah, bh
			}
			r := image.Rect(0, 0, w, h).Add(image.Pt(bx+(bw-w)/2, by+(bh-h)/2))
			pic = image.NewRGBA(r)
			draw.ApproxBiLinear.Scale(pic, r, art, art.Bounds(), draw.Over, nil)
			box(img, r.Inset(-8), dim)
		}
	}

	if genre == "" {
		header(img, "encore:~$ play --", "surprise-me", "", st)
	} else {
		header(img, "encore:~$ play --genre ", strings.ToLower(genre), "", st)
	}

	// The text block is centred on the cover beside it.
	const x, width = 480, W - margin - 480
	why := wrap(face(small), "# "+reason, width)
	size := large
	title := wrap(face(size), g.title, width-30) // room for the cursor
	if len(title) > 3 || widest(face(size), title) > width-30 {
		size = medium
		title = wrap(face(size), g.title, width-30)
	}
	hook := wrap(face(body), g.hook, width)
	line := int(size * 1.2)
	y := 376 - (len(why)*32+16+len(title)*line+20+len(hook)*38+12+24)/2 + 20
	for _, l := range why {
		text(img, face(small), dim, x, y, l)
		y += 32
	}
	y += 16 + int(size) - small
	end := x
	for _, l := range title {
		end = text(img, face(size), bright, x, y, l)
		y += line
	}
	cursor(img, end, y-line, size)
	y += 20 + body - int(size)
	for _, l := range hook {
		text(img, face(body), green, x, y, l)
		y += 38
	}
	text(img, face(small), dim, x, y+8, g.system())

	hints(img, baseline, [][2]string{{"[A]", "play"}, {"[Right]", "another"}, {"[L2/R2]", "genre"}, {"[Y]", "years"}, {"[Start]", "browse"}})

	scanlines(img)
	if pic != nil {
		tube(img, pic)
	}
	return img
}

var menuItems = [][2]string{
	{"Settings", "Wi-Fi, Bluetooth, screen"},
	{"NextUI", "the full menu and tools"},
	{"Clock", "always on, dim"},
	{"Sleep", "tap power to wake"},
	{"Restart", "takes under a minute"},
	{"Switch off", "hold power to start"},
}

func renderMenu(at int, st status) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, W, H))
	draw.Draw(img, img.Bounds(), image.NewUniform(black), image.Point{}, draw.Src)
	header(img, "encore:~$ ", "menu", "", st)
	const row = 80
	y := 376 - row*len(menuItems)/2
	for i, it := range menuItems {
		name, note := bright, dim
		if i == at {
			draw.Draw(img, image.Rect(margin, y+4, W-margin, y+row-4), image.NewUniform(green), image.Point{}, draw.Src)
			name, note = black, black
		}
		text(img, face(large), name, margin+24, y+row/2+15, it[0])
		text(img, face(small), note, 480, y+row/2+9, it[1])
		y += row
	}
	text(img, face(small), dim, margin+24, 654, sideSwitch)
	hints(img, baseline, [][2]string{{"[Up/Down]", "move"}, {"[A]", "choose"}, {"[B]", "back"}})
	scanlines(img)
	return img
}

// scanlines makes every fourth line a little darker.
func scanlines(img *image.RGBA) {
	for y := 0; y < H; y += 4 {
		row := img.Pix[y*img.Stride : (y+1)*img.Stride]
		for i := 0; i < len(row); i += 4 {
			row[i], row[i+1], row[i+2] = row[i]/3*2, row[i+1]/3*2, row[i+2]/3*2
		}
	}
}

func widest(f font.Face, lines []string) (w int) {
	for _, l := range lines {
		w = max(w, width(f, l))
	}
	return
}

// ---- device ----

func ioctl(fd uintptr, req uintptr, arg unsafe.Pointer) {
	syscall.Syscall(syscall.SYS_IOCTL, fd, req, uintptr(arg))
}

type screen struct {
	fd      uintptr
	file    *os.File
	info    [40]uint32 // fb_var_screeninfo: word 5 is yoffset, the page on show
	pages   [2][]uint32
	page    int
	version [2]int // which shelf text each page holds, 0 for none

	isle   *island
	over   [2]bool     // the island is on this page
	under  [2][]uint32 // and this is what it covers
	pic    *image.RGBA // the island as last drawn,
	picAt  time.Time   // when,
	picOn  []uint32    // on what,
	picKey string      // and with which song details
}

func openScreen() (*screen, error) {
	f, err := os.OpenFile("/dev/fb0", os.O_RDWR, 0)
	if err != nil {
		return nil, err
	}
	s := &screen{fd: f.Fd(), file: f}
	ioctl(s.fd, 0x4600, unsafe.Pointer(&s.info))
	if s.info[0] != W || s.info[1] != H {
		return nil, fmt.Errorf("the screen is %d x %d", s.info[0], s.info[1])
	}
	m, err := syscall.Mmap(int(s.fd), 0, 2*W*H*4, syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_SHARED)
	if err != nil {
		return nil, err
	}
	all := unsafe.Slice((*uint32)(unsafe.Pointer(&m[0])), 2*W*H)
	s.pages = [2][]uint32{all[:W*H], all[W*H:]}
	return s, nil
}

// Drawing happens on the hidden page, which is then shown, so nothing tears.
func (s *screen) hidden() int {
	s.lift(s.page ^ 1)
	return s.page ^ 1
}

func (s *screen) reveal(page int) {
	if s.isle != nil && s.isle.alive {
		s.lay(page)
	}
	s.page = page
	s.info[4], s.info[5] = 0, uint32(page*H)
	ioctl(s.fd, 0x4606, unsafe.Pointer(&s.info))
}

func (s *screen) show(img *image.RGBA) {
	f := make(frame, W*H)
	for i := range f {
		p := img.Pix[i*4:]
		f[i] = bgra(int(p[0]), int(p[1]), int(p[2]))
	}
	page := s.hidden()
	copy(s.pages[page], f)
	s.version[page] = 0
	s.reveal(page)
}

type event struct {
	typ, code uint16
	val       int32
}

// inputNamed finds a set of buttons by its name: the numbers move up when earphones are plugged in
// at power-on. usual is where it is without them.
func inputNamed(devices, name, usual string) string {
	for _, d := range strings.Split(devices, "\n\n") {
		if ev := eventName.FindString(d); ev != "" && strings.Contains(d, `Name="`+name+`"`) {
			return "/dev/input/" + ev
		}
	}
	return "/dev/input/" + usual
}

func readEvents(dev string, ch chan<- event) {
	f, err := os.Open(dev)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}
	readFrom(f, ch)
}

func readFrom(f *os.File, ch chan<- event) {
	b := make([]byte, 24)
	for {
		if n, err := f.Read(b); err != nil || n != 24 {
			return
		}
		ch <- event{binary.LittleEndian.Uint16(b[16:]), binary.LittleEndian.Uint16(b[18:]), int32(binary.LittleEndian.Uint32(b[20:]))}
	}
}

const (
	keyA = iota + 1
	keyB
	keyStart
	keyLeft
	keyRight
	keyUp
	keyDown
	keyL1
	keyR1
	keyL2
	keyR2
	keyMenu // the TrimUI button, on release
	keyX
	keyY
	keySelect
	keyMode     // the side switch moved
	keyRedraw   // the Brick woke up
	keyPowerOff // power held for a second
	keyEars     // the earphones' middle button; already dealt with
)

var buttons = map[uint16]int{304: keyB, 305: keyA, 307: keyY, 308: keyX, 310: keyL1, 311: keyR1, 315: keyStart}

type input struct {
	ch              chan event
	repeat          bool // holding a direction keeps moving
	held            int
	trigger         [6]bool
	music           bool // where the side switch is
	menuDown        bool // held, with nothing else pressed yet
	selectDown      bool // the same for Select
	again           time.Time
	last            time.Time
	powerDown, woke time.Time
	sleep           func(why int)
	tick            func(time.Time) time.Duration // moves the island
	knob            func(kind int, down bool)     // a volume key
	ears            func(presses int)             // the earphones' middle button
	trim, sel       bool                          // held: the volume keys then do brightness or warmth
}

// next waits up to d for a key. It also looks after sleep and the power button.
func (in *input) next(d time.Duration) int {
	end := time.Now().Add(d)
	for {
		now := time.Now()
		if !in.powerDown.IsZero() && now.Sub(in.powerDown) >= time.Second {
			return keyPowerOff
		}
		if now.Sub(in.last) > idleSleep {
			return in.doSleep(sleepIdle)
		}
		if in.repeat && in.held != 0 && now.After(in.again) {
			in.again = now.Add(110 * time.Millisecond)
			return in.held
		}
		// Sleep until a key arrives or the next thing is due.
		until := end
		if !in.powerDown.IsZero() && in.powerDown.Add(time.Second).Before(until) {
			until = in.powerDown.Add(time.Second)
		}
		if in.repeat && in.held != 0 && in.again.Before(until) {
			until = in.again
		}
		if in.tick != nil {
			if again := in.tick(now); again > 0 && now.Add(again).Before(until) {
				until = now.Add(again)
			}
		}
		timer := time.NewTimer(time.Until(until))
		select {
		case e := <-in.ch:
			timer.Stop()
			if e.typ == wakeUp {
				continue
			}
			if e.typ == earKey {
				in.last = time.Now()
				in.ears(int(e.code))
				return keyEars
			}
			in.knobs(e)
			if k := in.key(e); k != 0 {
				return k
			}
		case <-timer.C:
			if !time.Now().Before(end) {
				return 0
			}
		}
	}
}

// knobs shows what the volume keys are changing. NextUI does the changing.
func (in *input) knobs(e event) {
	if e.typ != 1 || in.knob == nil {
		return
	}
	switch e.code {
	case 316:
		in.trim = e.val != 0
	case 314:
		in.sel = e.val != 0
	case 114, 115:
		kind := isleVolume
		if in.trim {
			kind = isleLight
		} else if in.sel {
			kind = isleWarm
		}
		in.knob(kind, e.val != 0)
	}
}

const sideSwitch = "Side switch: games or music"

func sideSwitchOn() bool { return readStr("/sys/class/gpio/gpio243/value") == "1" }

// why the Brick goes to rest
const (
	sleepButton = iota
	sleepIdle   // nothing pressed for a while
	sleepClock  // the clock was chosen in the menu
)

func (in *input) doSleep(why int) int {
	in.sleep(why)
	in.menuDown, in.selectDown = false, false
	in.trim, in.sel = false, false
	in.held, in.powerDown, in.woke, in.last = 0, time.Time{}, time.Now(), time.Now()
	if on := sideSwitchOn(); on != in.music { // moved while asleep
		in.music = on
		return keyMode
	}
	return keyRedraw
}

func (in *input) key(e event) int {
	in.last = time.Now()
	switch {
	case e.typ == 1 && e.code == 116:
		if time.Since(in.woke) < time.Second {
			return 0
		}
		if e.val == 1 {
			in.powerDown = time.Now()
		} else if e.val == 0 && !in.powerDown.IsZero() {
			return in.doSleep(sleepButton)
		}
	case e.typ == 5 && e.code == 1:
		if on := e.val != 0; on != in.music {
			in.music = on
			return keyMode
		}
	case e.typ == 1 && e.code == 316:
		if e.val == 0 && in.menuDown {
			in.menuDown = false
			return keyMenu
		}
		in.menuDown = e.val != 0
	case e.typ == 1 && e.code == 314: // on letting go too: Select + volume is warmth
		if e.val == 0 && in.selectDown {
			in.selectDown = false
			return keySelect
		}
		in.selectDown = e.val != 0
	case e.typ == 1 && e.val == 1:
		in.menuDown, in.selectDown = false, false // TrimUI + volume is brightness, not the menu
		return buttons[e.code]
	case e.typ == 3 && (e.code == 2 || e.code == 5): // L2 and R2 report 0 to 255
		was := in.trigger[e.code]
		in.trigger[e.code] = e.val > 127
		if e.val > 127 && !was {
			return map[uint16]int{2: keyL2, 5: keyR2}[e.code]
		}
	case e.typ == 3 && (e.code == 16 || e.code == 17):
		in.held = 0
		if e.val != 0 {
			in.held = map[bool][2]int{true: {keyLeft, keyRight}, false: {keyUp, keyDown}}[e.code == 16][(e.val+1)/2]
			in.again = time.Now().Add(350 * time.Millisecond)
		}
		return in.held
	}
	return 0
}

func readStr(p string) string { b, _ := os.ReadFile(p); return strings.TrimSpace(string(b)) }

// True while a computer (not just a charger) is on the USB port.
func onComputer() bool {
	m, _ := filepath.Glob("/sys/class/udc/*/state")
	for _, f := range m {
		if readStr(f) == "configured" {
			return true
		}
	}
	return false
}

func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// queue writes the same command NextUI would write for this game.
func emulator(folder string) string {
	emu := filepath.Join(root, "Emus/tg5040", tag(folder)+".pak/launch.sh")
	if !exists(emu) {
		emu = filepath.Join(root, ".system/tg5040/paks/Emus", tag(folder)+".pak/launch.sh")
	}
	return emu
}

func queue(rom, slot string) bool { // rom: path under Roms
	emu := emulator(strings.SplitN(rom, "/", 2)[0])
	full := filepath.Join(root, "Roms", rom)
	if !exists(emu) || !exists(full) {
		return false
	}
	os.WriteFile("/tmp/resume_slot.txt", []byte(slot), 0o644)
	exec.Command("gametimectl.elf", "start", full).Run()
	cmd := quote(emu) + " " + quote(full)
	if s := sink(); cardIn(s) != "" {
		cmd = "AUDIODEV=" + device(s) + " " + cmd // NextUI drops this when the earphones come out
	}
	return os.WriteFile("/tmp/next", []byte(cmd), 0o644) == nil
}

func addRecent(g game) {
	f := filepath.Join(root, ".userdata/shared/.minui/recent.txt")
	out := []string{"/Roms/" + g.path + "\t" + g.title}
	for _, l := range strings.Split(readStr(f), "\n") {
		if l != "" && !strings.HasPrefix(l, "/Roms/"+g.path+"\t") && len(out) < 24 {
			out = append(out, l)
		}
	}
	os.WriteFile(f, []byte(strings.Join(out, "\n")+"\n"), 0o644)
}

const (
	startedFile = "/tmp/pick_started" // "<unix time>\t<rom>", gone after a power cycle
	placeFile   = "/tmp/pick_place"   // "<shelf>\t<rom>" when a game was started from a shelf
)

func writeFrame(file string, fr []uint32, over string, song func() nowSong) {
	if kind, ok := map[string]int{"volume": isleVolume, "light": isleLight, "warm": isleWarm, "phones": islePhones, "song": isleSong}[over]; ok {
		s := &screen{fd: ^uintptr(0), isle: &island{soft: over != "warm", song: song, held: over != "song", rest: over == "song"}}
		s.pages = [2][]uint32{fr, make([]uint32, W*H)}
		now := time.Now()
		if over != "song" {
			s.isle.show(note{kind: kind, title: "AirPods Pro", line: "Connected"}, now)
		}
		for i := 0; i < 60; i++ {
			now = now.Add(16 * time.Millisecond)
			s.tick(now)
		}
		s.isle.level = 0.6
		s.picAt = time.Time{}
		s.lay(0)
	}
	img := image.NewRGBA(image.Rect(0, 0, W, H))
	for i, c := range fr {
		img.Set(i%W, i/W, color.RGBA{uint8(c >> 16), uint8(c >> 8), uint8(c), 255})
	}
	f, _ := os.Create(file)
	png.Encode(f, img)
	f.Close()
}

func main() {
	shot := flag.String("shot", "", "write one card to this PNG and exit")
	card := flag.Int("card", 0, "which game to draw with -shot")
	shelfShot := flag.String("shelf", "", "with -shot: draw this shelf instead, -card places along it")
	yearShot := flag.Int("year", 0, "with -shot: the timeline at this year, -card places along it")
	warmShot := flag.Float64("warm", 0, "with -year: this far, 0 to 1, into colour")
	powerShot := flag.Float64("power", 0, "with -year: this far, 0 to 1, to switched off")
	isleShot := flag.String("island", "", "with -shot: volume, light, warm or phones on top")
	swapShot := flag.Float64("swap", -1, "with -music tape: this far, 0 to 1, into changing the cassette")
	growShot := flag.Float64("grow", -1, "with -music tape: this far, 0 to 1, from the island to the cassette")
	orderShot := flag.String("order", "", "with -music: like \"shuffle true, loop 2\"")
	musicShot := flag.String("music", "", "with -shot: albums, songs, podcasts, episodes, tape, setup, keys or menu; -card and -pos as with -shelf")
	menuShot := flag.Int("menu", -1, "with -shot: draw the menu with this line chosen")
	genreShot := flag.String("genre", "", "with -shot: the genre in the prompt")
	pos := flag.Float64("pos", 0, "with -shelf: how far between covers")
	rootFlag := flag.String("root", root, "card root")
	bootShot := flag.Float64("boot", -1, "with -shot: this far, 0 to 1, from the boot logo to the screen")
	pct := flag.Int("pct", 72, "with -shot: the battery")
	charging := flag.Bool("charging", false, "with -shot")
	blue := flag.Int("blue", blueUsed, "with -shot: 0 off, 1 on, 2 in use")
	clockShot := flag.Bool("clock", false, "with -shot: the clock; with -music it is that look and song")
	flag.Parse()
	root = *rootFlag
	if *shot != "" {
		previewStatus = &status{*pct, *charging, *blue}
	}

	ttf, _ = opentype.Parse(gomonobold.TTF)

	p := &picker{games: loadGames(), stats: map[string]*stat{}}
	dir := filepath.Join(root, ".userdata/shared/pick")
	statePath := filepath.Join(dir, "state.json")
	if b, err := os.ReadFile(statePath); err == nil {
		json.Unmarshal(b, &p.stats)
	}
	if len(p.games) == 0 {
		os.Exit(exitAllGames)
	}
	if *musicShot != "" {
		songs := &player{}
		j := newJukebox(songs)
		if *musicShot == "podcasts" || *musicShot == "episodes" {
			j.flip(shelfPods)
		}
		j.at, j.pos, j.song = *card, float64(*card)+*pos, 2
		j.view = map[string]int{"songs": viewSongs, "episodes": viewSongs, "tape": viewTape}[*musicShot]
		songs.queue, songs.at, songs.pos = j.albums[j.at].tracks, min(1, len(j.albums[j.at].tracks)-1), 83
		songs.queue[songs.at].secs = 224
		songs.recall(*orderShot)
		fr := make([]uint32, W*H)
		j.refresh(statusNow())
		j.draw(fr)
		own := &setup{back: j.sky, page: "Bluetooth", at: 1, btOn: true, wifiOn: true, looking: &exec.Cmd{},
			devices: []btDevice{{name: "Living room speaker", paired: true, connected: true}, {name: "Headphones", paired: true}, {name: "Earbuds"}}}
		switch *musicShot {
		case "setup":
			pack(own.draw(), fr)
		case "keys":
			own.typing = &keyboard{net: network{name: "Home Wi-Fi"}, text: "example123", x: 4, y: 1}
			pack(own.draw(), fr)
		}
		if *musicShot == "menu" {
			pack(renderAquaMenu(j.sky)(0, statusNow()), fr)
		}
		if *swapShot >= 0 { // to the next album, so that the two are different
			songs.queue, songs.at = j.albums[(*card+5)%len(j.albums)].tracks, 0
			j.eject(time.Now())
			j.refresh(statusNow())
			<-j.deck.ready
			s := &swap{from: j.tapeOff, to: j.tapeOn, still: j.still}
			s.frame(fr, j.deck, *swapShot)
		}
		if *growShot >= 0 {
			is := &island{soft: true, song: j.nowSong}
			is.settle(time.Now())
			g := &growth{small: make([]uint32, W*H), tape: slices.Clone(fr), sky: make([]uint32, W*H), face: is.portrait(), w: faceW, h: faceH, y: 12, base: rgb(between(is.look.top, is.look.low, 0.5))}
			pack(wordless(j.sky), g.sky)
			j.view = viewAlbums
			j.refresh(statusNow())
			j.draw(g.small)
			g.frame(fr, *growShot)
		}
		if *clockShot {
			s := j.nowSong()
			pack(clockFace(time.Now(), statusNow(), true, &s), fr)
		}
		if *bootShot >= 0 {
			dive(fr, bootLogo(), slices.Clone(fr), *bootShot)
		}
		writeFrame(*shot, fr, *isleShot, j.nowSong)
		return
	}
	if *yearShot != 0 {
		l := newTimeline(loadShelves(p.games))
		l.era = eraOf(*yearShot)
		if l.empty() {
			return
		}
		l.sel[l.era] = min(sort.SearchInts(l.when[l.era], *yearShot)+*card, len(l.games[l.era])-1)
		l.pos, l.warm, l.warmOf = float64(l.sel[l.era])+*pos, *warmShot, l.sel[l.era]
		l.askForCovers()
		for l.art[l.era].loading() {
			time.Sleep(10 * time.Millisecond)
		}
		l.settle(statusNow())
		fr := make([]uint32, W*H)
		l.draw(fr, 0)
		if *powerShot > 0 {
			t, dark := l.sets[l.era](), make([]uint32, W*H)
			t.dark(dark)
			t.power(fr, slices.Clone(fr), dark, *powerShot)
		}
		writeFrame(*shot, fr, *isleShot, nil)
		return
	}
	if *shelfShot != "" {
		b := newBrowser(p.games)
		b.goTo(*shelfShot, "")
		b.move(*card)
		b.pos = float64(*card) + *pos
		fr := make([]uint32, W*H)
		b.draw(statusNow(), fr, 0)
		time.Sleep(2 * time.Second)
		b.newCaption()
		b.draw(statusNow(), fr, 0)
		writeFrame(*shot, fr, *isleShot, nil)
		return
	}
	if *shot != "" {
		f, _ := os.Create(*shot)
		if *clockShot {
			png.Encode(f, clockFace(time.Now(), statusNow(), false, nil))
			f.Close()
			return
		}
		if *menuShot >= 0 {
			png.Encode(f, renderMenu(*menuShot, statusNow()))
			f.Close()
			return
		}
		img := render(p.games[*card], p.reason(*card), *genreShot, statusNow())
		if *bootShot >= 0 {
			fr := make([]uint32, W*H)
			pack(img, fr)
			dive(fr, bootLogo(), slices.Clone(fr), *bootShot)
			writeFrame(*shot, fr, "", nil)
			return
		}
		png.Encode(f, img)
		f.Close()
		return
	}
	save := func() {
		os.MkdirAll(dir, 0o755)
		b, _ := json.Marshal(p.stats)
		if os.WriteFile(statePath+".new", b, 0o644) == nil {
			os.Rename(statePath+".new", statePath)
		}
		syscall.Sync()
	}

	// Coming back from a game: note how long it lasted.
	if t, rom, ok := strings.Cut(readStr(startedFile), "\t"); ok {
		if s := p.stats[rom]; s != nil {
			sec, _ := strconv.ParseInt(t, 10, 64)
			if m := float64(time.Now().Unix()-sec) / 60; m > 0 && m < 180 {
				s.Minutes += m
				s.LastMin = m
			}
		}
		os.Remove(startedFile)
		save()
	}

	booting := !exists(bootedFile) // the logo is still on the screen
	os.WriteFile(bootedFile, nil, 0o644)

	// Powered off in the middle of a game: go straight back into it.
	auto := filepath.Join(root, ".userdata/shared/.minui/auto_resume.txt")
	if rom := strings.TrimPrefix(readStr(auto), "/Roms/"); rom != "" {
		os.Remove(auto)
		syscall.Sync()
		if strings.Contains(rom, "/") && queue(rom, "9") {
			os.Exit(exitPlay)
		}
	}

	scr, err := openScreen()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(exitAllGames)
	}
	ch := make(chan event, 64)
	devices := readStr("/proc/bus/input/devices")
	go readEvents(inputNamed(devices, "TRIMUI Player1", "event3"), ch) // buttons
	go readEvents(inputNamed(devices, "axp2202-pek", "event1"), ch)    // power
	go readEvents(inputNamed(devices, "sunxi-keyboard", "event0"), ch) // volume
	go watchCable(ch)                                                  // earphones on the USB-C port
	in := &input{ch: ch, last: time.Now(), music: sideSwitchOn()}
	songs := &player{}
	var box *jukebox
	inMenu := false
	var decades *timeline
	inYears := false // on its screen
	glows := newLights()
	songs.heard = glows.hear
	scr.isle = &island{ch: ch, song: func() nowSong { return box.nowSong() }}
	in.tick = func(now time.Time) time.Duration {
		is := scr.isle
		is.soft = in.music
		rest := false // the cassette screen shows the song itself
		if in.music && box != nil && (inMenu || box.view != viewTape) {
			_, _, _, rest = songs.now()
		}
		if rest != is.rest {
			is.rest, is.next = rest, time.Time{}
		}
		g := glow{true, false, ledGreen}
		if in.music && box != nil {
			g = box.glow()
		} else if inYears {
			g.c = decades.lamp()
		}
		if statusNow().low() {
			g = glow{}
		}
		glows.set(g)
		return scr.tick(now)
	}
	in.knob = func(kind int, down bool) {
		scr.isle.held, scr.isle.next = down, time.Time{}
		scr.isle.show(note{kind: kind}, time.Now())
	}
	in.ears = func(presses int) { // as on a phone: once play or pause, twice next, three times previous
		switch {
		case !in.music || box == nil:
		case presses == 1:
			songs.toggle()
		case presses == 2:
			box.another(1)
		default:
			box.another(-1)
		}
	}
	ears := &phones{say: scr.isle.tell}
	go ears.watch()
	songs.ready = ears.ready
	var leave func(code int)
	in.sleep = func(why int) {
		scr.dismiss()
		defer scr.dismiss()
		glows.set(glow{})
		_, _, playing, _ := songs.now()
		n := nap{scr: scr, songs: songs, ch: ch, soft: in.music, dark: why == sleepButton, chosen: why == sleepClock}
		n.song = func() nowSong { return box.nowSong() }
		n.free = func() { go ears.release() }
		n.ears = in.ears
		relight := func() {}
		if playing || pods.busy() || why == sleepClock || why == sleepIdle && powered() {
			var how int
			if how, relight = n.run(); how == restWoken {
				return
			} else if how == restPowerOff {
				relight()
				leave(exitPowerOff)
			}
		}
		fmt.Fprintln(os.Stderr, "sleeping")
		save()
		songs.note()
		pods.save()
		scr.show(image.NewRGBA(image.Rect(0, 0, W, H)))
		relight()
		exec.Command(filepath.Join(root, ".system/tg5040/bin/suspend")).Run()
	}
	lastSong := filepath.Join(dir, "music.txt") // "<seconds>\t<file>"
	lastOrder := filepath.Join(dir, "order.txt")
	leave = func(code int) {
		lighting.Wait()
		if t, pos, _, ok := songs.now(); ok {
			songs.stop()
			os.WriteFile(lastSong, []byte(fmt.Sprintf("%.0f\t%s", pos, t.path)), 0o644)
			os.WriteFile(lastOrder, []byte(songs.keep()), 0o644)
		}
		pods.save()
		glows.hand(glow{on: code != exitPowerOff && !statusNow().low(), c: ledGreen})
		save()
		os.Exit(code)
	}
	play := func(g game) {
		slot := "8" // NextUI's "start normally"
		if v := readStr(slotFile(g.path)); v != "" {
			slot = v
		}
		if !queue(g.path, slot) {
			return
		}
		s := p.stats[g.path]
		if s == nil {
			s = &stat{}
			p.stats[g.path] = s
		}
		s.Plays++
		s.Skips = 0
		s.Last, s.LastMin = time.Now().Unix(), 0
		addRecent(g)
		os.WriteFile(startedFile, []byte(fmt.Sprintf("%d\t%s", s.Last, g.path)), 0o644)
		scr.show(image.NewRGBA(image.Rect(0, 0, W, H)))
		leave(exitPlay)
	}

	// menu opens on the TrimUI button. place is where to come back to after Settings.
	next := func(cmd string) {
		os.WriteFile("/tmp/next", []byte(cmd), 0o644)
		leave(exitPlay)
	}
	nextSettings := "'" + filepath.Join(root, "Tools/tg5040/Settings.pak/launch.sh") + "'"
	var own *setup // music mode has its own settings
	menu := func(place string, render func(int, status) *image.RGBA) {
		at, k := 0, keyRedraw
		var shown status
		for {
			if st := statusNow(); k != 0 || st != shown {
				shown = st
				scr.show(render(at, st))
			}
			k = in.next(5 * time.Second)
			switch k {
			case keyUp:
				at = (at + len(menuItems) - 1) % len(menuItems)
			case keyDown:
				at = (at + 1) % len(menuItems)
			case keyB, keyMenu, keyMode, keyRedraw:
				return
			case keySelect:
				if in.music && box.toTape() {
					return
				}
			case keyPowerOff:
				leave(exitPowerOff)
			case keyA:
				switch menuItems[at][0] {
				case "Settings":
					if in.music {
						if own == nil {
							own = &setup{back: box.sky, more: func() { next(nextSettings) }}
						}
						switch own.run(in, scr) {
						case keyPowerOff:
							leave(exitPowerOff)
						case keyB:
							continue
						case keySelect:
							box.toTape()
						}
						return
					}
					if place != "" {
						os.WriteFile(placeFile, []byte(place), 0o644)
					}
					next(nextSettings)
				case "NextUI":
					leave(exitAllGames)
				case "Clock":
					in.doSleep(sleepClock)
					return
				case "Sleep":
					in.doSleep(sleepButton)
					return
				case "Restart":
					next("killall -TERM keymon.elf batmon.elf audiomon.elf; touch /tmp/reboot")
				case "Switch off":
					leave(exitPowerOff)
				}
			}
		}
	}

	// years shows the timeline, at a game if one is given. It reports whether the user went back.
	years := func(rom string) bool {
		if decades == nil {
			decades = newTimeline(loadShelves(p.games))
		}
		if decades.goTo(rom); decades.empty() {
			return true
		}
		for {
			inYears = true
			g, k := decades.run(in, scr)
			inYears = false
			switch k {
			case keyA:
				os.WriteFile(placeFile, []byte(timelineName+"\t"+g.path), 0o644)
				play(g)
			case keyMenu:
				menu(timelineName+"\t"+g.path, renderMenu)
				if in.music {
					return false
				}
			case keyMode:
				return false
			case keyB, keyY:
				os.Remove(placeFile)
				return true
			case keyStart:
				leave(exitAllGames)
			case keyPowerOff:
				leave(exitPowerOff)
			}
		}
	}
	var shelves *browser
	browse := func() {
		if shelves == nil {
			shelves = newBrowser(p.games)
			if name, rom, ok := strings.Cut(readStr(placeFile), "\t"); ok {
				shelves.goTo(name, rom)
			}
		}
		for {
			g, k := shelves.run(in, scr)
			switch k {
			case keyA:
				os.WriteFile(placeFile, []byte(shelves.shelves[shelves.at].name+"\t"+g.path), 0o644)
				play(g)
			case keyMenu:
				menu(shelves.shelves[shelves.at].name+"\t"+g.path, renderMenu)
				if in.music {
					return
				}
			case keyMode:
				return
			case keyY:
				if !years(g.path) {
					return
				}
			case keyB:
				os.Remove(placeFile)
				return
			case keyStart:
				leave(exitAllGames)
			case keyPowerOff:
				leave(exitPowerOff)
			}
		}
	}
	p.seq = []int{p.first()}
	var shown status
	show := func() {
		i := p.seq[p.at]
		shown = statusNow()
		img := render(p.games[i], p.reason(i), p.genre, shown)
		if booting {
			booting = false
			scr.boot(func() []uint32 { fr := make([]uint32, W*H); pack(img, fr); return fr })
			return
		}
		glows.blip()
		scr.show(img)
	}
	music := func() {
		if box == nil {
			load := func() []uint32 {
				start := time.Now()
				j := newJukebox(songs)
				fmt.Fprintln(os.Stderr, "music:", len(j.albums), "albums ready in", time.Since(start))
				sec, path, _ := strings.Cut(readStr(lastSong), "\t")
				all := songs.recall(readStr(lastOrder))
				pos, _ := strconv.ParseFloat(sec, 64)
				j.find(path, pos, all)
				pods.on = songs.episode
				go pods.watch(songs.note)
				box = j
				if !booting {
					return nil
				}
				fr := make([]uint32, W*H)
				j.refresh(statusNow())
				j.draw(fr)
				return fr
			}
			if booting {
				scr.boot(load)
				booting = false
			} else {
				scr.show(sky())
				load()
			}
		}
		for in.music {
			switch box.run(in, scr) {
			case keyMenu:
				inMenu = true
				menu("", renderAquaMenu(box.sky))
				inMenu = false
			case keyPowerOff:
				leave(exitPowerOff)
			}
		}
		songs.stop()
	}

	back := exists(placeFile) // from a game that was started from a shelf
	if !in.music && !back {
		show()
	}
	for {
		if in.music {
			music()
			if !back {
				show()
			}
		}
		if back {
			back = false
			if name, rom, _ := strings.Cut(readStr(placeFile), "\t"); name == timelineName {
				years(rom)
			} else {
				browse()
			}
			if !in.music {
				show()
			}
			continue
		}
		switch k := in.next(5 * time.Second); k {
		case 0:
			if statusNow() != shown {
				show()
			}
		case keyA:
			play(p.games[p.seq[p.at]])
		case keyStart:
			browse()
			if !in.music {
				show()
			}
		case keyY:
			years(p.games[p.seq[p.at]].path)
			if !in.music {
				show()
			}
		case keyRight:
			if p.at == len(p.seq)-1 {
				p.stat(p.seq[p.at]).Skips++
				p.seq = append(p.seq, p.choose())
			}
			p.at++
			show()
		case keyL2, keyR2:
			p.nextGenre(map[int]int{keyL2: -1, keyR2: 1}[k])
			p.seq = append(p.seq[:p.at+1], p.choose())
			p.at++
			show()
		case keyLeft:
			if p.at > 0 {
				p.at--
				show()
			}
		case keyMenu:
			menu("", renderMenu)
			show()
		case keyMode:
		case keyRedraw:
			show()
		case keyPowerOff:
			leave(exitPowerOff)
		}
	}
}
