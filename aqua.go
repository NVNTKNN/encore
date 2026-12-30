package main

import (
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	_ "golang.org/x/image/bmp"
	"golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/vector"
)

// Music mode: soft, glossy, about 2003.

var (
	ink     = color.RGBA{24, 52, 84, 255}
	inkSoft = color.RGBA{62, 96, 130, 255}
	white   = color.RGBA{255, 255, 255, 255}
	aquaTop = color.RGBA{92, 178, 240, 255}
	aquaLow = color.RGBA{14, 104, 182, 255}
	lcdTop  = color.RGBA{247, 250, 234, 255}
	lcdLow  = color.RGBA{224, 234, 204, 255}
	lcdInk  = color.RGBA{44, 58, 38, 255}
	lcdSoft = color.RGBA{92, 110, 78, 255}
)

const (
	aquaTitle = 36.0
	aquaBody  = 26.0
	aquaSmall = 22.0
)

var softFont *opentype.Font // rounded, and it has Japanese; NextUI keeps it on the card

func soft(size float64) font.Face {
	if softFont == nil {
		b, _ := os.ReadFile(filepath.Join(root, ".system/res/font1.ttf"))
		if softFont, _ = opentype.Parse(b); softFont == nil {
			softFont = ttf
		}
	}
	return faceOf(softFont, size)
}

func softWidth(size float64, s string) int { return widest(soft(size), []string{s}) }

// clip cuts a line short to fit.
func clip(size float64, s string, room int) string {
	if softWidth(size, s) <= room {
		return s
	}
	r := []rune(s)
	for len(r) > 1 && softWidth(size, string(r)+"...") > room {
		r = r[:len(r)-1]
	}
	return strings.TrimRight(string(r), " (-,") + "..."
}

func centred(img *image.RGBA, size float64, c color.Color, mid, y int, s string) {
	text(img, soft(size), c, mid-softWidth(size, s)/2, y, s)
}

// ---- shapes ----

// fade is a top-to-bottom gradient over a rectangle.
type fade struct {
	r        image.Rectangle
	from, to color.RGBA
}

func (f fade) ColorModel() color.Model { return color.RGBAModel }
func (f fade) Bounds() image.Rectangle { return f.r }
func (f fade) At(_, y int) color.Color {
	n, d := y-f.r.Min.Y, max(f.r.Dy()-1, 1)
	m := func(a, b uint8) uint8 { return uint8(int(a) + (int(b)-int(a))*n/d) }
	return color.RGBA{m(f.from.R, f.to.R), m(f.from.G, f.to.G), m(f.from.B, f.to.B), m(f.from.A, f.to.A)}
}

// cut turns a path into a stencil.
func cut(w, h int, path func(z *vector.Rasterizer)) *image.Alpha {
	z := vector.NewRasterizer(w, h)
	path(z)
	mask := image.NewAlpha(image.Rect(0, 0, w, h))
	z.Draw(mask, mask.Rect, image.Opaque, image.Point{})
	return mask
}

func shape(img *image.RGBA, r image.Rectangle, from, to color.RGBA, path func(z *vector.Rasterizer)) {
	paint(img, r, from, to, cut(r.Dx(), r.Dy(), path))
}

// paint puts a gradient on img through a stencil the size of r.
func paint(img *image.RGBA, r image.Rectangle, from, to color.RGBA, mask *image.Alpha) {
	colours := fade{r, from, to}
	box := r.Intersect(img.Rect)
	for y := box.Min.Y; y < box.Max.Y; y++ {
		c := colours.At(0, y).(color.RGBA) // already multiplied by its strength
		line := mask.Pix[(y-r.Min.Y)*mask.Stride+box.Min.X-r.Min.X:]
		row := img.Pix[img.PixOffset(box.Min.X, y):]
		for x := 0; x < box.Dx(); x++ {
			a := uint32(line[x])
			if a == 0 {
				continue
			}
			p := row[x*4 : x*4+4 : x*4+4]
			if a == 255 && c.A == 255 {
				p[0], p[1], p[2] = c.R, c.G, c.B
				continue
			}
			n := 255 - uint32(c.A)*a/255
			p[0] = uint8((uint32(c.R)*a + uint32(p[0])*n) / 255)
			p[1] = uint8((uint32(c.G)*a + uint32(p[1])*n) / 255)
			p[2] = uint8((uint32(c.B)*a + uint32(p[2])*n) / 255)
		}
	}
}

// bend describes a corner: a superellipse that is as round as a circle of size rad where the
// corner turns, but eases into the sides over a longer stretch. With no room for that, as on
// pills and dots, it becomes the circle itself.
//
// Corners inside each other share a centre when the inner rad is the outer rad less the gap.
func bend(rad, room float64) (reach, power float64) {
	rad = min(rad, room)
	if rad <= 0 {
		return 0, 2
	}
	reach = min(1.42*rad, room)
	return reach, -math.Ln2 / math.Log(1-(1-math.Sqrt2/2)*rad/reach)
}

