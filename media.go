package main

import (
	"bytes"
	"embed"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math"
	"strings"
	"sync"

	"golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
)

// The look of the suggestion and the shelves: a white room with green panels, like the menus of
// the consoles around 2005, and every game as the thing it was sold as. Blender photographed each
// kind of box and what is inside once, with blank paper on it (media/photograph.py), and
// media/develop.py made media/things of that. Here a game's own picture is printed on the paper.

//go:embed media/room.jpg media/*.ttf media/things
var mediaFiles embed.FS

var (
	inkDark  = color.RGBA{38, 48, 40, 255}
	inkQuiet = color.RGBA{112, 126, 112, 255}
	leaf     = color.RGBA{74, 130, 22, 255}
	alarm    = color.RGBA{204, 52, 34, 255}
)

var whiteRoom = sync.OnceValue(func() *image.RGBA {
	b, _ := mediaFiles.ReadFile("media/room.jpg")
	pic, _ := jpeg.Decode(bytes.NewReader(b))
	img := image.NewRGBA(image.Rect(0, 0, W, H))
	draw.Draw(img, img.Rect, pic, image.Point{}, draw.Src)
	return img
})

var roomFonts = sync.OnceValue(func() (f [3]*opentype.Font) {
	for i, n := range []string{"light", "medium", "bold"} {
		b, _ := mediaFiles.ReadFile("media/" + n + ".ttf")
		f[i], _ = opentype.Parse(b)
	}
	return
})

func finely(size float64) font.Face  { return faceOf(roomFonts()[0], size) }
func plainly(size float64) font.Face { return faceOf(roomFonts()[1], size) }
func boldly(size float64) font.Face  { return faceOf(roomFonts()[2], size) }

// ---- things ----

// A thing is one photograph: itself with black paper on it, and how brightly white paper shines
// there, on the picture and on the sides of a carton.
type thing struct {
	self   *image.NRGBA // not multiplied by its alpha, whatever the type says: it already is
	pic    *image.Gray
	side   *image.Gray
	at     image.Point // in the room
	ratio  float64     // of the picture
	corner [4][2]float64
	solid  image.Rectangle // without the shadow
}

var thingTable = sync.OnceValue(func() map[string][]float64 {
	b, _ := mediaFiles.ReadFile("media/things/things.txt")
	t := map[string][]float64{}
	for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		f := strings.Fields(l)
		v := make([]float64, len(f)-1)
		for i := range v {
			fmt.Sscan(f[i+1], &v[i])
		}
		t[f[0]] = v
	}
	return t
})

var things struct {
	sync.Mutex
	got map[string]*thing
}

