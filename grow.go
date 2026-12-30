package main

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"time"
)

// The island grows into the cassette, and shrinks back when the cassette screen closes.

// melt goes from a to b as t goes from 0 to 256.
func melt(a, b, t uint32) uint32 {
	n := 256 - t
	return 0xff000000 | ((a&0xff00ff)*n+(b&0xff00ff)*t)>>8&0xff00ff | ((a&0xff00)*n+(b&0xff00)*t)>>8&0xff00
}

func rgb(c color.RGBA) uint32 { return bgra(int(c.R), int(c.G), int(c.B)) }

// ease is 0 before from, 1 after to, and smooth in between; it is given in 256ths.
func ease(p, from, to float64) uint32 {
	t := max(0, min((p-from)/(to-from), 1))
	return uint32(256 * t * t * (3 - 2*t))
}

type growth struct {
	small, tape, sky []uint32 // the screen with the island, the cassette screen, and one with no words on it
	base             uint32   // the colour of the island
	face             []uint32 // the island's own picture, isleFace in size; nil if there was none
	w, h, y          float64  // the island
}

const faceW, faceH = 480, 76 // the island at rest

// frame draws the moment p, from 0 (island) to 1 (cassette).
func (g *growth) frame(page []uint32, p float64) {
	at := func(a, b float64) float64 { return a + (b-a)*p }
	w, h, top := at(g.w, float64(shell.Dx())), at(g.h, float64(shell.Dy())), at(g.y, float64(shell.Min.Y))
	left := W/2 - w/2
	reach, power := bend(32, min(w, h)/2) // the island's corner becomes the cassette's
	reach, power = at(reach, shellRad), at(power, 2)
	// the old words are gone before the new ones come
	leave, arrive, shut := ease(p, 0, 0.4), ease(p, 0.4, 0.85), ease(p, 0.93, 1)
	cassette, words := ease(p, 0.15, 0.7), 256-ease(p, 0, 0.35)
	step := int(float64(shell.Dx()) / w * 65536)
	const empty = 0xff1a232c // the deck until the cassette is in it

	parallel(H, func(from, to int) {
		for y := from; y < to; y++ {
			row, small, tape, sky := page[y*W:(y+1)*W], g.small[y*W:(y+1)*W], g.tape[y*W:(y+1)*W], g.sky[y*W:(y+1)*W]
			pocketL, pocketR := 0, 0 // where the cassette will be on this line
			if d := min(y-shell.Min.Y, shell.Max.Y-1-y); d >= 0 {
				in := 0
				if h := float64(shellRad - d); h > 0 {
					in = shellRad - int(math.Sqrt(max(0, shellRad*shellRad-h*h)))
				}
				pocketL, pocketR = shell.Min.X+in, shell.Max.X-in
			}
			back := func(a, b int) {
				for x := a; x < b; x++ {
					was, to := small[x], tape[x]
					if x >= pocketL && x < pocketR {
						to = melt(empty, to, shut)
					}
					switch {
					case was == to && y < barH && x > W*3/4: // the battery holds still
						row[x] = to
					case arrive == 0:
						row[x] = melt(was, sky[x], leave)
					default:
						row[x] = melt(sky[x], to, arrive)
					}
				}
			}
			mid := float64(y) + 0.5
			if mid <= top || mid >= top+h {
				back(0, W)
				continue
			}
			in := 0.0 // how far the corner cuts into this line
			if d := min(mid-top, top+h-mid); d < reach {
				in = reach * (1 - math.Pow(1-math.Pow(1-d/reach, power), 1/power))
			}
			l, r := left+in, left+w-in
			x0, x1 := max(0, int(l)), min(W, int(math.Ceil(r)))
			back(0, x0)
			back(x1, W)
			line := g.tape[min(shell.Max.Y-1, shell.Min.Y+int((mid-top)*float64(shell.Dx())/w))*W:]
			sx := int((float64(x0)+0.5-left)*float64(step)) + shell.Min.X<<16
			faceY := y - int(math.Round(top))
			for x := x0; x < x1; x, sx = x+1, sx+step {
				c := g.base
				if fx := x - (W-faceW)/2; words > 0 && g.face != nil && fx >= 0 && fx < faceW && faceY >= 0 && faceY < faceH {
					c = melt(g.base, g.face[faceY*faceW+fx], words)
				}
				c = melt(c, line[max(shell.Min.X, min(sx>>16, shell.Max.X-1))], cassette)
				if x == x0 || x == x1-1 { // smooth edges
					cover := min(1, float64(x+1)-l, r-float64(x))
					back(x, x+1)
					c = melt(row[x], c, uint32(256*max(0, cover)))
				}
				row[x] = c
			}
		}
	})
}