// corners is a box with one size of corner at the top and one at the bottom.
func corners(wide, high int, top, low float32) func(z *vector.Rasterizer) {
	return cornersOf(wide, high, top, low, bend)
}

// circle is the corner of real things, such as a cassette: a quarter of a circle and no more.
func circle(rad, room float64) (reach, power float64) { return min(rad, room), 2 }

func cornersOf(wide, high int, top, low float32, bend func(rad, room float64) (reach, power float64)) func(z *vector.Rasterizer) {
	return func(z *vector.Rasterizer) {
		w, h := float32(wide), float32(high)
		first := true
		corner := func(rad float32, right, bottom bool) {
			room := float64(w) / 2
			if rad > 0 {
				room = min(room, float64(h*rad/(top+low)))
			}
			reach, power := bend(float64(rad), room)
			const steps = 16
			for i := 0; i <= steps; i++ {
				t := float64(i) / steps
				if right != bottom { // keep going clockwise
					t = 1 - t
				}
				sin, cos := math.Sincos(t * math.Pi / 2)
				x := float32(reach * (1 - math.Pow(max(cos, 0), 2/power)))
				y := float32(reach * (1 - math.Pow(sin, 2/power)))
				if right {
					x = w - x
				}
				if bottom {
					y = h - y
				}
				if first {
					z.MoveTo(x, y)
					first = false
				}
				z.LineTo(x, y)
			}
		}
		corner(top, false, false)
		corner(top, true, false)
		corner(low, true, true)
		corner(low, false, true)
		z.ClosePath()
	}
}

// Finished stencils of rounded boxes are kept: cutting one takes longer than painting through it.
var stencils = struct {
	sync.Mutex
	cut  map[[3]int]*image.Alpha
	size int
}{cut: map[[3]int]*image.Alpha{}}

func rounded(img *image.RGBA, r image.Rectangle, rad float32, from, to color.RGBA) {
	k := [3]int{r.Dx(), r.Dy(), int(rad * 16)}
	stencils.Lock()
	mask := stencils.cut[k]
	stencils.Unlock()
	if mask == nil {
		mask = cut(r.Dx(), r.Dy(), corners(r.Dx(), r.Dy(), rad, rad))
		stencils.Lock()
		if stencils.size += len(mask.Pix); stencils.size > 6<<20 {
			clear(stencils.cut)
			stencils.size = len(mask.Pix)
		}
		stencils.cut[k] = mask
		stencils.Unlock()
	}
	paint(img, r, from, to, mask)
}

func glass(a uint8) color.RGBA { return color.RGBA{a, a, a, a} } // see-through white

// tinted is a see-through colour; Go wants it already multiplied by its strength.
func tinted(r, g, b, a int) color.RGBA {
	return color.RGBA{uint8(r * a / 255), uint8(g * a / 255), uint8(b * a / 255), uint8(a)}
}

// gel is the shiny blue button of the time.
func gel(img *image.RGBA, r image.Rectangle, rad float32) {
	rounded(img, r, rad, color.RGBA{8, 78, 146, 255}, color.RGBA{8, 78, 146, 255})
	r = r.Inset(1)
	rounded(img, r, rad-1, aquaTop, aquaLow)
	top := r.Inset(2)
	top.Max.Y = r.Min.Y + r.Dy()/2
	shape(img, top, glass(130), glass(30), corners(top.Dx(), top.Dy(), rad-3, 0))
}

func playIcon(img *image.RGBA, r image.Rectangle, c color.RGBA, playing bool) {
	if playing { // two bars
		w := r.Dx() * 3 / 10
		rounded(img, image.Rect(r.Min.X+w/3, r.Min.Y, r.Min.X+w/3+w, r.Max.Y), 2, c, c)
		rounded(img, image.Rect(r.Max.X-w/3-w, r.Min.Y, r.Max.X-w/3, r.Max.Y), 2, c, c)
		return
	}
	shape(img, r, c, c, func(z *vector.Rasterizer) {
		w, h := float32(r.Dx()), float32(r.Dy())
		z.MoveTo(w*0.12, 0)
		z.LineTo(w, h/2)
		z.LineTo(w*0.12, h)
		z.ClosePath()
	})
}

// sky is the backdrop: pale blue, soft light, two slow curves and a glossy floor.
func sky() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, W, H))
	lights := [][4]float64{{170, 170, 260, .55}, {860, 130, 320, .45}, {600, 420, 420, .5}, {930, 560, 130, .22}, {90, 520, 90, .2}, {300, 90, 60, .16}}
	parallel(H, func(from, to int) {
		for y := from; y < to; y++ {
			v := float64(y) / H
			for x := 0; x < W; x++ {
				r, g, b := 168+62*v, 214+26*v, 244+6*v
				a := 0.0
				for _, l := range lights {
					d := math.Hypot(float64(x)-l[0], float64(y)-l[1]) / l[2]
					if d < 1 {
						a += (1 - d*d) * (1 - d*d) * l[3]
					}
				}
				wave := 330 + 90*math.Sin(float64(x)/250+0.6)
				if d := float64(y) - wave; d > 0 && d < 150 {
					a += 0.20 * (1 - d/150)
				}
				wave = 420 + 70*math.Sin(float64(x)/320+2.4)
				if d := float64(y) - wave; d > 0 && d < 120 {
					a += 0.16 * (1 - d/120)
				}
				a = min(a, 0.9)
				p := img.Pix[y*img.Stride+x*4:]
				p[0], p[1], p[2], p[3] = uint8(r+(255-r)*a), uint8(g+(255-g)*a), uint8(b+(255-b)*a), 255
			}
		}
	})
	return img
}

