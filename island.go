package main

import (
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/vector"
)

// The island: a black pill that drops in at the top for volume, brightness and headphones.
// It is laid over whatever screen is showing and leaves that screen as it was.

const (
	isleVolume = iota
	isleLight
	isleWarm
	islePhones
	isleSong
)

const wakeUp = 0xfff // an event type of our own: something to show

var isleBox = image.Rect(222, 0, 802, 104) // the island never leaves this

type note struct {
	kind        int
	title, line string
	busy        bool                                          // still going on
	icon        func(img *image.RGBA, x, y int, c color.RGBA) // instead of headphones
}

// nowSong is what the island shows while it rests in music mode.
type nowSong struct {
	title     string
	pos, secs float64
	playing   bool
	album     *album
	cover     *image.RGBA
}

type island struct {
	ch    chan<- event
	song  func() nowSong
	rest  bool // stay open, showing the song
	kind  int  // what it shows at this moment
	next  time.Time
	key   string      // the song details last drawn
	pic   *image.RGBA // a small cover
	of    *album
	look  dress           // the colours that go with it
	bars  image.Rectangle // where the dancing bars are
	blank *image.RGBA     // and the island without them
	still bool            // nothing is moving but the bars
	mu    sync.Mutex
	in    *note // left here by background work

	soft      bool // the look of music mode
	n         note
	held      bool // a volume key is down
	until     time.Time
	at, since time.Time // last step, and when this note came
	alive     bool
	w, h, y   spring
	level     float64
}

type spring struct{ at, speed float64 }

func (s *spring) step(to, dt float64) {
	s.speed += ((to-s.at)*300 - s.speed*26) * dt
	s.at += s.speed * dt
}

// tell shows a note. Any goroutine may call it.
func (is *island) tell(n note) {
	is.mu.Lock()
	is.in = &n
	is.mu.Unlock()
	select {
	case is.ch <- event{typ: wakeUp}:
	default:
	}
}

func (is *island) show(n note, now time.Time) {
	is.n, is.next = n, time.Time{}
	is.turn(n.kind, now)
	is.until = now.Add(1400 * time.Millisecond)
	if n.kind == islePhones {
		is.until = now.Add(2800 * time.Millisecond)
	}
	if n.busy {
		is.until = now.Add(40 * time.Second)
	}
}

// turn starts showing another kind of thing, dropping in first if need be.
func (is *island) turn(kind int, now time.Time) {
	if !is.alive {
		is.alive, is.at, is.kind = true, now, -1
		is.w, is.h, is.y = spring{at: 110}, spring{at: 30}, spring{at: -36}
	}
	if kind != is.kind {
		is.kind, is.since = kind, now
		if kind < islePhones {
			v, top := level(kind)
			is.level = float64(v) / float64(top)
		}
	}
}

// due says whether there is anything to do yet, so that a resting island costs nothing.
func (is *island) due(now time.Time) bool {
	is.mu.Lock()
	news := is.in != nil
	is.mu.Unlock()
	if is.rest {
		s := is.song()
		if key := fmt.Sprint(s.title, int(s.pos), s.playing); key != is.key {
			is.key, news = key, true
		}
	}
	return news || !now.Before(is.next)
}

// step moves everything on to now and says when to come back; 0 means the island has gone.
func (is *island) step(now time.Time) time.Duration {
	is.mu.Lock()
	if is.in != nil {
		is.show(*is.in, now)
		is.in = nil
	}
	is.mu.Unlock()
	open := is.held || now.Before(is.until)
	if open {
		is.turn(is.n.kind, now)
	} else if is.rest {
		open = true
		is.turn(isleSong, now)
	}
	if !is.alive {
		return 0
	}
	w, h, y := 110.0, 30.0, -36.0
	if open {
		w, h = is.size()
		y = 12
	}
	for dt := min(now.Sub(is.at).Seconds(), 0.05); dt > 0; dt -= 0.004 {
		t := min(dt, 0.004)
		is.w.step(w, t)
		is.h.step(h, t)
		is.y.step(y, t)
		if is.kind < islePhones {
			v, top := level(is.kind)
			is.level += (float64(v)/float64(top) - is.level) * (1 - math.Exp(-t*22))
		}
	}
	is.at = now
	if !open && is.y.at+is.h.at < 0 {
		is.alive = false
		return 0
	}
	is.still = math.Abs(is.y.at-y)+math.Abs(is.w.at-w)+math.Abs(is.h.at-h) < 0.5 && now.Sub(is.since) > 300*time.Millisecond
	switch {
	case !is.still:
		return 16 * time.Millisecond
	case is.kind == isleSong && is.song().playing:
		return 125 * time.Millisecond // the dancing bars
	case is.kind == isleSong:
		return time.Hour
	case is.kind != islePhones:
		return 30 * time.Millisecond // the level may still change
	case is.n.busy:
		return 300 * time.Millisecond // the dots
	}
	return max(is.until.Sub(now), time.Millisecond)
}

