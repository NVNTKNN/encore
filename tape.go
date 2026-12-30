package main

import (
	"image"
	"image/color"
	"math"

	"golang.org/x/image/draw"
	"golang.org/x/image/vector"
)

// The now-playing screen: a clear plastic cassette whose reels turn.

var (
	shell  = image.Rect(207, 40, 817, 428)
	label  = image.Rect(233, 66, 791, 336) // 26 in from the shell on three sides
	window = image.Rect(342, 178, 682, 282)
)

// Each corner is the one around it less the gap between them. They are plain quarter circles,
// as on a real cassette, not the superellipses of the rest.
const (
	shellRad = 36
	labelRad = shellRad - 26
	photoRad = labelRad - 8
	glassRad = 16
)

const (
	hubR   = 34
	hubGap = 108 // each hub from the middle of the window
	turns  = 20  // pictures for a sixth of a turn; six teeth make the rest the same
)

type tape struct {
	hubs [turns]*image.RGBA // see-through around the hub
	wind *image.RGBA        // the window without hubs
	left float64            // size of the left reel in wind
	bare *image.RGBA        // the window without any tape
	full *image.RGBA        // and with tape all over its left half, as if the reel had no end
	far  []float32          // how far each point of the left half is from the hub
	mask *image.Alpha       // the window, corners cut
	veil *image.NRGBA       // the closed door in front, if there is one
}

func molded(img *image.RGBA, r image.Rectangle, rad float32, from, to color.RGBA) {
	shape(img, r, from, to, cornersOf(r.Dx(), r.Dy(), rad, rad, circle))
}

// plastic is the colour of a cassette, taken from the cover of its album.
type plastic struct{ hue, sat, light float64 }

func plasticOf(cover *image.RGBA) plastic {
	const bins = 36
	var weight, xs, ys, sats, points [bins]float64
	n, light := 0.0, 0.0
	for y := cover.Rect.Min.Y; y < cover.Rect.Max.Y; y += 3 {
		for x := cover.Rect.Min.X; x < cover.Rect.Max.X; x += 3 {
			c := cover.RGBAAt(x, y)
			r, g, b := float64(c.R)/255, float64(c.G)/255, float64(c.B)/255
			hi, lo := max(r, g, b), min(r, g, b)
			n++
			light += 0.3*r + 0.59*g + 0.11*b
			if hi < 0.15 || hi-lo < 0.07*hi {
				continue // black, white or grey
			}
			d := hi - lo
			h := 0.0
			switch hi {
			case r:
				h = math.Mod((g-b)/d+6, 6)
			case g:
				h = (b-r)/d + 2
			default:
				h = (r-g)/d + 4
			}
			w := d * d / hi // strong and bright colours count for more
			i := int(h/6*bins) % bins
			sin, cos := math.Sincos(h / 6 * 2 * math.Pi)
			weight[i], xs[i], ys[i], sats[i] = weight[i]+w, xs[i]+w*cos, ys[i]+w*sin, sats[i]+w*d/hi
			points[i]++
		}
	}
	p := plastic{hue: 210, sat: 0.07, light: light / n}
	best, sum := 0, 0.0
	for i := range bins {
		if s := weight[(i+bins-1)%bins] + weight[i] + weight[(i+1)%bins]; s > sum {
			best, sum = i, s
		}
	}
	x, y, s, share := 0.0, 0.0, 0.0, 0.0
	for _, i := range []int{(best + bins - 1) % bins, best, (best + 1) % bins} {
		x, y, s, share = x+xs[i], y+ys[i], s+sats[i], share+points[i]/n
	}
	if share < 0.1 { // a cover without much colour gets a smoky grey cassette
		return p
	}
	p.hue = math.Mod(math.Atan2(y, x)*180/math.Pi+360, 360)
	p.sat = max(0.2, min(1.1*s/sum, 0.72)) // a pale tint stays pale
	return p
}