// glow is what the lights show in music mode.
func (j *jukebox) glow() glow {
	t, _, playing, loaded := j.p.now()
	if !loaded {
		return glow{true, false, color.RGBA{40, 130, 255, 255}}
	}
	if j.lampFor != t.album {
		j.lampFor, j.lamp = t.album, plasticOf(t.album.pic).lamp()
	}
	return glow{true, playing, j.lamp}
}

// ---- colour covers ----

type photo struct {
	w, h int
	pix  []uint32 // column by column
	full []uint32 // the same in colour, on screens without it

	side  []uint32 // of a box, column by column from the front to the back
	sideW int
	cut   []int // how far down each column begins, where corners are round
}

func (a *album) picture() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, 340, 340))
	for _, name := range []string{"cover.bmp", "cover.jpg", "cover.jpeg", "cover.png", "folder.jpg"} {
		f, err := os.Open(filepath.Join(a.dir, name))
		if err != nil {
			continue
		}
		defer f.Close()
		if art, _, err := image.Decode(f); err == nil {
			draw.ApproxBiLinear.Scale(img, img.Bounds(), art, art.Bounds(), draw.Src, nil)
			return img
		}
	}
	draw.Draw(img, img.Bounds(), fade{img.Bounds(), aquaTop, aquaLow}, image.Point{}, draw.Src)
	for i, l := range wrap(soft(aquaTitle), a.title, 290) {
		text(img, soft(aquaTitle), white, 26, 70+i*44, l)
	}
	return img
}

func columns(img *image.RGBA) *photo {
	t := &photo{w: img.Rect.Dx(), h: img.Rect.Dy(), pix: make([]uint32, img.Rect.Dx()*img.Rect.Dy())}
	for x := 0; x < t.w; x++ {
		for y := 0; y < t.h; y++ {
			p := img.Pix[y*img.Stride+x*4:]
			r, g, b := int(p[0]), int(p[1]), int(p[2])
			if x < 2 || y < 2 || x >= t.w-2 || y >= t.h-2 {
				r, g, b = (r+510)/3, (g+510)/3, (b+510)/3 // soft white edge
			}
			t.pix[x*t.h+y] = bgra(r, g, b)
		}
	}
	return t
}

// mix blends two pixels: a of 256 parts of p, the rest q.
func mix(p, q, a uint32) uint32 {
	rb := ((p&0xff00ff)*a + (q&0xff00ff)*(256-a)) >> 8 & 0xff00ff
	g := ((p&0xff00)*a + (q&0xff00)*(256-a)) >> 8 & 0xff00
	return 0xff000000 | rb | g
}

const flowTop, flowH = 112, 448

// drawPhoto is drawCover in colour, on whatever is already there.
func drawPhoto(f []uint32, t *photo, p float64, from, to int) {
	a := math.Max(-1, math.Min(1, p))
	xo := a*275 + (p-a)*92
	z0 := depth + math.Abs(a)*190
	sin, cos := math.Sincos(a * 62 * math.Pi / 180)
	const haze = 0xffdceefa
	clear := uint32(256 - 70*math.Abs(a))
	const eye, stand = 300 - flowTop, 170.0
	half := float64(t.w) / 2
	edge := func(u float64) float64 { return W/2 + depth*(xo+u*cos)/(z0-u*sin) }
	x0, x1 := edge(-half), edge(half)
	for x := max(from, int(math.Ceil(x0))); x < min(to, int(math.Ceil(x1))); x++ {
		s := (float64(x) - W/2) / depth
		u := (s*z0 - xo) / (cos + s*sin)
		col := int(u + half)
		if col < 0 || col >= t.w {
			continue
		}
		scale := depth / (z0 - u*sin)
		src := t.pix[col*t.h : (col+1)*t.h]
		top := eye + stand*scale - float64(t.h)*scale
		dv := int(65536 / scale)
		y := max(0, int(math.Ceil(top)))
		v := int((float64(y) - top) * 65536 / scale)
		dst := f[x*flowH+y : (x+1)*flowH]
		n := min(len(dst), (t.h<<16-v+dv-1)/dv)
		if clear == 256 {
			for i := range dst[:n] {
				dst[i] = src[v>>16]
				v += dv
			}
		} else {
			for i := range dst[:n] {
				dst[i] = mix(src[v>>16], haze, clear)
				v += dv
			}
		}
		dst = dst[n:]
		v = (t.h - 1) << 16
		for i := range dst[:min(80, len(dst), v/dv)] {
			dst[i] = mix(mix(src[v>>16], haze, clear), dst[i], uint32(80-i))
			v -= dv
		}
	}
}

