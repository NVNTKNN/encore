package main

import (
	"embed"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/image/font/opentype"
)

// The timeline: every game by year, on a screen of its time. Blender drew the five sets (see
// eras/screens.py and eras/glass.py). In each picture red, green and blue are its own light,
// and alpha is how much shows through of what we draw behind it, as with the tape deck.

//go:embed eras/set*.png eras/fonts/*.ttf
var eraFiles embed.FS

const timelineName = "#timeline" // in placeFile, where the others are names of shelves

const (
	bw     = iota // black and white
	green1        // a green computer monitor
	colour        // a colour tube
	lcd           // an early colour LCD: 3 x 3 of our pixels make one of its dots
	flat          // a flat LCD
	eras
)

var eraEnds = [eras]int{1983, 1989, 1994, 1999, 9999} // the last year of each

func eraOf(year int) int {
	return sort.Search(eras-1, func(i int) bool { return year <= eraEnds[i] })
}

// Covers are drawn between these rows, both on a line of all patterns: 3 for the LCD, 4 for tubes.
const tvTop, tvH, tvStrip = 156, 348, 16

type tvBand [tvStrip * tvH]uint32

type look struct {
	fonts         string
	title, sub    float64
	mark          float64 // size of the years
	ink, dim, off color.RGBA
	lamp          color.RGBA // the lights on the Brick
	curve         float64    // how far the glass bulges
	middle        float64    // x of the chosen cover
	upper, warms  bool
}

func grey(v uint8) color.RGBA { return color.RGBA{v, v, v, 255} }

var looks = [eras]look{
	{"jost", 46, 27, 22, grey(240), grey(170), grey(110), color.RGBA{255, 214, 170, 255}, 0.045, 600, false, true},
	{"vt323", 62, 36, 32, grey(255), grey(165), grey(70), color.RGBA{0, 255, 60, 255}, 0.035, 600, true, true},
	{"sharetech", 44, 28, 22, grey(255), color.RGBA{190, 205, 255, 255}, color.RGBA{70, 90, 220, 255}, color.RGBA{30, 60, 255, 255}, 0.015, 600, true, false},
	{"pressstart", 8, 8, 8, color.RGBA{24, 28, 60, 255}, color.RGBA{88, 96, 140, 255}, color.RGBA{170, 178, 184, 255}, color.RGBA{150, 40, 255, 255}, 0, 618, true, false},
	{"mplus", 42, 22, 18, color.RGBA{28, 34, 44, 255}, color.RGBA{110, 120, 134, 255}, color.RGBA{110, 120, 134, 255}, color.RGBA{170, 215, 255, 255}, 0, 600, false, false},
}

// tv is one of the five screens.
type tv struct {
	look
	era   int
	zoom  int // our pixels in one of its dots
	font  *opentype.Font
	glass frame    // the set, alpha as described above
	base  []uint32 // the picture without words, in dots
	under []tvBand // what is behind the covers, in columns
	back  frame    // the finished screen without covers
	span  [H][2]int
}

var tvGlass = image.Rect(66, 46, 958, 640) // of the tubes, for the bulge

func newTV(era int) *tv {
	t := &tv{look: looks[era], era: era, zoom: 1, glass: make(frame, W*H), back: make(frame, W*H)}
	if era == lcd {
		t.zoom = 3
	}
	b, _ := eraFiles.ReadFile("eras/fonts/" + t.fonts + ".ttf")
	t.font, _ = opentype.Parse(b)
	f, _ := eraFiles.Open(fmt.Sprintf("eras/set%d.png", era+1))
	img, _ := png.Decode(f)
	pic := img.(*image.NRGBA)
	parallel(H, func(from, to int) {
		for y := from; y < to; y++ {
			t.span[y] = [2]int{W, 0}
			for x := range W {
				p := pic.Pix[y*pic.Stride+x*4:]
				t.glass[y*W+x] = uint32(p[3])<<24 | uint32(p[0])<<16 | uint32(p[1])<<8 | uint32(p[2])
				if p[3] > 0 {
					t.span[y] = [2]int{min(t.span[y][0], x), x + 1}
				}
			}
		}
	})
	w, h := t.dots()
	t.base = make([]uint32, w*h)
	parallel(h, func(from, to int) {
		for y := from; y < to; y++ {
			for x := range w {
				t.base[y*w+x] = t.backdrop(float64(x*t.zoom), float64(y*t.zoom))
			}
		}
	})
	t.under = make([]tvBand, (w+tvStrip-1)/tvStrip)
	all := t.caption(image.Rect(0, 0, w*t.zoom, h*t.zoom), nil)
	t.place(t.dyed(all))
	return t
}

// dots is the size of its picture.
func (t *tv) dots() (int, int) { return (W + t.zoom - 1) / t.zoom, H / t.zoom }

// backdrop is the picture without anything in it, before the screen changes its colours.
func (t *tv) backdrop(x, y float64) uint32 {
	mix := func(a, b color.RGBA, k float64) uint32 {
		k = max(0, min(k, 1))
		f := func(p, q uint8) int { return int(float64(p)*(1-k) + float64(q)*k) }
		return bgra(f(a.R, b.R), f(a.G, b.G), f(a.B, b.B))
	}
	switch t.era {
	case bw: // a studio
		d, e := (x-600)/420, (y-300)/300
		v := 62*math.Exp(-d*d-e*e) + 14
		if y > 430 {
			v = v*0.6 + 34*math.Exp(-d*d)*min((y-430)/40, 1)
		}
		return bgra(int(v), int(v), int(v))
	case green1:
		return bgra(3, 3, 3)
	case colour: // as a video recorder shows without a tape
		return mix(color.RGBA{34, 44, 112, 255}, color.RGBA{15, 19, 62, 255}, y/H)
	case lcd:
		return bgra(226, 232, 214)
	}
	if y > 440 {
		return mix(color.RGBA{250, 252, 254, 255}, color.RGBA{232, 237, 243, 255}, (y-440)/40)
	}
	return mix(color.RGBA{196, 214, 232, 255}, color.RGBA{250, 252, 254, 255}, (y-60)/390)
}