// level reads what NextUI's volume keys have set, and how far it goes.
func level(kind int) (v, top int) {
	b, _ := os.ReadFile("/dev/shm/SharedSettings")
	return parseLevel(b, kind)
}

func parseLevel(b []byte, kind int) (v, top int) {
	if kind >= islePhones {
		return 0, 1
	}
	top = [...]int{20, 10, 40}[kind]
	at := func(i int) int { return int(int32(binary.LittleEndian.Uint32(b[i*4:]))) }
	if len(b) < 29*4 || at(0) != 11 { // the layout this was written for
		return 0, top
	}
	index, other := [...]int{4, 1, 2}[kind], [...]int{14, 9, 10}[kind]
	if kind == isleVolume && (at(27) != 0 || at(28) != 0) { // a cable, or headphones
		index = 3
	}
	if at(5) != 0 && at(other) != -69 { // the side switch has its own value; -69 means it has not
		index = other
	}
	return max(0, min(at(index), top)), top
}

func (is *island) fonts() (big, little font.Face) {
	if is.soft {
		return soft(aquaBody), soft(aquaSmall)
	}
	return face(small), face(20)
}

func (is *island) size() (w, h float64) {
	switch is.kind {
	case isleSong:
		return 480, 76
	case isleVolume, isleLight, isleWarm:
		return 400, 58
	}
	big, little := is.fonts()
	return float64(min(max(width(big, is.n.title), width(little, is.n.line+"..."))+84+36, isleBox.Dx()-20)), 80
}

// draw puts the island on img, whose Rect is isleBox.
func (is *island) draw(img *image.RGBA) {
	w, h := int(is.w.at/2)*2, int(math.Round(is.h.at))
	r := image.Rect(W/2-w/2, 0, W/2+w/2, h).Add(image.Pt(0, int(math.Round(is.y.at))))
	rad := float32(min(float64(h)/2, 32))
	if is.soft {
		rounded(img, r.Inset(-2).Add(image.Pt(0, 4)), rad+2, tinted(10, 30, 60, 50), tinted(10, 30, 60, 70))
		if s := is.song; s != nil {
			is.wear(s())
		}
		rounded(img, r, rad, is.look.top, is.look.low)
	} else {
		rounded(img, r, rad, dim, dim)
		rounded(img, r.Inset(2), rad-2, black, black)
	}
	fullW, fullH := is.size()
	seen := min((is.h.at-30)/(fullH-30), (is.w.at-110)/(fullW-110), is.at.Sub(is.since).Seconds()/0.15, 1)
	if seen <= 0.3 {
		return
	}
	seen = (seen - 0.3) / 0.7
	under := black
	if is.soft {
		under = between(is.look.top, is.look.low, 0.5)
	}
	c := func(c color.RGBA) color.RGBA { return between(under, c, seen) } // fading in
	main, quiet, off := is.look.main, is.look.quiet, is.look.off
	on, top, low := main, main, main
	if !is.soft {
		main, quiet, on, off, top, low = bright, dim, green, color.RGBA{16, 60, 30, 255}, green, green
	}
	big, little := is.fonts()
	mid := (r.Min.Y + r.Max.Y) / 2
	x := W/2 - int(fullW)/2
	if is.kind == isleSong {
		is.drawSong(img, image.Rect(x, r.Min.Y, x+int(fullW), r.Max.Y), seen, c)
		return
	}
	if is.kind == islePhones {
		icon := is.n.icon
		if icon == nil {
			icon = phonesIcon
		}
		icon(img, x+42, mid, c(main))
		text(img, big, c(main), x+74, mid-5, cutTo(big, is.n.title, int(fullW)-74-28))
		line, tone := is.n.line, quiet
		if is.n.busy {
			line += "..."[:1+int(is.at.Sub(is.since)/(300*time.Millisecond))%3]
		} else if line == "Connected" {
			tone = on
		}
		text(img, little, c(tone), x+74, mid+23, cutTo(little, line, int(fullW)-74-28))
		return
	}
	switch is.kind {
	case isleVolume:
		speakerIcon(img, x+38, mid, c(main), c(off), is.level)
	case isleLight:
		sunIcon(img, x+38, mid, c(main))
	case isleWarm:
		if is.soft {
			sunIcon(img, x+38, mid, c(main))
			break
		}
		sunIcon(img, x+38, mid, c(color.RGBA{255, 180, 84, 255}))
		top, low = color.RGBA{255, 200, 120, 255}, color.RGBA{255, 150, 50, 255}
	}
	bar := image.Rect(x+70, mid-6, x+int(fullW)-74, mid+6)
	rounded(img, bar, 6, c(off), c(off))
	if long := int(float64(bar.Dx()) * is.level); long > 2 {
		bar.Max.X = bar.Min.X + max(12, long)
		rounded(img, bar, 6, c(top), c(low))
	}
	v, _ := level(is.kind)
	s := fmt.Sprint(v)
	text(img, big, c(main), x+int(fullW)-28-width(big, s), mid+9, s)
}