// ---- the two music screens ----

const (
	viewAlbums = iota
	viewSongs
	viewTape
	viewPhone // the code for adding podcasts
)

type jukebox struct {
	albums    []*album
	shelf     int     // music or podcasts,
	racks     [2]rack // and the one that is not in albums and at
	news      int     // the version of the podcast shelf
	phone     *phonePage
	called    time.Time // when that was opened
	p         *player
	sky       *image.RGBA
	at        int
	pos       float64
	view      int // albums, songs or the tape
	shown     int // the view on the screen
	g         *growth
	blankTape *image.RGBA // for this album,
	blankFor  *album
	colour    plastic // in this colour
	lampFor   *album
	lamp      color.RGBA // for the lights
	from      int        // the view to go back to from the tape
	wind      winder
	on        string // the song on the cassette screen
	deck      *deck
	swap      *swap        // while the cassette is being changed
	tapeOn    []uint32     // the cassette in the deck, on a page of its own,
	tapeOff   []uint32     // the one before it
	pushed    [2]time.Time // until when the keys for the previous and next song are down
	keys      [5]bool      // which are down on still
	lit       int          // blocks of the progress line
	done      float64      // how much of the song is over, as last drawn
	tape      *tape
	tapeStill *image.RGBA
	count     int
	song      int
	still     []uint32 // the finished screen without covers
	band      []uint32 // the sky behind the covers, column by column
	work      []uint32
	seen      string // what the main part of still shows
	barFor    string // its top bar,
	second    int    // and its clock
	bar       *image.RGBA
	barKey    string
	page      *image.RGBA
	pageOf    int
}

func newJukebox(p *player) *jukebox {
	j := &jukebox{albums: loadAlbums(), p: p, sky: sky(), still: make([]uint32, W*H),
		band: make([]uint32, W*flowH), work: make([]uint32, W*flowH), pageOf: -1}
	soft(aquaBody)
	parallel(len(j.albums), func(from, to int) {
		for i := from; i < to; i++ {
			a := j.albums[i]
			a.pic = a.picture()
			a.art = columns(a.pic)
		}
	})
	for x := 0; x < W; x++ {
		for y := 0; y < flowH; y++ {
			p := j.sky.Pix[(y+flowTop)*j.sky.Stride+x*4:]
			j.band[x*flowH+y] = bgra(int(p[0]), int(p[1]), int(p[2]))
		}
	}
	j.tapeOn, j.tapeOff = make([]uint32, W*H), make([]uint32, W*H)
	j.deck = newDeck()
	j.g = &growth{small: make([]uint32, W*H), tape: make([]uint32, W*H), sky: make([]uint32, W*H)}
	pack(wordless(j.sky), j.g.sky)
	pods.load()
	j.restock()
	return j
}

func pack(img *image.RGBA, dst []uint32) {
	parallel(img.Rect.Dy(), func(from, to int) {
		for i := from * W; i < to*W; i++ {
			p := img.Pix[i*4 : i*4+4 : i*4+4]
			dst[i] = 0xff000000 | uint32(p[0])<<16 | uint32(p[1])<<8 | uint32(p[2])
		}
	})
}

const barH = 96

// drawBar fills the top of still with the display that shows what is on, as iTunes did.
// Only the clock and the progress line are drawn every second; the rest is kept.
func (j *jukebox) drawBar(st status) {
	_, _, _, loaded := j.p.now()
	if key := fmt.Sprint(loaded, st, j.shelf); key != j.barKey {
		j.barKey = key
		j.bar = image.NewRGBA(image.Rect(0, 0, W, barH))
		copy(j.bar.Pix, j.sky.Pix)
		j.barBase(j.bar, st, loaded)
	}
	pack(j.bar, j.still)
}

func barGlass(img *image.RGBA) {
	draw.Draw(img, img.Rect, fade{img.Rect, glass(190), glass(90)}, image.Point{}, draw.Over)
	draw.Draw(img, image.Rect(0, barH-1, W, barH), image.NewUniform(tinted(70, 110, 140, 110)), image.Point{}, draw.Over)
}

func (j *jukebox) barBase(img *image.RGBA, st status, loaded bool) {
	barGlass(img)
	text(img, soft(aquaTitle), ink, 40, 61, j.name())
	softStatus(img, st, inkSoft)
	if !loaded && j.shelf == shelfMusic { // the island comes here once there is a song
		centred(img, aquaBody, inkSoft, W/2, 57, "Pick an album, or press X")
	}
}

func (j *jukebox) name() string { return [...]string{"Music", "Podcasts"}[j.shelf] }

func (j *jukebox) nowSong() nowSong {
	t, pos, playing, _ := j.p.now()
	return nowSong{t.title, pos, t.secs, playing, t.album, t.album.pic}
}