// ---- what each screen makes of colours ----

func curveTable(f func(v float64) float64) (t [256]int) {
	for i := range t {
		t[i] = int(max(0, min(f(float64(i)/255), 1)) * 255)
	}
	return
}

var (
	bwTone     = curveTable(func(v float64) float64 { return math.Pow(v, 1.05) })
	greenTone  = curveTable(func(v float64) float64 { return math.Pow(v, 1.25) })
	colourTone = curveTable(func(v float64) float64 { return math.Pow(v, 1.2) })
)

// dye is a colour as this screen shows it, before its glass and its lines.
func (t *tv) dye(r, g, b int) uint32 {
	cut := func(v int) int { return max(0, min(v, 255)) }
	lum := (r*77 + g*150 + b*29) >> 8
	switch t.era {
	case bw:
		v := bwTone[lum] * 130 / 100
		return bgra(cut(v*93/100), cut(v*98/100), cut(v*106/100))
	case green1:
		v := greenTone[lum]
		hot := max(0, v-140)
		return bgra(cut((v*13+hot*95)*122/10000+1), cut((v*92+hot*18)*122/10000+8), cut((v*27+hot*70)*122/10000+3))
	case colour:
		r, g, b = colourTone[r], colourTone[g], colourTone[b]
		lum = (r*77 + g*150 + b*29) >> 8
		up := func(v int) int { return cut((lum + (v-lum)*125/100) * 170 / 100) }
		return bgra(up(r), up(g), up(b))
	case lcd:
		dot := func(v int) int { return (cut(v)>>3)*255/31*90/100 + 11 }
		r, g, b = dot(r), dot(g), dot(b)
		return bgra((r*93+g*5+b*2)/100, (r*3+g*92+b*5)/100, (r*3+g*7+b*90)/100)
	}
	return bgra(r, g, b)
}

// halo spreads light over nearby dots, as thick glass does. It adds k of 256 parts.
func halo(img *image.RGBA, k int) {
	const r = 5
	const n = 2*r + 1
	w, h := img.Rect.Dx(), img.Rect.Dy()
	if w <= r || h <= r {
		return
	}
	k = k * 256 / (n * n)
	var rows [n][]int32 // the last ones, each the sums of n dots beside each other
	for i := range rows {
		rows[i] = make([]int32, w*3)
	}
	across := func(y int) []int32 {
		pix, out := img.Pix[y*img.Stride:(y*img.Stride)+w*4], rows[y%n]
		for c := range 3 {
			at := func(x int) int32 { return int32(pix[max(0, min(x, w-1))*4+c]) }
			sum := int32(0)
			for x := -r; x <= r; x++ {
				sum += at(x)
			}
			for x := range w {
				out[x*3+c] = sum
				if x >= r && x+r+1 < w {
					sum += int32(pix[(x+r+1)*4+c]) - int32(pix[(x-r)*4+c])
				} else {
					sum += at(x+r+1) - at(x-r)
				}
			}
		}
		return out
	}
	sum := make([]int32, w*3)
	add := func(row []int32, times int32) {
		for i, v := range row[:len(sum)] {
			sum[i] += v * times
		}
	}
	add(across(0), r+1)
	for y := 1; y < r; y++ {
		add(across(y), 1)
	}
	for y := range h {
		// Rows below the last one count as that one; a row is read before its light is added.
		if y+r < h {
			add(across(y+r), 1)
		} else {
			add(rows[(h-1)%n], 1)
		}
		pix := img.Pix[y*img.Stride : y*img.Stride+w*4]
		for x := range w {
			p, q := pix[x*4:x*4+3:x*4+3], sum[x*3:x*3+3:x*3+3]
			p[0] = uint8(min(255, int(p[0])+int(q[0])*k>>16))
			p[1] = uint8(min(255, int(p[1])+int(q[1])*k>>16))
			p[2] = uint8(min(255, int(p[2])+int(q[2])*k>>16))
		}
		if y >= r {
			add(rows[(y-r)%n], -1)
		} else {
			add(rows[0], -1)
		}
	}
}