func thingNamed(name string) *thing {
	things.Lock()
	defer things.Unlock()
	if t := things.got[name]; t != nil {
		return t
	}
	load := func(what string) image.Image {
		b, err := mediaFiles.ReadFile("media/things/" + name + "_" + what + ".png")
		if err != nil {
			return nil
		}
		img, _ := png.Decode(bytes.NewReader(b))
		return img
	}
	v := thingTable()[name]
	t := &thing{at: image.Pt(int(v[0]), int(v[1])), ratio: v[2]}
	for i := range t.corner {
		t.corner[i] = [2]float64{v[3+2*i], v[4+2*i]}
	}
	t.self = load("k").(*image.NRGBA)
	t.pic = load("a").(*image.Gray)
	for y := range t.self.Rect.Dy() {
		for x := range t.self.Rect.Dx() {
			if t.self.Pix[y*t.self.Stride+x*4+3] > 250 {
				t.solid = t.solid.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	t.side, _ = load("s").(*image.Gray)
	if things.got == nil {
		things.got = map[string]*thing{}
	}
	things.got[name] = t
	return t
}

// Light adds up in straight numbers, not in those of a screen: 4095 is white.
var straight, curved = func() (s [256]uint32, c [4096]uint8) {
	for i := range s {
		s[i] = uint32(4095*math.Pow(float64(i)/255, 2.2) + 0.5)
	}
	for i := range c {
		c[i] = uint8(255*math.Pow(float64(i)/4095, 1/2.2) + 0.5)
	}
	return
}()

// cropped is the part of a picture that fills this shape, a little above the middle.
func cropped(pic *image.RGBA, ratio float64) image.Rectangle {
	w, h := pic.Rect.Dx(), pic.Rect.Dy()
	if float64(w) > ratio*float64(h) {
		n := int(ratio * float64(h))
		return image.Rect((w-n)/2, 0, (w+n)/2, h)
	}
	n := int(float64(w) / ratio)
	return image.Rect(0, (h-n)*3/8, w, (h-n)*3/8+n)
}

// print is the thing with this picture on it, multiplied by its alpha.
func (t *thing) print(pic *image.RGBA, side color.RGBA) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, t.self.Rect.Dx(), t.self.Rect.Dy()))
	from := cropped(pic, t.ratio)
	m := homography(t.corner, from)
	paper := [3]uint32{straight[side.R], straight[side.G], straight[side.B]}
	x1, y1 := pic.Rect.Dx()-1, pic.Rect.Dy()-1
	parallel(out.Rect.Dy(), func(y0, yn int) {
		for y := y0; y < yn; y++ {
			k, o := t.self.Pix[y*t.self.Stride:], out.Pix[y*out.Stride:]
			a := t.pic.Pix[y*t.pic.Stride:]
			for x := range out.Rect.Dx() {
				p, q := k[x*4:x*4+4:x*4+4], o[x*4:x*4+4:x*4+4]
				q[3] = p[3]
				l := [3]uint32{straight[p[0]], straight[p[1]], straight[p[2]]}
				if g := uint32(a[x]); g > 0 {
					fx, fy := float64(x)+0.5, float64(y)+0.5
					z := 1 / (m[6]*fx + m[7]*fy + 1)
					u, v := int((m[0]*fx+m[1]*fy+m[2])*z*256)-128, int((m[3]*fx+m[4]*fy+m[5])*z*256)-128
					u, v = max(0, min(x1<<8, u)), max(0, min(y1<<8, v))
					c := pic.Pix[v>>8*pic.Stride+u>>8*4:]
					d := pic.Pix[min(v>>8+1, y1)*pic.Stride+u>>8*4:]
					r := min(u>>8+1, x1)*4 - u>>8*4
					s, w := uint32(u&255), uint32(v&255)
					for i := range l {
						top := uint32(c[i])*(256-s) + uint32(c[r+i])*s
						low := uint32(d[i])*(256-s) + uint32(d[r+i])*s
						l[i] += straight[(top*(256-w)+low*w)>>16] * g / 204
					}
				}
				if t.side != nil {
					if g := uint32(t.side.Pix[y*t.side.Stride+x]); g > 0 {
						for i := range l {
							l[i] += paper[i] * g / 204
						}
					}
				}
				q[0], q[1], q[2] = min(p[3], curved[min(4095, l[0])]), min(p[3], curved[min(4095, l[1])]), min(p[3], curved[min(4095, l[2])])
			}
		}
	})
	return out
}

// homography is where in the rectangle a place between the four corners is, as eight numbers.
func homography(c [4][2]float64, r image.Rectangle) (m [8]float64) {
	to := [4][2]float64{{float64(r.Min.X), float64(r.Min.Y)}, {float64(r.Max.X), float64(r.Min.Y)}, {float64(r.Max.X), float64(r.Max.Y)}, {float64(r.Min.X), float64(r.Max.Y)}}
	var e [8][9]float64
	for i := range c {
		x, y, u, v := c[i][0], c[i][1], to[i][0], to[i][1]
		e[2*i] = [9]float64{x, y, 1, 0, 0, 0, -u * x, -u * y, u}
		e[2*i+1] = [9]float64{0, 0, 0, x, y, 1, -v * x, -v * y, v}
	}
	for i := range e {
		best := i
		for j := i; j < 8; j++ {
			if math.Abs(e[j][i]) > math.Abs(e[best][i]) {
				best = j
			}
		}
		e[i], e[best] = e[best], e[i]
		for j := range e {
			if j != i {
				f := e[j][i] / e[i][i]
				for k := i; k < 9; k++ {
					e[j][k] -= f * e[i][k]
				}
			}
		}
	}
	for i := range m {
		m[i] = e[i][8] / e[i][i]
	}
	return
}

// inKind is what a game came on, by the folder it is in, and boxKind what that was sold in.
var kinds = map[string][2]string{
	"PS": {"jewel", "disc"}, "SS": {"jewel", "disc"}, "DC": {"jewel", "disc"}, "SEGACD": {"jewel", "disc"}, "PCECD": {"jewel", "disc"},
	"PSP": {"psp", "umd"}, "NDS": {"ds", "ds"}, "PCE": {"jewel", "hucard"},
	"MD": {"clam", "md"}, "GEN": {"clam", "md"}, "32X": {"", "md"}, "SMS": {"clam", "sms"}, "SG1000": {"", "sms"},
	"N64": {"", "n64"}, "SFC": {"", "snes"}, "SUPA": {"", "snes"}, "FC": {"", "nes"}, "GBA": {"", "gba"}, "MGBA": {"", "gba"},
	"GB": {"", "gb"}, "GBC": {"", "gbc"}, "SGB": {"", "gb"}, "VB": {"", "gb"}, "PKM": {"", "gbc"},
	"GG": {"", "gg"}, "A2600": {"", "atari"}, "A5200": {"", "atari"}, "A7800": {"", "atari"}, "COLECO": {"", "atari"},
	"LYNX": {"", "lynx"}, "WS": {"", "ws"}, "WSC": {"", "ws"}, "NGP": {"", "ws"}, "NGPC": {"", "ws"}, "FBN": {"", "pcb"},
}