// dress is what the island wears in music mode: the plastic of the cassette it turns into.
type dress struct{ top, low, main, quiet, off color.RGBA }

func (is *island) wear(s nowSong) {
	if s.album == is.of && is.look.top.A != 0 {
		return
	}
	is.of, is.pic = s.album, nil
	if s.album == nil {
		is.look = dress{color.RGBA{14, 18, 24, 255}, color.RGBA{4, 6, 10, 255}, white, color.RGBA{160, 170, 184, 255}, color.RGBA{62, 70, 82, 255}}
		return
	}
	is.look = plasticOf(s.cover).dress()
}

// dress keeps the words readable: a little darker under white ones, or lighter under dark ones.
func (p plastic) dress() (d dress) {
	top, low := p.tones()
	d.main = white
	if lumen(p.shade((top+low)/2)) > 0.26 {
		d.main = ink
	}
	d.top, d.low = p.shade(top), p.shade(low)
	for contrast(d.main, d.top) < 4.5 || contrast(d.main, d.low) < 4.5 {
		if d.main == white {
			top, low = min(top, max(top, low)-0.01), min(low, max(top, low)-0.01)
		} else {
			top, low = max(top, min(top, low)+0.01), max(low, min(top, low)+0.01)
		}
		d.top, d.low = p.shade(top), p.shade(low)
	}
	mid := between(d.top, d.low, 0.5)
	d.quiet, d.off = between(mid, d.main, 0.85), between(mid, d.main, 0.3)
	return
}

func between(a, b color.RGBA, t float64) color.RGBA {
	m := func(a, b uint8) uint8 { return uint8(float64(a) + (float64(b)-float64(a))*t) }
	return color.RGBA{m(a.R, b.R), m(a.G, b.G), m(a.B, b.B), 255}
}

// lumen and contrast are the usual ones for readable text, 0 to 1 and 1 to 21.
func lumen(c color.RGBA) float64 {
	f := func(v uint8) float64 { return math.Pow((float64(v)/255+0.055)/1.055, 2.4) }
	return 0.2126*f(c.R) + 0.7152*f(c.G) + 0.0722*f(c.B)
}

func contrast(a, b color.RGBA) float64 {
	x, y := lumen(a)+0.05, lumen(b)+0.05
	return max(x/y, y/x)
}