// develop makes a photo of a cover for this screen.
func (t *tv) develop(g game) *photo {
	const side = 300
	img := coverPicture(g, side/t.zoom, side/t.zoom)
	drawn := img != nil
	if !drawn { // no art: a card with the title on it
		img = image.NewRGBA(image.Rect(0, 0, 220/t.zoom, side/t.zoom))
		block(img, img.Rect, color.RGBA{92, 100, 136, 255})
		f, line := faceOf(t.font, max(8, t.sub*0.9)), 30/t.zoom
		if t.zoom == 3 {
			line = 12
		}
		y := 2 * line
		for _, l := range wrap(f, g.title, img.Rect.Dx()-24/t.zoom) {
			text(img, f, white, 12/t.zoom, y, l)
			y += line
		}
	}
	w, h := img.Rect.Dx(), img.Rect.Dy()
	ph := &photo{w: w, h: h, pix: make([]uint32, w*h)}
	column := func(img *image.RGBA) (out []uint32) {
		out = make([]uint32, w*h)
		for x := range w {
			for y := range h {
				p := img.Pix[y*img.Stride+x*4:]
				out[x*h+y] = bgra(int(p[0]), int(p[1]), int(p[2]))
			}
		}
		return
	}
	if t.warms { // in colour too, for when it has been chosen for a while
		full := image.NewRGBA(img.Rect)
		for i, v := range img.Pix {
			full.Pix[i] = vivid[v]
		}
		ph.full = column(full)
		if drawn {
			t.stretch(img)
		}
	}
	for i := 0; i < len(img.Pix); i += 4 {
		p := img.Pix[i : i+4 : i+4]
		c := t.dye(int(p[0]), int(p[1]), int(p[2]))
		p[0], p[1], p[2] = uint8(c>>16), uint8(c>>8), uint8(c)
	}
	if t.era <= colour {
		halo(img, 40)
	}
	ph.pix = column(img)
	return ph
}

// stretch uses all shades from black to white, so that covers stay easy to tell apart without colour.
func (t *tv) stretch(img *image.RGBA) {
	var count [256]int
	n := len(img.Pix) / 4
	lum := func(p []uint8) int { return (int(p[0])*77 + int(p[1])*150 + int(p[2])*29) >> 8 }
	for i := range n {
		count[lum(img.Pix[i*4:])]++
	}
	lo, hi, seen := 0, 255, 0
	for v, c := range count {
		if seen < n*2/100 {
			lo = v
		}
		if seen < n*97/100 {
			hi = v
		}
		seen += c
	}
	w, h := img.Rect.Dx(), img.Rect.Dy()
	for i := range n {
		l := lum(img.Pix[i*4:])
		v := 26 + (max(0, min((l-lo)*255/max(hi-lo, 1), 255))*3+l)/4*230/256
		if x, y := i%w, i/w; x < 2 || y < 2 || x >= w-2 || y >= h-2 {
			v = 120 // an edge, also for dark covers
		}
		img.Pix[i*4], img.Pix[i*4+1], img.Pix[i*4+2] = uint8(v), uint8(v), uint8(v)
	}
}

// ---- the words and the line of years ----

type saying struct { // what they say
	era         int
	year        int
	sure        bool
	title, made string
	first, last int // the years that the line covers
}

const railTop, railBottom = 118, 448

func (c saying) at(year int) int {
	return railTop + (year-c.first)*(railBottom-railTop)/max(c.last-c.first, 1)
}

var (
	railRect = image.Rect(108, 96, 264, 471) // the years
	footRect = image.Rect(96, 471, 936, 612) // the words
)

func block(img *image.RGBA, r image.Rectangle, c color.Color) {
	draw.Draw(img, r, image.NewUniform(c), image.Point{}, draw.Src)
}

func (t *tv) fill(img *image.RGBA) { // with the backdrop
	w, h := t.dots()
	for y := img.Rect.Min.Y; y < img.Rect.Max.Y; y++ {
		for x := img.Rect.Min.X; x < img.Rect.Max.X; x++ {
			c := t.base[max(0, min(y, h-1))*w+max(0, min(x, w-1))]
			p := img.Pix[img.PixOffset(x, y):]
			p[0], p[1], p[2], p[3] = uint8(c>>16), uint8(c>>8), uint8(c), 255
		}
	}
}

// write draws the words and the years, as much of them as img covers. Places are in our pixels.
func (t *tv) write(img *image.RGBA, c *saying) {
	if c == nil {
		return
	}
	z := t.zoom
	bar := func(x0, y0, x1, y1 int, col color.Color) { block(img, image.Rect(x0/z, y0/z, x1/z, y1/z), col) }
	say := func(size float64, col color.Color, x, y int, s string) {
		text(img, faceOf(t.font, size), col, x/z, y/z, s)
	}
	wide := func(size float64, s string) int { return width(faceOf(t.font, size), s) * z }
	const x0, x1 = 132, 894
	if img.Rect.Max.Y*z > footRect.Min.Y {
		title, made, year := c.title, c.made, fmt.Sprint(c.year)
		if !c.sure {
			year = "~" + year
		}
		if t.upper {
			title, made = strings.ToUpper(title), strings.ToUpper(made)
		}
		size, tail := t.title, 0
		if t.era == green1 {
			tail = wide(size, "_")
		}
		if t.era != lcd && wide(size, title)+tail > x1-x0 {
			size = math.Round(size * 0.78)
		}
		for r := []rune(title); wide(size, title)+tail > x1-x0; {
			r = r[:len(r)-1]
			title = strings.TrimRight(string(r), " :-") + "..."
		}
		if t.era == green1 {
			title += "_"
		}
		ty, sy, ys := 534, 578, t.title
		if t.era == lcd {
			ty, sy = 516, 558
		}
		for r := []rune(made); wide(t.sub, made) > x1-x0-30-wide(ys, year) && len(r) > 1; {
			r = r[:len(r)-1]
			made = strings.TrimRight(string(r), " ") + "."
		}
		say(size, t.ink, x0, ty, title)
		say(t.sub, t.dim, x0, sy, made)
		say(ys, t.ink, x1-wide(ys, year), sy, year)
	}
	if img.Rect.Min.Y*z >= footRect.Min.Y {
		return
	}
	now := c.at(c.year)
	f := faceOf(t.font, t.mark)
	if t.era == flat {
		bar(x0, c.at(c.first), x0+2, c.at(c.last)+2, t.dim)
	}
	for v := c.first; v <= c.last; v++ {
		y, w, on := c.at(v), 14, v <= c.year
		if v%10 == 0 {
			w = 24
		}
		lit := t.off
		if on {
			lit = t.ink
		}
		switch t.era {
		case green1, colour:
			bar(x0, y-3, x0+w, y+3, lit)
		case lcd:
			if v%2 == 0 {
				bar(x0, y, x0+w/3*3+3, y+3, lit)
			}
		default:
			bar(x0, y, x0+w, y+2, t.dim)
		}
		if v%10 == 0 && max(y-now, now-y) > 18 {
			if t.era == lcd {
				text(img, f, t.dim, (x0+30)/3, (y+12)/3, fmt.Sprintf("%02d", v%100))
			} else {
				text(img, f, t.dim, x0+33, y+int(t.mark*0.36), fmt.Sprint(v))
			}
		}
	}
	arrow := func(col color.RGBA, x, size int) {
		for i := range size * 2 {
			bar(x+i, now-i*6/10, x+i+1, now+i*6/10+1, col)
		}
	}
	switch t.era {
	case bw:
		arrow(t.ink, x0+30, 8)
	case green1:
		bar(x0-4, now-9, x0+34, now+9, t.ink)
	case colour:
		arrow(color.RGBA{255, 232, 60, 255}, x0+22, 9)
	case lcd:
		bar(x0-6, now/3*3-6, x0+30, now/3*3+9, color.RGBA{216, 48, 72, 255})
	default:
		rounded(img, image.Rect(x0-8, now-8, x0+10, now+10), 9, color.RGBA{0, 122, 255, 255}, color.RGBA{0, 122, 255, 255})
	}
}