// buttons draws the key hints as little gel buttons, centred.
func aquaHints(img *image.RGBA, hs [][2]string) {
	const pad, gap = 13, 30
	wide := -gap
	for _, h := range hs {
		wide += softWidth(aquaSmall, h[0]) + 2*pad + 10 + softWidth(aquaSmall, h[1]) + gap
	}
	x := (W - wide) / 2
	for _, h := range hs {
		w := softWidth(aquaSmall, h[0]) + 2*pad
		gel(img, image.Rect(x, 704, x+w, 740), 18)
		text(img, soft(aquaSmall), white, x+pad, 730, h[0])
		x += w + 10
		x = text(img, soft(aquaSmall), ink, x, 730, h[1]) + gap
	}
}

func startHint(playing bool) [2]string {
	if playing {
		return [2]string{"Start", "pause"}
	}
	return [2]string{"Start", "play"}
}

// drawEmpty says where the music goes, when there is none.
func (j *jukebox) drawEmpty(st status) *image.RGBA {
	img := image.NewRGBA(j.sky.Rect)
	copy(img.Pix, j.sky.Pix)
	barGlass(img.SubImage(image.Rect(0, 0, W, barH)).(*image.RGBA))
	text(img, soft(aquaTitle), ink, 40, 61, j.name())
	softStatus(img, st, inkSoft)
	if j.shelf == shelfPods {
		j.emptyPods(img)
		return img
	}
	aquaHints(img, [][2]string{{"Y", "podcasts"}})
	centred(img, aquaTitle, ink, W/2, 350, "No music on the card yet")
	centred(img, aquaBody, inkSoft, W/2, 410, "Put FLAC or MP3 files in Music / Artist / Album")
	centred(img, aquaBody, inkSoft, W/2, 450, "with the cover as cover.jpg, and start the Brick again")
	return img
}

func (j *jukebox) drawAlbums() *image.RGBA {
	img := image.NewRGBA(j.sky.Rect)
	copy(img.Pix, j.sky.Pix)
	a := j.albums[j.at]
	centred(img, aquaTitle, ink, W/2, 606, clip(aquaTitle, a.title, W-120))
	line := a.artist
	if a.year != "" {
		line += "  ·  " + a.year
	}
	centred(img, aquaBody, inkSoft, W/2, 648, clip(aquaBody, line, W-120))
	hs := [][2]string{{"A", "songs"}, {"X", "shuffle all"}, {"Y", "podcasts"}}
	if _, _, playing, loaded := j.p.now(); loaded {
		hs = append(hs, [2]string{"Select", "now playing"}, startHint(playing))
	}
	aquaHints(img, hs)
	return img
}

const listRows, rowH = 9, 58

func (j *jukebox) drawSongs() *image.RGBA {
	a := j.albums[j.at]
	if j.pageOf != j.at { // the parts that stay put while moving through the songs
		j.pageOf = j.at
		j.page = image.NewRGBA(j.sky.Rect)
		copy(j.page.Pix, j.sky.Pix)
		at := image.Rect(40, 128, 340, 428)
		rounded(j.page, at.Inset(-3).Add(image.Pt(0, 4)), 3, tinted(20, 50, 90, 60), tinted(20, 50, 90, 80))
		draw.ApproxBiLinear.Scale(j.page, at, a.pic, a.pic.Rect, draw.Src, nil)
		y := 480
		for i, l := range wrap(soft(30), a.title, 300) {
			if i < 3 {
				text(j.page, soft(30), ink, 40, y, clip(30, l, 310))
				y += 38
			}
		}
		text(j.page, soft(aquaBody), inkSoft, 40, y+4, clip(aquaBody, a.artist, 310))
		text(j.page, soft(aquaBody), inkSoft, 40, y+40, a.year)
		listPanel(j.page)
	}
	img := image.NewRGBA(j.sky.Rect)
	copy(img.Pix, j.page.Pix)
	on, _, playing, loaded := j.p.now()
	top := max(0, min(j.song-listRows/2, len(a.tracks)-listRows))
	for i := top; i < min(top+listRows, len(a.tracks)); i++ {
		t := a.tracks[i]
		r := image.Rect(372, 120+(i-top)*rowH, 988, 120+(i-top+1)*rowH)
		name, side := ink, inkSoft
		if i == j.song {
			gel(img, r.Inset(2), 14)
			name, side = white, white
		}
		y := r.Min.Y + 38
		if loaded && on.path == t.path {
			playIcon(img, image.Rect(392, y-18, 408, y), side, !playing)
		} else {
			n := fmt.Sprint(i + 1)
			text(img, soft(aquaSmall), side, 412-softWidth(aquaSmall, n), y, n)
		}
		long := ""
		if t.secs > 0 {
			long = clock(t.secs)
		}
		w := softWidth(aquaSmall, long)
		text(img, soft(aquaSmall), side, 968-w, y, long)
		text(img, soft(aquaBody), name, 430, y, clip(aquaBody, t.title, 968-w-20-430))
	}
	if len(a.tracks) > listRows { // where in the list
		scrollMark(img, image.Rect(989, 112+28, 993, 112+listRows*rowH+16-28), top, listRows, len(a.tracks))
	}
	aquaHints(img, [][2]string{{"A", "play"}, {"B", "albums"}, {"L1/R1", "album"}, {"L2", "shuffle"}, {"R2", "loop"}, startHint(playing)})
	return img
}