// kind names the two things a game is, by the shape of its cover where there were several.
func (g game) kind(pic *image.RGBA) (box, in string) {
	k, ok := kinds[tag(g.folder())]
	if !ok {
		k[1] = "floppy" // home computers, and games people make today
	}
	ratio := float64(pic.Rect.Dx()) / float64(pic.Rect.Dy())
	if box = k[0]; box == "jewel" && ratio > 1.07 {
		box = "jewelw" // the cover is with the hinge
	} else if box == "" {
		switch {
		case ratio < 0.84:
			box = "p"
		case ratio < 1.18:
			box = "s"
		default:
			box = "l"
		}
	}
	return box, k[1]
}

// edgeColour is the colour of the sides: that of the cover where it meets them.
func edgeColour(pic *image.RGBA) color.RGBA {
	var sum [3]int
	h := pic.Rect.Dy()
	for y := range h {
		for x := 3; x < 7; x++ {
			p := pic.Pix[y*pic.Stride+x*4:]
			sum[0], sum[1], sum[2] = sum[0]+int(p[0]), sum[1]+int(p[1]), sum[2]+int(p[2])
		}
	}
	n := max(1, h*4)
	return color.RGBA{uint8(sum[0] / n), uint8(sum[1] / n), uint8(sum[2] / n), 255}
}

// cover is the picture of a game, or its title where there is none.
func cover(g game) *image.RGBA {
	if pic := coverPicture(g, 400, 400); pic != nil && pic.Rect.Dx() > 40 && pic.Rect.Dy() > 40 {
		return pic
	}
	if k := kinds[tag(g.folder())][0]; k == "jewel" || k == "ds" {
		return noArt(g.title, 400, 400)
	}
	return noArt(g.title, 284, 400)
}

func noArt(title string, w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	block(img, img.Rect, color.RGBA{104, 160, 48, 255})
	block(img, image.Rect(0, h-h/5, w, h), color.RGBA{244, 250, 238, 255})
	lines := wrap(boldly(32), title, w-44)
	y := h*2/5 - len(lines)*19 + 30 // in the middle, which labels show too
	for _, l := range lines {
		text(img, boldly(32), color.RGBA{250, 255, 244, 255}, 22, y, l)
		y += 38
	}
	return img
}

// smaller is a printed thing at part of its size.
func smaller(t *image.RGBA, by, of int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, t.Rect.Dx()*by/of, t.Rect.Dy()*by/of))
	draw.CatmullRom.Scale(img, img.Rect, t, t.Rect, draw.Src, nil)
	return img
}

// lay puts a printed thing on a picture, and its image in the floor under it.
func lay(img, t *image.RGBA, at image.Point, mirror int) {
	for x := range t.Rect.Dx() {
		foot := t.Rect.Dy() - 1
		for foot >= 0 && t.Pix[foot*t.Stride+x*4+3] < 230 {
			foot--
		}
		for y := range t.Rect.Dy() {
			over(img, at.X+x, at.Y+y, t.Pix[y*t.Stride+x*4:], 255)
		}
		for i := range min(mirror, foot) {
			over(img, at.X+x, at.Y+foot+1+i, t.Pix[(foot-i)*t.Stride+x*4:], uint32((mirror-i)*(mirror-i)*58/(mirror*mirror)))
		}
	}
}

// over puts a pixel that is multiplied by its alpha on a picture, a of 255 parts of it.
func over(img *image.RGBA, x, y int, p []uint8, a uint32) {
	if !(image.Point{x, y}).In(img.Rect) || p[3] == 0 {
		return
	}
	q := img.Pix[img.PixOffset(x, y):]
	n := 255 - uint32(p[3])*a/255
	for i := range 3 {
		q[i] = uint8(min(255, (uint32(p[i])*a+uint32(q[i])*n)/255))
	}
}

// ---- words ----

// pill is an outline with round ends.
func pill(img *image.RGBA, r image.Rectangle, rad, thick float64, c color.RGBA) {
	cx, cy := float64(r.Min.X+r.Max.X)/2, float64(r.Min.Y+r.Max.Y)/2
	hx, hy := float64(r.Dx())/2-rad, float64(r.Dy())/2-rad
	for y := r.Min.Y - 1; y <= r.Max.Y; y++ {
		for x := r.Min.X - 1; x <= r.Max.X; x++ {
			dx, dy := math.Max(math.Abs(float64(x)+0.5-cx)-hx, 0), math.Max(math.Abs(float64(y)+0.5-cy)-hy, 0)
			d := math.Abs(math.Hypot(dx, dy) - rad + thick/2)
			if a := math.Min(1, thick/2+0.5-d); a > 0 && (hx > 0 || hy > 0 || true) && math.Max(dx, dy) > 0 {
				blend(img.Pix[img.PixOffset(x, y):], uint32(c.R), uint32(c.G), uint32(c.B), uint32(a*255))
			}
		}
	}
}