// caption is a part of the finished picture, in dots, without words if c is nil. It takes many frames' worth of time.
func (t *tv) caption(part image.Rectangle, c *saying) *image.RGBA {
	part = image.Rect(part.Min.X/t.zoom, part.Min.Y/t.zoom, part.Max.X/t.zoom, part.Max.Y/t.zoom)
	if t.era > colour {
		img := image.NewRGBA(part)
		t.fill(img)
		t.write(img, c)
		return img
	}
	const glow = 70
	if c == nil { // light spreads evenly over it, and the bulge does not show
		img := image.NewRGBA(part)
		t.fill(img)
		for i, v := range img.Pix {
			if i%4 < 3 {
				img.Pix[i] = uint8(min(255, int(v)+int(v)*glow>>8))
			}
		}
		return img
	}
	plain := image.NewRGBA(part.Inset(-30))
	t.fill(plain)
	t.write(plain, c)
	halo(plain, glow)
	// The glass bulges: a dot comes from a little further out.
	img := image.NewRGBA(part)
	mid, a, b := middleOf(tvGlass), float64(tvGlass.Dx())/2, float64(tvGlass.Dy())/2
	for y := part.Min.Y; y < part.Max.Y; y++ {
		v := (float64(y) - mid[1]) / b
		wide := 1 + t.curve*v*v
		sx, step := int((mid[0]+(float64(part.Min.X)-mid[0])*wide)*65536), int(wide*65536)
		for x := part.Min.X; x < part.Max.X; x++ {
			u := (float64(x) - mid[0]) / a
			sy := int((mid[1] + v*(1+t.curve*u*u)*b) * 65536)
			fx, fy := sx>>8&255, sy>>8&255
			p := plain.Pix[plain.PixOffset(sx>>16, sy>>16):]
			q := p[plain.Stride : plain.Stride+8 : plain.Stride+8]
			p = p[:8:8]
			o := img.Pix[img.PixOffset(x, y):]
			for c := range 3 {
				o[c] = uint8(((int(p[c])*(256-fx)+int(p[4+c])*fx)*(256-fy) + (int(q[c])*(256-fx)+int(q[4+c])*fx)*fy) >> 16)
			}
			sx += step
		}
	}
	return img
}

func middleOf(r image.Rectangle) [2]float64 {
	return [2]float64{float64(r.Min.X+r.Max.X) / 2, float64(r.Min.Y+r.Max.Y) / 2}
}

func (t *tv) dyed(img *image.RGBA) ready {
	r := ready{img.Rect, make([]uint32, img.Rect.Dx()*img.Rect.Dy())}
	for i := range r.pix {
		p := img.Pix[i*4 : i*4+3 : i*4+3]
		r.pix[i] = t.dye(int(p[0]), int(p[1]), int(p[2]))
	}
	return r
}

// place puts such a part behind the glass.
func (t *tv) place(r ready) {
	z, wide := t.zoom, r.at.Dx()
	parallel(r.at.Dy(), func(from, to int) {
		for y := r.at.Min.Y + from; y < r.at.Min.Y+to; y++ {
			row, under := r.pix[(y-r.at.Min.Y)*wide:], y-tvTop/z
			for x := r.at.Min.X; x < r.at.Max.X; x++ {
				c := row[x-r.at.Min.X]
				if under >= 0 && under < tvH/z {
					t.under[x/tvStrip][x%tvStrip*tvH+under] = c
				}
				for yy := y * z; yy < y*z+z; yy++ {
					for xx := x * z; xx < min(x*z+z, W); xx++ {
						t.back[yy*W+xx] = behind(t.grille(c, xx), t.glass[yy*W+xx])
					}
				}
			}
		}
	})
}