// scrollMark shows which part of a long list is in view, inside its track.
func scrollMark(img *image.RGBA, track image.Rectangle, top, show, all int) {
	h := track.Dy() * show / all
	track.Min.Y += (track.Dy() - h) * top / (all - show)
	track.Max.Y = track.Min.Y + h
	rounded(img, track, 2, aquaTop, aquaLow)
}

// refresh brings still up to date and says which parts changed.
func (j *jukebox) refresh(st status) (main, bar, clock bool) {
	if len(j.albums) == 0 && j.view != viewPhone {
		pack(j.drawEmpty(st), j.still)
		return true, true, true
	}
	t, pos, playing, _ := j.p.now()
	key := fmt.Sprint(j.view, j.at, j.song, t.path, playing, j.shelf)
	if j.shelf == shelfPods {
		key += fmt.Sprint(j.news)
	}
	if j.view == viewTape {
		shuffle, loop := j.p.modes()
		key = fmt.Sprint(t.path, j.p.half(), st, shuffle, loop)
	}
	if key != j.seen {
		j.seen, main = key, true
		switch {
		case j.view == viewPhone:
			pack(j.drawPhone(), j.still)
		case j.view == viewSongs && j.shelf == shelfPods:
			pack(j.drawEpisodes(), j.still)
		case j.view == viewSongs:
			pack(j.drawSongs(), j.still)
		case j.view == viewTape:
			pack(j.drawCassette(), j.tapeOn)
			j.reel(j.tapeOn, j.played())
			j.tapeStill = j.drawTape(st)
			pack(j.tapeStill, j.still)
			j.deck.draw(j.still, j.tapeOn, 0)
			j.keyPad(time.Now(), true)
		case j.shelf == shelfPods:
			pack(j.drawShow(), j.still)
		default:
			pack(j.drawAlbums(), j.still)
		}
	}
	if _, _, _, loaded := j.p.now(); j.view != viewTape && (main || fmt.Sprint(loaded, st, j.shelf) != j.barFor) {
		j.barFor, bar = fmt.Sprint(loaded, st, j.shelf), true
		j.drawBar(st)
	}
	if second := int(pos); j.view == viewTape && (main || second != j.second) { // only the cassette screen has a clock
		j.second, clock = second, true
		j.drawProgress(main)
	}
	return
}

// turn draws the reels where they are now; all says whether the page has none of it yet.
func (j *jukebox) turn(page []uint32, all bool) {
	j.done = j.played()
	j.tape.frame(page, j.still, j.done, j.count, all)
}

// played is how much of the song is over, 0 to 1.
func (j *jukebox) played() float64 {
	t, pos, _, _ := j.p.now()
	if t.secs > 0 {
		return min(pos/t.secs, 1)
	}
	return 0
}

// draw puts the whole view on a page.
func (j *jukebox) draw(page []uint32) {
	if j.view != viewAlbums || len(j.albums) == 0 {
		parallel(H, func(a, b int) { copy(page[a*W:b*W], j.still[a*W:b*W]) })
		if j.view == viewTape {
			j.turn(page, true)
		}
		return
	}
	mid := int(math.Round(j.pos))
	parallel(W, func(from, to int) {
		copy(j.work[from*flowH:to*flowH], j.band[from*flowH:to*flowH])
		for d := 6; d >= 0; d-- {
			for _, i := range []int{mid - d, mid + d} {
				if i >= 0 && i < len(j.albums) {
					drawPhoto(j.work, j.albums[i].art, float64(i)-j.pos, from, to)
				}
			}
		}
	})
	copy(page[:flowTop*W], j.still)
	copy(page[(flowTop+flowH)*W:], j.still[(flowTop+flowH)*W:])
	parallel(flowH/8, func(from, to int) {
		var rows [8][W]uint32
		for g := from * 8; g < to*8; g += 8 {
			for x := 0; x < W; x++ {
				c := j.work[x*flowH+g:][:8]
				for i := range rows {
					rows[i][x] = c[i]
				}
			}
			for i := range rows {
				copy(page[(flowTop+g+i)*W:], rows[i][:])
			}
		}
	})
}

func renderAquaMenu(back *image.RGBA) func(at int, st status) *image.RGBA {
	return func(at int, st status) *image.RGBA {
		img := image.NewRGBA(back.Rect)
		copy(img.Pix, back.Pix)
		var rows []row
		for _, it := range menuItems {
			rows = append(rows, row{name: it[0], note: it[1]})
		}
		pane(img, "Menu", rows, at, false)
		softStatus(img, st, inkSoft)
		centred(img, aquaBody, inkSoft, W/2, 652, sideSwitch)
		aquaHints(img, [][2]string{{"A", "choose"}, {"B", "back"}})
		return img
	}
}