// drawSong is the resting island: cover, title, progress, and bars that dance while it plays.
func (is *island) drawSong(img *image.RGBA, r image.Rectangle, seen float64, c func(color.RGBA) color.RGBA) {
	const in = 10 // so the cover's corners share their centre with the island's: 32 less 10
	s := is.song()
	mid := (r.Min.Y + r.Max.Y) / 2
	side := 76 - 2*in
	if is.pic == nil {
		is.pic = image.NewRGBA(image.Rect(0, 0, side, side))
		draw.CatmullRom.Scale(is.pic, is.pic.Rect, s.cover, s.cover.Rect, draw.Src, nil)
	}
	mask := cut(side, side, corners(side, side, 32-in, 32-in))
	for i := range mask.Pix {
		mask.Pix[i] = uint8(float64(mask.Pix[i]) * seen)
	}
	at := image.Rect(r.Min.X+in, mid-side/2, r.Min.X+in+side, mid+side/2)
	draw.DrawMask(img, at, is.pic, image.Point{}, mask, image.Point{}, draw.Over)

	left, right := at.Max.X+16, r.Max.X-64
	text(img, soft(aquaBody), c(is.look.main), left, mid-4, clip(aquaBody, s.title, right-left))
	quiet := c(is.look.quiet)
	now := clock(s.pos)
	text(img, soft(20), quiet, right-softWidth(20, now), mid+23, now)
	bar := image.Rect(left, mid+13, right-max(62, 14+softWidth(20, clock(s.secs))), mid+19)
	off := c(is.look.off)
	rounded(img, bar, 3, off, off)
	if s.secs > 0 {
		bar.Max.X = bar.Min.X + max(6, int(float64(bar.Dx())*min(s.pos/s.secs, 1)))
		rounded(img, bar, 3, c(is.look.main), c(is.look.main))
	}
	if !s.playing {
		playIcon(img, image.Rect(r.Max.X-44, mid-11, r.Max.X-24, mid+11), quiet, true)
		return
	}
	is.bars = image.Rect(r.Max.X-48, mid-14, r.Max.X-48+25, mid+14)
	is.blank = image.NewRGBA(is.bars)
	draw.Draw(is.blank, is.bars, img, is.bars.Min, draw.Src)
	is.dance(img, c(is.look.main))
}

// dance draws the bars beside the title, over a clean piece of island.
func (is *island) dance(img *image.RGBA, c color.RGBA) {
	draw.Draw(img, is.bars, is.blank, is.bars.Min, draw.Src)
	mid := (is.bars.Min.Y + is.bars.Max.Y) / 2
	t := float64(is.at.UnixMilli()) / 1000
	for i, speed := range []float64{7.1, 9.7, 8.3, 11.2} {
		h := 5 + int(9*math.Abs(math.Sin(t*speed*0.6+float64(i)*1.7)))
		x := is.bars.Min.X + i*7
		rounded(img, image.Rect(x, mid-h, x+4, mid+h), 2, c, c)
	}
}

func cutTo(f font.Face, s string, room int) string {
	if width(f, s) <= room {
		return s
	}
	r := []rune(s)
	for len(r) > 1 && width(f, string(r)+"...") > room {
		r = r[:len(r)-1]
	}
	return strings.TrimRight(string(r), " ") + "..."
}

// ---- icons, drawn around a middle point ----

// ring is part of a circle's outline; angles go clockwise from the right, in degrees.
func ring(img *image.RGBA, x, y int, rad, thick, from, to float64, c color.RGBA) {
	const half = 20
	shape(img, image.Rect(x-half, y-half, x+half, y+half), c, c, func(z *vector.Rasterizer) {
		const steps = 24
		for i := 0; i <= 2*steps+1; i++ {
			at, d := i, rad
			if i > steps {
				at, d = 2*steps+1-i, rad-thick
			}
			sin, cos := math.Sincos((from + (to-from)*float64(at)/steps) * math.Pi / 180)
			px, py := float32(half+d*cos), float32(half+d*sin)
			if i == 0 {
				z.MoveTo(px, py)
			} else {
				z.LineTo(px, py)
			}
		}
		z.ClosePath()
	})
}

func speakerIcon(img *image.RGBA, x, y int, on, off color.RGBA, level float64) {
	shape(img, image.Rect(x-16, y-12, x+2, y+12), on, on, func(z *vector.Rasterizer) {
		z.MoveTo(1, 7.5)
		z.LineTo(7, 7.5)
		z.LineTo(16, 0.5)
		z.LineTo(16, 23.5)
		z.LineTo(7, 16.5)
		z.LineTo(1, 16.5)
		z.ClosePath()
	})
	for i, rad := range []float64{9, 15.5} {
		c := off
		if level > float64(i)*0.5+0.01 {
			c = on
		}
		ring(img, x, y, rad, 3, -42, 42, c)
	}
}

func sunIcon(img *image.RGBA, x, y int, c color.RGBA) {
	rounded(img, image.Rect(x-7, y-7, x+7, y+7), 7, c, c)
	for a := 0.0; a < 360; a += 45 {
		ring(img, x, y, 15, 4.5, a-6, a+6, c)
	}
}

func phonesIcon(img *image.RGBA, x, y int, c color.RGBA) {
	ring(img, x, y+1, 17, 3.5, 180, 360, c)
	rounded(img, image.Rect(x-18, y, x-8, y+16), 4, c, c)
	rounded(img, image.Rect(x+8, y, x+18, y+16), 4, c, c)
}

// ---- on the screen ----