// grille leaves one of the three colours at full strength in each column of a colour tube.
func (t *tv) grille(c uint32, x int) uint32 {
	if t.era == colour {
		return c - c&spotDim[x%3]>>2&0x3f3f3f
	}
	return c
}

// behind is a point of the picture as seen through the glass.
func behind(c, glass uint32) uint32 {
	m := glass >> 24
	m += m >> 7
	return 0xff000000 | (c&0xff00ff*m>>8&0xff00ff | c&0xff00*m>>8&0xff00) + glass&0xffffff
}

// ---- the covers ----

const (
	tvEye   = 300.0 // eye level
	tvFloor = 462.0
	tvDepth = 1000.0
)

// drawCover draws the part of a cover p places from the middle that is in the strip from this
// dot on. warm of 256 parts are in full colour.
func (t *tv) drawCover(f *tvBand, ph *photo, p float64, from int, warm uint32) {
	z := float64(t.zoom)
	a := math.Max(-1, math.Min(1, p))
	far, cx := tvDepth/z, t.middle/z
	xo := (a*246 + (p-a)*92) / z
	z0 := (tvDepth + math.Abs(a)*230) / z
	sin, cos := math.Sincos(a * 58 * math.Pi / 180)
	light := uint32(256 * math.Max(0, 1-0.20*math.Abs(a)-math.Max(0, math.Abs(p)-1)*0.07))
	shown := uint32(256 * math.Max(0, math.Min(1, 3+p))) // gone before it reaches the years
	if shown == 0 {
		return
	}
	half := float64(ph.w) / 2
	edge := func(u float64) float64 { return cx + far*(xo+u*cos)/(z0-u*sin) }
	x0, x1 := edge(-half), edge(half)
	eye, floor := (tvEye-tvTop)/z, (tvFloor-tvEye)/z
	mid := middleOf(tvGlass)
	rows := tvH / t.zoom
	for x := max(from, int(math.Ceil(x0))); x < min(from+tvStrip, int(math.Ceil(x1))); x++ {
		s := (float64(x) - cx) / far
		u := (s*z0 - xo) / (cos + s*sin)
		col := int(u + half)
		if col < 0 || col >= ph.w {
			continue
		}
		scale := far / (z0 - u*sin)
		bottom := eye + floor*scale
		if t.curve > 0 { // the bulge of the glass
			e := (float64(x) - mid[0]) / (float64(tvGlass.Dx()) / 2)
			k := 1 / (1 + t.curve*e*e)
			bottom = mid[1] - tvTop + (bottom-mid[1]+tvTop)*k
			scale *= k
		}
		src := ph.pix[col*ph.h : (col+1)*ph.h]
		top := bottom - float64(ph.h)*scale
		dv := int(65536 / scale)
		y := max(0, int(math.Ceil(top)))
		v := int((float64(y) - top) * 65536 / scale)
		dst := f[(x-from)*tvH+y : (x-from)*tvH+rows]
		n := min(len(dst), (ph.h<<16-v+dv-1)/dv)
		switch {
		case warm > 0:
			full := ph.full[col*ph.h : (col+1)*ph.h]
			for i := range dst[:n] {
				dst[i] = melt(dst[i], dimmed(melt(src[v>>16], full[v>>16], warm), light), shown)
				v += dv
			}
		case shown < 256:
			for i := range dst[:n] {
				dst[i] = melt(dst[i], dimmed(src[v>>16], light), shown)
				v += dv
			}
		default:
			for i := range dst[:n] {
				dst[i] = dimmed(src[v>>16], light)
				v += dv
			}
		}
		if t.era == flat { // it stands on something that shines
			dst = dst[n:]
			v = (ph.h - 1) << 16
			for i := range dst[:min(40, len(dst), v/dv)] {
				dst[i] = melt(dst[i], dimmed(src[v>>16], light), shown*uint32(40-i)/128)
				v -= dv
			}
		}
	}
}

// paint puts the strip on the page, behind the glass.
func (t *tv) paint(page []uint32, f *tvBand, from int) {
	if t.zoom == 3 {
		for y := range tvH / 3 {
			var row [tvStrip * 3]uint32
			for i := range tvStrip {
				c := f[i*tvH+y]
				row[i*3], row[i*3+1], row[i*3+2] = c, c, c
			}
			n := min(len(row), W-from*3)
			for yy := tvTop + y*3; yy < tvTop+y*3+3; yy++ {
				at := yy*W + from*3
				glass, out := t.glass[at:at+n], page[at:at+n]
				for i := range out {
					out[i] = behind(row[i], glass[i])
				}
			}
		}
		return
	}
	var less [tvStrip]uint32
	for i := range less {
		if t.era == colour {
			less[i] = spotDim[(from+i)%3]
		}
	}
	for y := range tvH {
		at := (tvTop+y)*W + from
		glass, out := (*[tvStrip]uint32)(t.glass[at:]), (*[tvStrip]uint32)(page[at:])
		for i := range tvStrip {
			c := f[i*tvH+y]
			out[i] = behind(c-c&less[i]>>2&0x3f3f3f, glass[i])
		}
	}
}

// ---- going through the years ----

type timeline struct {
	games   [eras][]game
	when    [eras][]int
	sure    [eras][]bool
	first   int
	last    int
	era     int
	sel     [eras]int
	pos     float64
	warm    float64 // 0 to 1: the colour of the game that was chosen for a while,
	warmOf  int     // which is this one
	rested  time.Time
	sets    [eras]func() *tv
	art     [eras]*covers
	version int
	want    saying // what the words should say,
	have    saying // and what they say
	asked   saying
	ready   chan written
	buf     [4]tvBand
	fetched [eras]bool
}