// run is music mode. It ends when the side switch moves, or on the menu or power button.
func (j *jukebox) run(in *input, scr *screen) int {
	defer func() { in.repeat = false }()
	defer j.lift()
	defer j.hangUp()
	j.seen, j.on, j.swap = "", "", nil
	last, redraw := time.Now(), true
	var frames int
	var busy, slowest time.Duration
	defer func() {
		if frames > 0 {
			fmt.Fprintf(os.Stderr, "music: %d frames, %v each, slowest %v\n", frames, busy/time.Duration(frames), slowest)
		}
	}()
	for {
		if j.shelf == shelfPods {
			pods.dress()
		}
		j.restock()
		target := float64(j.at)
		moving := j.view == viewAlbums && j.pos != target
		if moving || redraw {
			now := time.Now()
			dt := math.Min(now.Sub(last).Seconds(), 0.05)
			j.pos += (target - j.pos) * (1 - math.Exp(-dt*11))
			if math.Abs(target-j.pos) < 0.004 {
				j.pos = target
			}
			last = now
			t, _, _, _ := j.p.now()
			if j.view == viewTape && j.shown == viewTape && j.on != "" && j.on != t.path {
				j.eject(now)
			}
			main, bar, clock := j.refresh(statusNow())
			if main && j.shown != j.view && (j.shown == viewTape || j.view == viewTape) {
				j.swap = nil
				j.grow(scr)
			}
			j.shown, j.on = j.view, ""
			if j.view == viewTape {
				j.on = t.path
			}
			moved := j.view == viewTape && j.keyPad(now, false)
			if j.swap != nil {
				s := j.swap
				s.from, s.to, s.still = j.tapeOff, j.tapeOn, j.still
				page := scr.hidden()
				scr.version[page] = 0
				if p := s.at(now); p < 1 {
					<-j.deck.ready
					s.frame(scr.pages[page], j.deck, p)
					s.frames++
				} else {
					fmt.Fprintf(os.Stderr, "swap: %d frames in %v\n", s.frames, now.Sub(s.start))
					j.swap = nil
					j.draw(scr.pages[page])
				}
				scr.reveal(page)
			} else if moving || main {
				page := scr.hidden()
				scr.version[page] = 0
				j.draw(scr.pages[page])
				scr.reveal(page)
			} else {
				if bar {
					scr.patch(0, barH, j.still)
				}
				if clock {
					scr.patch(progress.Min.Y, progress.Max.Y, j.still)
				}
				if moved {
					scr.patch(keyRow, H, j.still)
				}
			}
			took := time.Since(now)
			frames, busy, slowest = frames+1, busy+took, max(slowest, took)
			redraw = false
		}
		wait := 5 * time.Second
		if _, _, playing, _ := j.p.now(); playing {
			wait = 500 * time.Millisecond // the clock
			if j.view == viewTape && j.swap == nil && !j.wind.winding {
				wait = 50 * time.Millisecond
				j.count += 2
				j.turn(scr.pages[scr.page], false)
			}
		}
		if j.held(in.held, time.Now()) {
			wait = 15 * time.Millisecond
			if j.wind.winding && j.view == viewTape && j.swap == nil {
				j.count += 3 * j.wind.dir
				j.turn(scr.pages[scr.page], false)
				j.drawProgress(false)
				scr.patch(progress.Min.Y, progress.Max.Y, j.still)
			}
		}
		for _, t := range j.pushed { // the key comes up again
			if left := time.Until(t); j.view == viewTape && left > 0 {
				wait = min(wait, left+time.Millisecond)
			}
		}
		if j.shelf == shelfPods && (j.view == viewPhone || pods.busy()) {
			wait = min(wait, 500*time.Millisecond)
		}
		if j.view == viewPhone && time.Since(j.called) < 10*time.Minute {
			in.last = time.Now() // someone is busy with the phone
		}
		if moving || j.swap != nil {
			wait = time.Millisecond
		}
		// holding a direction walks through albums and songs, but winds or changes a song only once
		in.repeat = j.view == viewAlbums && (in.held == keyLeft || in.held == keyRight) ||
			j.view == viewSongs && (in.held == keyUp || in.held == keyDown)
		k := in.next(wait)
		if k != 0 && !moving {
			last = time.Now()
		}
		redraw = k != 0 || !moving
		if len(j.albums) == 0 || j.view == viewPhone { // nothing to play, only ways out
			switch k {
			case keyMenu, keyMode, keyPowerOff:
				return k
			case keyRedraw:
				j.seen = ""
			case keyB:
				j.hangUp()
			case keyL2:
				if j.view == viewPhone {
					j.hangUp()
				} else if j.shelf == shelfPods {
					j.callPhone()
				}
			case keyX:
				if j.shelf == shelfPods {
					pods.check()
				}
			case keyY:
				j.hangUp()
				j.flip(1 - j.shelf)
			case keySelect:
				if j.view != viewPhone {
					j.toTape()
				}
			case keyStart:
				if _, _, _, loaded := j.p.now(); loaded {
					j.p.toggle()
				}
			}
			continue
		}
		songs := j.albums[j.at].tracks
		switch k {
		case keyMenu, keyMode, keyPowerOff:
			return k
		case keyRedraw: // something else was on the screen
			j.seen = ""
		case keyStart:
			if _, _, _, loaded := j.p.now(); loaded {
				j.p.toggle()
			} else if q := j.albums[j.at].playable(); len(q) > 0 {
				j.p.play(q, upNext(q))
			}
		case keyX:
			if j.shelf == shelfPods {
				pods.check()
				continue
			}
			j.p.playAll(everySong(j.albums))
			j.toTape()
		case keyY:
			j.flip(1 - j.shelf)
			j.view = viewAlbums
			target = j.pos
		case keySelect:
			if j.view == viewTape {
				j.view = j.from
			} else {
				j.toTape()
			}
		case keyL2, keyR2:
			if j.shelf == shelfPods {
				if k == keyL2 && j.view != viewTape {
					j.callPhone()
				}
				continue
			}
			var n note
			if k == keyL2 {
				j.p.toggleShuffle()
				on, _ := j.p.modes()
				n = shuffleNote(on)
			} else {
				j.p.nextLoop()
				_, loop := j.p.modes()
				n = loopNote(loop)
			}
			if j.view != viewTape { // the deck has lights for it
				scr.isle.tell(n)
			}
		case keyL1:
			j.turnTo(-1)
		case keyR1:
			j.turnTo(1)
		case keyB:
			if j.view == viewTape {
				j.view = j.from
			} else {
				j.view = viewAlbums
			}
			j.pos = target
		case keyA:
			if j.view == viewTape {
				j.p.toggle()
			} else if t := j.albums[j.at].tip; t != nil {
				pods.mu.Lock()
				pods.follow(show{Title: t.Title, By: t.By, Feed: t.Feed}, true)
				pods.mu.Unlock()
				pods.check()
			} else if j.view == viewAlbums {
				j.view, j.song = viewSongs, 0
				if j.shelf == shelfPods {
					j.song = upNext(songs)
				}
				if t, _, _, ok := j.p.now(); ok && t.album == j.albums[j.at] {
					j.song = max(0, indexOf(songs, t.path))
				}
			} else if len(songs) == 0 { // a show that has not answered yet
			} else if e := songs[j.song].ep; e != nil && songs[j.song].path == "" {
				pods.mu.Lock()
				pods.want(e, true)
				pods.mu.Unlock()
			} else {
				if t, _, playing, ok := j.p.now(); !ok || t.path != songs[j.song].path {
					q := j.albums[j.at].playable()
					j.p.play(q, max(0, indexOf(q, songs[j.song].path)))
				} else if !playing {
					j.p.toggle()
				}
				j.toTape()
			}
		case keyLeft, keyRight:
			by := map[int]int{keyLeft: -1, keyRight: 1}[k]
			if j.view != viewAlbums {
				j.press(by, time.Now())
			} else {
				j.at = max(0, min(len(j.albums)-1, j.at+by))
			}
		case keyUp, keyDown:
			by := map[int]int{keyUp: -1, keyDown: 1}[k]
			if j.view == viewSongs {
				j.song = max(0, min(len(songs)-1, j.song+by))
			} else {
				j.another(by)
			}
		}
	}
}