// shade is this plastic at a lightness from 0 to 1.
func (p plastic) shade(l float64) color.RGBA {
	a := p.sat * min(l, 1-l)
	f := func(n float64) uint8 {
		k := math.Mod(n+p.hue/30, 12)
		return uint8(255 * (l - a*max(-1, min(k-3, 9-k, 1))))
	}
	return color.RGBA{f(0), f(8), f(4), 255}
}

func edge(d float64) float64 { return max(0, min(1, d+0.5)) } // soft edge, d pixels inside

func newTape() *tape {
	t := &tape{wind: image.NewRGBA(image.Rect(0, 0, window.Dx(), window.Dy()))}
	t.plan()
	t.mask = cut(window.Dx(), window.Dy(), cornersOf(window.Dx(), window.Dy(), glassRad, glassRad, circle))
	parallel(turns, func(from, to int) {
		for n := from; n < to; n++ {
			img := image.NewRGBA(image.Rect(-hubR-1, -hubR-1, hubR+1, hubR+1))
			turn := -float64(n) / turns * math.Pi / 3
			for y := img.Rect.Min.Y; y < img.Rect.Max.Y; y++ {
				for x := img.Rect.Min.X; x < img.Rect.Max.X; x++ {
					fx, fy := float64(x)+0.5, float64(y)+0.5
					d := math.Hypot(fx, fy)
					out := edge(hubR - d)
					hole := edge(21 - d)
					// six teeth pointing inwards
					a := math.Mod(math.Atan2(fy, fx)-turn+4*math.Pi, math.Pi/3) - math.Pi/6
					if tooth := min(edge(3.6-math.Abs(d*math.Sin(a))), edge(d-11)); d*math.Cos(a) > 0 {
						hole *= 1 - tooth
					}
					light := 226 - 22*fy/hubR
					v := light*(1-hole) + 40*hole
					img.SetRGBA(x, y, color.RGBA{uint8(v * out), uint8(min(v+4, 255) * out), uint8(min(v+12, 255) * out), uint8(255 * out)})
				}
			}
			t.hubs[n] = img
		}
	})
	return t
}

// reels gives the two reel sizes: the tape leaving one is on the other.
func reels(done float64) (left, right float64) {
	const small, big = 44.0, 104.0
	a, b := small*small, big*big
	return math.Sqrt(b - (b-a)*done), math.Sqrt(a + (b-a)*done)
}

func (t *tape) drawWind(done float64) bool { // whether it changed
	l, r := reels(done)
	if math.Abs(l-t.left) < 0.4 {
		return false
	}
	t.left = l
	wide := window.Dx()
	for y := 0; y < window.Dy(); y++ {
		row, bare, full := t.wind.Pix[y*t.wind.Stride:], t.bare.Pix[y*t.bare.Stride:], t.full.Pix[y*t.full.Stride:]
		for x := 0; x < wide; x++ {
			near, size := x, float32(l)
			if x >= wide/2 { // the right half is the left one in a mirror
				near, size = wide-1-x, float32(r)
			}
			p, off, on := row[x*4:x*4+4:x*4+4], bare[near*4:near*4+4:near*4+4], full[near*4:near*4+4:near*4+4]
			switch in := size - t.far[y*wide/2+near]; {
			case in >= 0.5:
				copy(p, on)
			case in <= -0.5:
				copy(p, off)
			default: // the edge of the reel
				a := int((in + 0.5) * 256)
				for c := range 3 {
					p[c] = uint8((int(on[c])*a + int(off[c])*(256-a)) >> 8)
				}
				p[3] = 255
			}
		}
	}
	return true
}