type written struct {
	c     saying
	parts []ready
}

type ready struct { // part of the picture, in the colours of the screen
	at  image.Rectangle
	pix []uint32
}

// newTimeline takes the games from the shelves.
func newTimeline(shelves []shelf) *timeline {
	l := &timeline{first: 1980, last: 2005, version: 1 << 20, ready: make(chan written, 1), warmOf: -1}
	type dated struct {
		game
		year int
		sure bool
	}
	var all []dated
	seen := map[string]bool{}
	for _, s := range shelves {
		for _, g := range s.games {
			same := tag(g.folder()) + "|" + strings.ToLower(g.title)
			if seen[g.path] || seen[same] || notGames[tag(g.folder())] {
				continue
			}
			seen[g.path], seen[same] = true, true
			y, sure := g.year()
			all = append(all, dated{g, y, sure})
			l.first, l.last = min(l.first, y), max(l.last, y)
		}
	}
	sort.SliceStable(all, func(a, b int) bool {
		if all[a].year != all[b].year {
			return all[a].year < all[b].year
		}
		return strings.ToLower(all[a].title) < strings.ToLower(all[b].title)
	})
	for _, g := range all {
		e := eraOf(g.year)
		l.games[e], l.when[e], l.sure[e] = append(l.games[e], g.game), append(l.when[e], g.year), append(l.sure[e], g.sure)
	}
	for e := range l.sets {
		l.sets[e] = sync.OnceValue(func() *tv { return newTV(e) })
		l.art[e] = newCovers(func(g game) *photo { return l.sets[e]().develop(g) })
		l.art[e].most = 40
	}
	for l.era < eras-1 && len(l.games[l.era]) == 0 {
		l.era++
	}
	return l
}

func (l *timeline) empty() bool { return len(l.games[l.era]) == 0 }
func (l *timeline) cur() game   { return l.games[l.era][l.sel[l.era]] }

func (l *timeline) askForCovers() {
	gs, s := l.games[l.era], l.sel[l.era]
	var want []game
	for d := 0; d <= 12; d++ {
		if s+d < len(gs) {
			want = append(want, gs[s+d])
		}
		if d > 0 && s-d >= 0 {
			want = append(want, gs[s-d])
		}
	}
	l.art[l.era].need(want)
}

// goTo chooses a game. It reports whether it is here.
func (l *timeline) goTo(g game) bool {
	for e := range l.games {
		if i := whereIs(l.games[e], g); i >= 0 {
			l.era, l.sel[e], l.pos = e, i, float64(i)
			return true
		}
	}
	return false
}

// move goes along the covers, and at the end of a screen on to the next. It reports whether the
// screen is another one now.
func (l *timeline) move(by int) bool {
	n := len(l.games[l.era])
	to := l.sel[l.era] + by
	if to >= 0 && to < n || by*by > 1 && l.sel[l.era] != 0 && l.sel[l.era] != n-1 {
		l.sel[l.era] = max(0, min(to, n-1))
		return false
	}
	return l.turn(by, by < 0)
}

// turn goes to the next screen that has games, to its first game or its last.
func (l *timeline) turn(by int, end bool) bool {
	step := 1
	if by < 0 {
		step = -1
	}
	for e := l.era + step; e >= 0 && e < eras; e += step {
		if n := len(l.games[e]); n > 0 {
			l.era, l.sel[e] = e, 0
			if end {
				l.sel[e] = n - 1
			}
			l.pos = float64(l.sel[e])
			return true
		}
	}
	return false
}

// travel goes to the first game of the next year that has any.
func (l *timeline) travel(by int) bool {
	when, s := l.when[l.era], l.sel[l.era]
	year := when[s]
	if by > 0 {
		for i := s; i < len(when); i++ {
			if when[i] != year {
				l.sel[l.era] = i
				return false
			}
		}
		return l.turn(1, false)
	}
	i := sort.SearchInts(when, year)
	if i == 0 {
		if !l.turn(-1, true) {
			l.sel[l.era] = 0
			return false
		}
		when, i = l.when[l.era], len(l.when[l.era])
		l.sel[l.era] = sort.SearchInts(when, when[i-1])
		l.pos = float64(l.sel[l.era])
		return true
	}
	l.sel[l.era] = sort.SearchInts(when, when[i-1])
	return false
}

// words has them drawn beside the animation, one at a time: whoever flips fast skips some.
func (l *timeline) words(st status) {
	e, s := l.era, l.sel[l.era]
	made := l.cur().system()
	if st.low() {
		made = "Battery low"
	}
	l.want = saying{e, l.when[e][s], l.sure[e][s], l.cur().title, made, l.first, l.last}
	select {
	case d := <-l.ready:
		l.asked = saying{}
		l.put(d)
	default:
	}
	if l.want == l.have || l.asked != (saying{}) {
		return
	}
	l.asked = l.want
	c, have := l.want, l.have
	go func() { l.ready <- l.drawn(c, have) }()
}

func (l *timeline) drawn(c, have saying) written {
	t, d := l.sets[c.era](), written{c: c}
	d.parts = append(d.parts, t.dyed(t.caption(footRect, &c)))
	if c.year != have.year || c.era != have.era {
		d.parts = append(d.parts, t.dyed(t.caption(railRect, &c)))
	}
	return d
}

func (l *timeline) put(d written) {
	if d.c.era != l.era {
		return
	}
	t := l.sets[l.era]()
	for _, p := range d.parts {
		t.place(p)
	}
	l.have = d.c
	l.version++
}