// lay keeps a clean copy of what is under the island on a page and draws the island there.
func (s *screen) lay(page int) {
	if !s.over[page] {
		s.over[page] = true
		s.each(func(y, at, n int) { copy(s.under[page][n:n+isleBox.Dx()], s.pages[page][at:]) })
	}
	if s.pic == nil {
		s.pic = image.NewRGBA(isleBox)
	}
	if s.picAt != s.isle.at || !slices.Equal(s.picOn, s.under[page]) {
		s.picAt, s.picOn = s.isle.at, append(s.picOn[:0], s.under[page]...)
		for i, c := range s.under[page] {
			p := s.pic.Pix[i*4 : i*4+4 : i*4+4]
			p[0], p[1], p[2], p[3] = uint8(c>>16), uint8(c>>8), uint8(c), 255
		}
		s.isle.draw(s.pic)
		s.picKey = s.isle.key
	}
	s.blit(page, isleBox)
}

// blit copies part of the drawn island to a page.
func (s *screen) blit(page int, r image.Rectangle) {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		row, from := s.pages[page][y*W+r.Min.X:y*W+r.Max.X], s.pic.Pix[s.pic.PixOffset(r.Min.X, y):]
		for x := range row {
			p := from[x*4 : x*4+4 : x*4+4]
			row[x] = 0xff000000 | uint32(p[0])<<16 | uint32(p[1])<<8 | uint32(p[2])
		}
	}
}

// lift takes the island off a page again.
func (s *screen) lift(page int) {
	if s.over[page] {
		s.over[page] = false
		s.each(func(y, at, n int) { copy(s.pages[page][at:at+isleBox.Dx()], s.under[page][n:]) })
	}
}

func (s *screen) each(do func(y, at, n int)) {
	for p := range s.under {
		if s.under[p] == nil {
			s.under[p] = make([]uint32, isleBox.Dx()*isleBox.Dy())
		}
	}
	for y := isleBox.Min.Y; y < isleBox.Max.Y; y++ {
		do(y, y*W+isleBox.Min.X, (y-isleBox.Min.Y)*isleBox.Dx())
	}
}

// patch changes some lines of both pages, going under the island.
func (s *screen) patch(from, to int, still []uint32) {
	for page := range s.pages {
		had := s.over[page]
		if had {
			s.each(func(y, at, n int) {
				if y >= from && y < to {
					copy(s.under[page][n:n+isleBox.Dx()], still[at:])
				}
			})
		}
		for y := from; y < to; y++ {
			row, src := s.pages[page][y*W:(y+1)*W], still[y*W:(y+1)*W]
			if had && y >= isleBox.Min.Y && y < isleBox.Max.Y {
				copy(row[:isleBox.Min.X], src)
				copy(row[isleBox.Max.X:], src[isleBox.Max.X:])
			} else {
				copy(row, src)
			}
		}
	}
}

// tick moves the island along and says when it next wants to move; 0 is never.
func (s *screen) tick(now time.Time) time.Duration {
	if s.isle == nil {
		return 0
	}
	is := s.isle
	if !is.alive && !is.rest || !is.due(now) {
		is.mu.Lock()
		news := is.in != nil
		is.mu.Unlock()
		if !news {
			if !is.alive {
				return 0
			}
			return is.next.Sub(now)
		}
	}
	was := is.alive
	onlyBars := is.still && is.kind == isleSong && is.key == s.picKey && s.over[s.page] && s.picAt == is.at && is.song().playing
	again := is.step(now)
	if onlyBars && is.still && is.kind == isleSong {
		is.next = now.Add(again)
		is.dance(s.pic, is.look.main)
		s.picAt = is.at
		s.blit(s.page, is.bars)
		return again
	}
	is.next = now.Add(again)
	if again > 0 {
		s.lay(s.page)
	} else if was {
		s.lift(s.page)
	}
	return again
}

// dismiss takes the island away at once, for going to sleep.
func (s *screen) dismiss() {
	s.isle.alive, s.isle.held, s.isle.until = false, false, time.Time{}
	s.isle.mu.Lock()
	s.isle.in = nil // it would be old news after a rest
	s.isle.mu.Unlock()
	s.lift(0)
	s.lift(1)
}

// inSocket says whether something is in the round headphone socket, by NextUI's note of it.
func inSocket(b []byte) bool {
	return len(b) >= 29*4 && binary.LittleEndian.Uint32(b) == 11 && binary.LittleEndian.Uint32(b[27*4:]) != 0
}