// plan works out everything drawWind needs, once.
func (t *tape) plan() {
	w, h := window.Dx()/2, window.Dy()
	t.bare, t.full = image.NewRGBA(image.Rect(0, 0, w, h)), image.NewRGBA(image.Rect(0, 0, w, h))
	t.far = make([]float32, w*h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			fx, fy := float64(x)+0.5-float64(w), float64(y)+0.5-float64(h)/2
			d := math.Hypot(fx+hubGap, fy)
			t.far[y*w+x] = float32(d)
			glass := 120 - 26*fy/float64(h)
			ring := 3 * math.Sin(d*1.9) // the wound tape
			s := 0.20 * max(0, 1-float64(y)/40)
			shine := func(r, g, b float64) color.RGBA {
				return color.RGBA{uint8(r + (255-r)*s), uint8(g + (255-g)*s), uint8(min(b+(255-b)*s, 255)), 255}
			}
			t.bare.SetRGBA(x, y, shine(glass*0.78, glass*0.98, glass*1.18))
			t.full.SetRGBA(x, y, shine(74+ring, 54+ring, 48+ring))
		}
	}
}

// frame draws the window onto a page, over what is under it: done is 0 to 1, n counts pictures.
// Unless all of it is wanted, only the two hubs are drawn, because the rest hardly ever moves.
func (t *tape) frame(page, under []uint32, done float64, n int, all bool) {
	if t.drawWind(done) || all {
		for y := 0; y < window.Dy(); y++ {
			at := (window.Min.Y+y)*W + window.Min.X
			row, below, mask := page[at:], under[at:], t.mask.Pix[y*t.mask.Stride:]
			for x := 0; x < window.Dx(); x++ {
				p := t.wind.Pix[y*t.wind.Stride+x*4:]
				c := bgra(int(p[0]), int(p[1]), int(p[2]))
				if t.veil != nil {
					c = veiled(c, t.veil.Pix[t.veil.PixOffset(window.Min.X+x-zone.Min.X, window.Min.Y+y-zone.Min.Y):])
				}
				row[x] = mix(c, below[x], uint32(mask[x])+uint32(mask[x])>>7)
			}
		}
	}
	hub := t.hubs[(n%turns+turns)%turns]
	var line [2*hubR + 2]uint32 // the screen's own memory is slow, so it gets whole lines
	for _, mid := range []int{window.Dx()/2 - hubGap, window.Dx()/2 + hubGap} {
		r := hub.Rect.Add(image.Pt(mid, window.Dy()/2))
		for y := r.Min.Y; y < r.Max.Y; y++ {
			from := hub.Pix[(y-r.Min.Y)*hub.Stride:]
			below := t.wind.Pix[t.wind.PixOffset(r.Min.X, y):]
			row := page[(window.Min.Y+y)*W+window.Min.X+r.Min.X:]
			for x := 0; x < r.Dx(); x++ {
				p, q := from[x*4:x*4+4:x*4+4], below[x*4:x*4+4:x*4+4]
				o := 255 - uint32(p[3])
				line[x] = 0xff000000 | (uint32(p[0])+uint32(q[0])*o/255)<<16 | (uint32(p[1])+uint32(q[1])*o/255)<<8 | (uint32(p[2]) + uint32(q[2])*o/255)
			}
			if t.veil != nil {
				glass := t.veil.Pix[t.veil.PixOffset(window.Min.X+r.Min.X-zone.Min.X, window.Min.Y+y-zone.Min.Y):]
				for x := range line {
					line[x] = veiled(line[x], glass[x*4:x*4+4])
				}
			}
			copy(row, line[:])
		}
	}
}

// tones are how light a cassette is at the top and the bottom: a dark cover gives a darker one.
func (p plastic) tones() (top, low float64) { return 0.52 + 0.35*p.light, 0.30 + 0.37*p.light }