const headLine, keyLine = 60, 722

// heading is what is on show, and something about it.
func heading(img *image.RGBA, name, about string, c color.RGBA, st status) {
	x := text(img, finely(35), inkDark, margin, headLine, strings.ToLower(name)) + 12
	text(img, finely(35), c, x, headLine, about)
	charge(img, st)
}

func charge(img *image.RGBA, st status) {
	const mid, right = 50, W - margin
	line, fill := inkQuiet, leaf
	if st.low() {
		line, fill = alarm, alarm
	}
	body := image.Rect(right-36, mid-8, right-4, mid+8)
	pill(img, body, 5, 1.6, line)
	block(img, image.Rect(right-2, mid-3, right, mid+3), line)
	in := body.Inset(4)
	in.Max.X = in.Min.X + max(2, in.Dx()*min(st.pct, 100)/100)
	block(img, in, fill)
	n := fmt.Sprint(st.pct)
	x := body.Min.X - 9 - width(plainly(20), n)
	text(img, plainly(20), line, x, mid+7, n)
	if st.charging {
		x -= 12
		boltIcon(img, x, mid, leaf)
		x -= 5
	}
	switch st.blue {
	case blueUsed:
		blueRune(img, x-18, mid, 21, leaf)
	case blueOn:
		blueRune(img, x-18, mid, 21, color.RGBA{168, 182, 164, 255})
	}
}

// keys is what the buttons do.
func keys(img *image.RGBA, hs [][2]string) {
	x := margin
	for _, h := range hs {
		n := width(plainly(16), h[0])
		w := max(28, n+20)
		pill(img, image.Rect(x, keyLine-14, x+w, keyLine+14), 14, 1.6, inkQuiet)
		text(img, plainly(16), inkDark, x+(w-n)/2, keyLine+6, h[0])
		x = text(img, plainly(20), inkQuiet, x+w+9, keyLine+7, h[1]) + 28
	}
}

const cardX, cardWide = 604, W - margin - 604

func render(g game, reason, genre string, st status) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, W, H))
	copy(img.Pix, whiteRoom().Pix)
	pic := cover(g)
	box, in := g.kind(pic)
	b, i := thingNamed("turned_"+box), thingNamed("in_"+in)
	lay(img, b.print(pic, edgeColour(pic)), b.at, 90)
	edge := b.at.X + int(b.corner[2][0]) // of the box; what was inside stands before it
	at := i.solid                        // three quarters of the size, on the same spot of the floor, and clear of the words
	at.Min.X, at.Min.Y, at.Max.X, at.Max.Y = at.Min.X*3/4, at.Min.Y*3/4, at.Max.X*3/4, at.Max.Y*3/4
	x := min(edge-at.Min.X-at.Dx()/3, cardX-36-at.Max.X)
	lay(img, smaller(i.print(pic, inkDark), 3, 4), image.Pt(x, i.at.Y+i.solid.Max.Y-at.Max.Y), 60)

	if genre == "" {
		genre = "surprise me"
	}
	heading(img, genre, "", leaf, st)
	text(img, plainly(20), inkQuiet, margin+1, headLine+32, reason)

	size, title := cardTitle(g.title, cardWide)
	line := int(size * 1.08)
	var hook []string
	if g.hook != "" {
		hook = wrap(finely(25), g.hook, cardWide)
	}
	y := 400 - (len(title)*line+len(hook)*32+50)/2 + int(size*0.8)
	for _, l := range title {
		text(img, boldly(size), inkDark, cardX, y, l)
		y += line
	}
	y += 34 - int(size*0.8)
	for _, l := range hook {
		text(img, finely(25), inkDark, cardX, y, l)
		y += 32
	}
	text(img, plainly(21), leaf, cardX, y+12, g.system())
	keys(img, [][2]string{{"A", "play"}, {"Right", "another"}, {"L2 R2", "genre"}, {"Select", "shelves"}, {"Y", "years"}})
	return img
}

// cardTitle wraps a title into three lines at most, smaller if it has to be.
func cardTitle(s string, wide int) (float64, []string) {
	for size := 54.0; ; size -= 6 {
		if l := wrap(boldly(size), s, wide); size < 30 || len(l) <= 3 && widest(boldly(size), l) <= wide {
			return size, l
		}
	}
}