// wordless is the backdrop with an empty bar.
func wordless(back *image.RGBA) *image.RGBA {
	img := image.NewRGBA(back.Rect)
	copy(img.Pix, back.Pix)
	barGlass(img.SubImage(image.Rect(0, 0, W, barH)).(*image.RGBA))
	return img
}

// settle puts the island at rest without any movement.
func (is *island) settle(now time.Time) {
	is.alive, is.kind, is.held, is.until = true, isleSong, false, time.Time{}
	is.w, is.h, is.y = spring{at: faceW}, spring{at: faceH}, spring{at: 12}
	is.at, is.since, is.next = now, now.Add(-time.Second), time.Time{}
}

// portrait is the resting island on its own.
func (is *island) portrait() []uint32 {
	img := image.NewRGBA(isleBox)
	is.draw(img)
	face := make([]uint32, faceW*faceH)
	for y := range faceH {
		for x := range faceW {
			p := img.Pix[img.PixOffset((W-faceW)/2+x, 12+y):]
			face[y*faceW+x] = 0xff000000 | uint32(p[0])<<16 | uint32(p[1])<<8 | uint32(p[2])
		}
	}
	return face
}

// copyTo gives the picture on the screen without the island.
func (s *screen) copyTo(dst []uint32) {
	copy(dst, s.pages[s.page])
	if s.over[s.page] {
		s.each(func(y, at, n int) { copy(dst[at:at+isleBox.Dx()], s.under[s.page][n:]) })
	}
}

// grow plays the change to or from the cassette screen, which j has already prepared.
func (j *jukebox) grow(scr *screen) {
	began, frames := time.Now(), 0
	g, is, open := j.g, scr.isle, j.view == viewTape
	from, to := g.small, g.tape
	if !open {
		from, to = to, from
	}
	scr.copyTo(from) // without the island, which stays on the screen until the first step
	j.draw(to)

	if open && is.alive { // from wherever the island is now
		g.w, g.h, g.y = is.w.at, is.h.at, is.y.at
	} else if open {
		g.w, g.h, g.y = 110, 30, -36
	}
	g.face = nil
	if !open || is.alive && is.kind == isleSong {
		if !open {
			g.w, g.h, g.y = faceW, faceH, 12
		}
		is.soft = true
		is.settle(time.Now())
		g.face = is.portrait()
	}
	is.alive = false
	is.wear(is.song())
	g.base = rgb(between(is.look.top, is.look.low, 0.5))

	p, end := spring{at: 0}, 1.0
	if !open {
		p, end = spring{at: 1}, 0
	}
	ready := time.Now()
	for last := ready; math.Abs(p.at-end) > 0.002 || math.Abs(p.speed) > 0.05; {
		now := time.Now()
		for dt := min(now.Sub(last).Seconds(), 0.04); dt > 0; dt -= 0.004 {
			p.step(end, min(dt, 0.004))
		}
		last = now
		page := scr.hidden()
		g.frame(scr.pages[page], max(p.at, 0))
		scr.version[page] = 0
		scr.reveal(page)
		frames++
	}
	if !open {
		is.settle(time.Now())
	}
	fmt.Fprintf(os.Stderr, "grow: ready in %v, %d frames in %v\n", ready.Sub(began), frames, time.Since(ready))
}