// blankTape is the cassette without its label, which is the same for a whole album.
func blankTape(p plastic) *image.RGBA {
	top, low := p.tones()
	img := image.NewRGBA(image.Rect(0, 0, W, H))
	draw.Draw(img, shell, fade{shell, p.shade(top - 0.26), p.shade(low - 0.16)}, shell.Min, draw.Src) // also its sides
	molded(img, shell.Inset(2), shellRad-2, p.shade(top), p.shade(low))
	shine := shell.Inset(6)
	shine.Max.Y = shine.Min.Y + 60 // fades out behind the label
	shape(img, shine, glass(130), glass(0), cornersOf(shine.Dx(), shine.Dy(), shellRad-6, 0, circle))
	for _, at := range []image.Point{{229, 62}, {795, 62}, {229, 406}, {795, 406}} { // screws
		r := image.Rect(at.X-8, at.Y-8, at.X+8, at.Y+8)
		rounded(img, r, 8, p.shade(low-0.14), p.shade(0.93))
		rounded(img, image.Rect(at.X-5, at.Y-1, at.X+5, at.Y+1), 1, p.shade(0.34), p.shade(0.34))
	}

	// the thick foot of the cassette, with its holes
	shape(img, image.Rect(312, 352, 712, 426), p.shade(top-0.07), p.shade(low-0.06), func(z *vector.Rasterizer) {
		z.MoveTo(24, 0)
		z.LineTo(376, 0)
		z.LineTo(400, 74)
		z.LineTo(0, 74)
		z.ClosePath()
	})
	for _, x := range []int{372, 440, 584, 652} {
		r := image.Rect(x-10, 382, x+10, 402)
		rounded(img, r, 10, p.shade(max(low-0.26, 0.08)), p.shade(low-0.12))
	}
	return img
}

// drawCassette is the cassette on its own, without what turns.
func (j *jukebox) drawCassette() *image.RGBA {
	img := image.NewRGBA(j.sky.Rect)
	t, _, _, _ := j.p.now()
	a := t.album
	pic := j.pics[indexAlbum(j.albums, a)]
	if j.blankFor != a {
		j.blankFor, j.colour = a, plasticOf(pic)
		j.blankTape = blankTape(j.colour)
	}
	copy(img.Pix, j.blankTape.Pix)

	// the label: white writing strip over a slice of the cover
	molded(img, label, labelRad, white, color.RGBA{244, 248, 250, 255})
	strip := image.Rect(label.Min.X+8, label.Min.Y+66, label.Max.X-8, label.Max.Y-8)
	h := pic.Rect.Dx() * strip.Dy() / strip.Dx()
	from := image.Rect(0, (pic.Rect.Dy()-h)/2, pic.Rect.Dx(), (pic.Rect.Dy()+h)/2)
	photo := image.NewRGBA(image.Rect(0, 0, strip.Dx(), strip.Dy()))
	draw.ApproxBiLinear.Scale(photo, photo.Rect, pic, from, draw.Src, nil)
	draw.DrawMask(img, strip, photo, image.Point{}, cut(strip.Dx(), strip.Dy(), cornersOf(strip.Dx(), strip.Dy(), photoRad, photoRad, circle)), image.Point{}, draw.Over)
	draw.Draw(img, image.Rect(label.Min.X+20, label.Min.Y+50, label.Max.X-20, label.Min.Y+52), image.NewUniform(j.colour.shade(0.72)), image.Point{}, draw.Src)
	text(img, soft(aquaBody), ink, label.Min.X+22, label.Min.Y+40, clip(aquaBody, t.title, 440))
	side := "A"
	if j.p.half() {
		side = "B"
	}
	text(img, soft(aquaBody), j.colour.shade(0.36), label.Max.X-42, label.Min.Y+40, side)
	molded(img, window.Inset(-5), glassRad+5, color.RGBA{250, 253, 255, 255}, color.RGBA{196, 218, 234, 255})

	return img
}

// drawTape is everything else on the screen that stays still during a song, but for the door and the keys.
func (j *jukebox) drawTape(st status) *image.RGBA {
	img := image.NewRGBA(j.sky.Rect)
	copy(img.Pix, j.deck.plate.Pix)
	j.drawDisplay(img, st)
	return img
}

func indexAlbum(as []*album, a *album) int {
	for i := range as {
		if as[i] == a {
			return i
		}
	}
	return 0
}