// settle finishes the words at once, before a screen is switched on.
func (l *timeline) settle(st status) {
	if l.asked != (saying{}) {
		<-l.ready
		l.asked = saying{}
	}
	l.have = saying{}
	l.words(st)
	l.put(<-l.ready)
	l.asked = saying{}
}

func (l *timeline) waiting() bool { return l.want != l.have }

// draw puts the current view on a page. have is the version already on that page.
func (l *timeline) draw(page []uint32, have int) int {
	t, gs, art := l.sets[l.era](), l.games[l.era], l.art[l.era]
	if have != l.version {
		copy(page, t.back)
	}
	mid := int(math.Round(l.pos))
	type placed struct {
		t    *photo
		p    float64
		warm uint32
	}
	var row []placed // far ones first, so near ones cover them
	for d := 5; d >= 0; d-- {
		for _, i := range []int{mid - d, mid + d} {
			if i < 0 || i >= len(gs) || (d == 0 && len(row) > 0 && row[len(row)-1].p == float64(i)-l.pos) {
				continue
			}
			if ph := art.get(gs[i]); ph != nil {
				c := placed{t: ph, p: float64(i) - l.pos}
				if i == l.warmOf && ph.full != nil {
					c.warm = uint32(l.warm * l.warm * (3 - 2*l.warm) * 256)
				}
				row = append(row, c)
			}
		}
	}
	const left, right = 48, 976 // the glass is between these
	var next atomic.Int32
	wide := tvStrip * t.zoom
	next.Store(int32(left / wide))
	parallel(len(l.buf), func(core, _ int) {
		f := &l.buf[core]
		for {
			i := int(next.Add(1)) - 1
			if i*wide >= right {
				return
			}
			*f = t.under[i]
			for _, c := range row {
				t.drawCover(f, c.t, c.p, i*tvStrip, c.warm)
			}
			t.paint(page, f, i*tvStrip)
		}
	})
	return l.version
}

// ---- changing the channel ----

// dark is the set switched off.
func (t *tv) dark(page []uint32) {
	for i, g := range t.glass {
		page[i] = 0xff000000 | g
	}
}

// squeeze draws a tube k of the way to off: the picture falls to a line, and the line to a dot.
func (t *tv) squeeze(page, on, off []uint32, k float64) {
	mid := middleOf(tvGlass)
	tall, wide := 1.0, 1.0
	if k < 0.65 {
		tall = math.Max(0.006, math.Pow(1-k/0.65, 2))
	} else {
		tall, wide = 0.006, math.Max(0.006, math.Pow(1-(k-0.65)/0.35, 2))
	}
	hot := 256 + int(1500*k)
	parallel(H, func(from, to int) {
		for y := from; y < to; y++ {
			copy(page[y*W:(y+1)*W], off[y*W:])
			s := int(math.Round(mid[1] + (float64(y)-mid[1])/tall))
			if s < tvGlass.Min.Y || s >= tvGlass.Max.Y || t.span[y][1] == 0 {
				continue
			}
			x0 := max(t.span[y][0], int(mid[0]-float64(tvGlass.Dx())/2*wide))
			x1 := min(t.span[y][1], int(mid[0]+float64(tvGlass.Dx())/2*wide))
			for x := x0; x < x1; x++ {
				page[y*W+x] = glare(off[y*W+x], on[s*W+x], off[s*W+x], hot)
			}
		}
	})
}

// glare is c with the light on it that lit has more than unlit, hot of 256 times as strong.
func glare(c, lit, unlit uint32, hot int) uint32 {
	add := func(shift int) int {
		more := max(0, int(lit>>shift&255)-int(unlit>>shift&255))
		return min(255, int(c>>shift&255)+more*hot>>8)
	}
	return bgra(add(16), add(8), add(0))
}

// power draws a set k of the way to off, each in its own way.
func (t *tv) power(page, on, off []uint32, k float64) {
	if t.era <= colour {
		t.squeeze(page, on, off, k)
		return
	}
	blendPages(page, on, off, uint32(256*k))
}

func blendPages(page, a, b []uint32, k uint32) {
	parallel(H, func(from, to int) {
		for y := from; y < to; y++ {
			p, q, o := a[y*W:(y+1)*W], b[y*W:(y+1)*W], page[y*W:(y+1)*W]
			for i := range o {
				o[i] = melt(p[i], q[i], k)
			}
		}
	})
}

const (
	powerOff = 260 * time.Millisecond
	swapSet  = 260 * time.Millisecond
	powerOn  = 300 * time.Millisecond
)