// turnTo puts on the album before or after the one that is on, round to the other end after the
// last. What was paused stays paused.
func (j *jukebox) turnTo(dir int) {
	if t, _, _, loaded := j.p.now(); loaded {
		j.at = indexAlbum(j.albums, t.album)
	}
	var songs []track
	for range j.albums {
		j.at = (j.at + dir + len(j.albums)) % len(j.albums)
		if songs = j.albums[j.at].playable(); len(songs) > 0 { // a show may have nothing here yet
			break
		}
	}
	if len(songs) == 0 {
		return
	}
	j.song = 0
	first := upNext(songs)
	if mixed, _ := j.p.modes(); mixed && j.shelf == shelfMusic {
		first = rand.Intn(len(songs))
	}
	j.p.load(songs, first, 0)
}

// toTape opens the cassette screen, if there is a song to show.
func (j *jukebox) toTape() bool {
	t, _, _, loaded := j.p.now()
	if loaded && j.view != viewTape {
		j.from = j.view
		if on := map[bool]int{true: shelfPods}[t.ep != nil]; on != j.shelf {
			j.flip(on)
			j.at, j.from = indexAlbum(j.albums, t.album), viewAlbums
			j.pos = float64(j.at)
		}
		j.view = viewTape
	}
	return loaded
}

func indexOf(ts []track, path string) int {
	for i := range ts {
		if ts[i].path == path {
			return i
		}
	}
	return -1
}