// channel goes from what is on the screen, drawn by was, to the current set. was is nil when
// there was none.
func (l *timeline) channel(scr *screen, was *tv, on []uint32) {
	t := l.sets[l.era]()
	off, next, dark := make([]uint32, W*H), make([]uint32, W*H), make([]uint32, W*H)
	play := func(d time.Duration, frame func(page []uint32, k float64)) {
		start := time.Now()
		for k := 0.0; k < 1; {
			k = min(1, float64(time.Since(start))/float64(d))
			page := scr.hidden()
			frame(scr.pages[page], k)
			scr.version[page] = 0
			scr.reveal(page)
		}
	}
	t.dark(dark)
	if was != nil {
		was.dark(off)
		play(powerOff, func(page []uint32, k float64) { was.power(page, on, off, k) })
	}
	l.askForCovers()
	l.settle(statusNow())
	play(swapSet, func(page []uint32, k float64) { blendPages(page, off, dark, uint32(256*k)) })
	for range 40 { // the first covers, but do not wait for long
		if l.art[l.era].count() >= min(3, len(l.games[l.era])) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	l.draw(next, 0)
	play(powerOn, func(page []uint32, k float64) { t.power(page, next, dark, 1-k) })
}

// fetch gets the sets on both sides ready, so that changing to them is quick.
func (l *timeline) fetch() {
	for _, e := range []int{l.era + 1, l.era - 1} {
		if e >= 0 && e < eras && !l.fetched[e] && len(l.games[e]) > 0 {
			l.fetched[e] = true
			go l.sets[e]()
			return
		}
	}
}

const warmAfter, warmFor, coolFor = 500 * time.Millisecond, 900 * time.Millisecond, 160 * time.Millisecond

// heat lets the chosen cover get its colour. It says when to look again; 0 is never.
func (l *timeline) heat(now time.Time, dt time.Duration, still bool) time.Duration {
	if !looks[l.era].warms {
		l.warm = 0
		return 0
	}
	sel := l.sel[l.era]
	if !still || l.warm > 0 && l.warmOf != sel {
		l.rested = now
		if l.warm = max(0, l.warm-float64(dt)/float64(coolFor)); l.warm > 0 {
			return time.Millisecond
		}
		return warmAfter
	}
	if wait := l.rested.Add(warmAfter).Sub(now); wait > 0 {
		return wait
	}
	l.warmOf = sel
	if l.warm == 1 {
		return 0
	}
	l.warm = min(1, l.warm+float64(dt)/float64(warmFor))
	return time.Millisecond
}

// run shows the timeline until a game is chosen or the user leaves.
func (l *timeline) run(in *input, scr *screen) (g game, key int) {
	in.repeat = true
	defer func() { in.repeat = false }()
	l.warm, l.pos, l.rested = 0, float64(l.sel[l.era]), time.Now()
	l.channel(scr, nil, nil)
	last, loaded, redraw := time.Now(), -1, true
	lowWas := statusNow().low()
	var frames int
	var busy time.Duration
	for {
		target := float64(l.sel[l.era])
		moving := l.pos != target
		now := time.Now()
		dt := min(now.Sub(last), 50*time.Millisecond)
		last = now
		if n := l.art[l.era].count(); n != loaded {
			loaded, redraw = n, true
		}
		wasWarm := l.warm
		again := l.heat(now, dt, !moving)
		v := l.version
		l.words(statusNow())
		if moving || redraw || l.warm != wasWarm || l.version != v {
			l.pos += (target - l.pos) * (1 - math.Exp(-dt.Seconds()*11))
			if math.Abs(target-l.pos) < 0.004 {
				l.pos = target
			}
			page := scr.hidden()
			scr.version[page] = l.draw(scr.pages[page], scr.version[page])
			scr.reveal(page)
			frames, busy = frames+1, busy+time.Since(now)
			redraw = false
		}
		wait := 5 * time.Second
		if again > 0 {
			wait = again
		}
		if l.waiting() || l.art[l.era].loading() {
			wait = min(wait, 30*time.Millisecond)
		}
		if moving {
			wait = time.Millisecond
		}
		if !moving && !l.art[l.era].loading() && now.Sub(l.rested) > warmAfter {
			l.fetch()
		}
		k := in.next(wait)
		was, turned := l.era, false
		switch k {
		case 0:
			if low := statusNow().low(); low != lowWas {
				lowWas, redraw = low, true
			}
		case keyLeft:
			turned = l.move(-1)
		case keyRight:
			turned = l.move(1)
		case keyL1:
			turned = l.move(-8)
		case keyR1:
			turned = l.move(8)
		case keyUp:
			turned = l.travel(-1)
		case keyDown:
			turned = l.travel(1)
		case keyL2:
			turned = l.turn(-1, false)
		case keyR2:
			turned = l.turn(1, false)
		case keyRedraw:
			scr.version = [2]int{}
			redraw = true
		case keyA, keyB, keyY, keySelect, keyStart, keyMenu, keyMode, keyPowerOff:
			if frames > 0 {
				fmt.Fprintf(os.Stderr, "timeline: %d frames, %v each\n", frames, busy/time.Duration(frames))
			}
			return l.cur(), k
		}
		if k != 0 && k != keyRedraw {
			l.askForCovers()
		}
		if turned {
			now := l.era
			on := make([]uint32, W*H)
			copy(on, l.shot(was))
			l.era = now
			l.channel(scr, l.sets[was](), on)
			loaded, redraw, last, l.rested, l.warm = -1, true, time.Now(), time.Now(), 0
		} else if k != 0 && !moving {
			last = time.Now()
		}
	}
}

// shot is the screen of another era as it was last seen.
func (l *timeline) shot(era int) []uint32 {
	now, pos := l.era, l.pos
	l.era, l.pos = era, float64(l.sel[era])
	page := make([]uint32, W*H)
	l.draw(page, 0)
	l.era, l.pos = now, pos
	return page
}

func (l *timeline) lamp() color.RGBA { return looks[l.era].lamp }

// On a tube every spot shines most in one of the three colours: this is what shines less there.
var spotDim = [3]uint32{0x00ffff, 0xff00ff, 0xffff00}

// vivid adds the light first that this takes away, once, when a picture is loaded.
var vivid = func() (t [256]uint8) {
	for l := range t {
		t[l] = uint8(min(255, 1.2*255*math.Pow(float64(l)/255, 0.85)))
	}
	return
}()
