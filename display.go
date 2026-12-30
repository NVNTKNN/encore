package main

import (
	"image"
	"image/color"
	"image/draw"
	"time"

	"golang.org/x/image/vector"
)

// The rest of the tape deck's front: the glowing display and the five keys.

var (
	display  = image.Rect(122, 466, 902, 596)
	progress = image.Rect(122, 546, 902, 594) // the part of it that changes every second
	glowOn   = color.RGBA{132, 240, 255, 255}
	glowDim  = color.RGBA{66, 158, 178, 255}
	glowOff  = color.RGBA{22, 48, 58, 255}
	engraved = color.RGBA{44, 54, 66, 255} // on the metal
)

// shine lets do draw light on black, and adds that to the glass inside r, with a soft glow.
func shine(img *image.RGBA, r image.Rectangle, do func(*image.RGBA)) {
	layer := image.NewRGBA(r)
	draw.Draw(layer, r, image.Black, image.Point{}, draw.Src)
	do(layer)
	w, h := r.Dx(), r.Dy()
	haze, next := make([]int, w*h), make([]int, w*h)
	for i := range haze {
		if p := layer.Pix[i*4 : i*4+4 : i*4+4]; p[1] > 100 { // what is off does not glow
			haze[i] = int(p[1])
		}
	}
	const reach = 5
	smear := func(from, to []int, n, step, lines, stride int) { // a moving average along each line
		for l := range lines {
			sum := 0
			for i := -reach; i < n; i++ {
				if i+reach < n {
					sum += from[l*stride+(i+reach)*step]
				}
				if i-reach-1 >= 0 {
					sum -= from[l*stride+(i-reach-1)*step]
				}
				if i >= 0 {
					to[l*stride+i*step] = sum / (2*reach + 1)
				}
			}
		}
	}
	for range 2 {
		smear(haze, next, w, 1, h, w)
		smear(next, haze, h, w, w, 1)
	}
	for y := range h {
		row := img.Pix[img.PixOffset(r.Min.X, r.Min.Y+y):]
		lit := layer.Pix[y*layer.Stride:]
		for x := range w {
			p, q, v := row[x*4:x*4+4:x*4+4], lit[x*4:x*4+4:x*4+4], haze[y*w+x]
			p[0] = uint8(min(255, int(p[0])+int(q[0])+v/9))
			p[1] = uint8(min(255, int(p[1])+int(q[1])+v/3))
			p[2] = uint8(min(255, int(p[2])+int(q[2])+v*2/5))
		}
	}
}

// digits writes a time in seven-segment figures, from x to the right, and says where it ends.
func digits(img *image.RGBA, x, y int, s string, c color.RGBA) int {
	const w, h, t = 15, 26, 4
	lit := [...]string{"abcdef", "bc", "abged", "abgcd", "fgbc", "afgcd", "afgedc", "abc", "abcdefg", "abcdfg"}
	bar := func(x0, y0, x1, y1 float32) { // with pointed ends, along its longer side
		r := image.Rect(x, y, x+w+1, y+h+1)
		shape(img, r, c, c, func(z *vector.Rasterizer) {
			const e = t / 2
			if x1-x0 > y1-y0 {
				z.MoveTo(x0, y0+e)
				z.LineTo(x0+e, y0)
				z.LineTo(x1-e, y0)
				z.LineTo(x1, y0+e)
				z.LineTo(x1-e, y1)
				z.LineTo(x0+e, y1)
			} else {
				z.MoveTo(x0+e, y0)
				z.LineTo(x1, y0+e)
				z.LineTo(x1, y1-e)
				z.LineTo(x0+e, y1)
				z.LineTo(x0, y1-e)
				z.LineTo(x0, y0+e)
			}
			z.ClosePath()
		})
	}
	for _, d := range s {
		if d < '0' || d > '9' {
			rounded(img, image.Rect(x, y+7, x+4, y+11), 2, c, c)
			rounded(img, image.Rect(x, y+16, x+4, y+20), 2, c, c)
			x += 10
			continue
		}
		for _, p := range lit[d-'0'] {
			switch p {
			case 'a':
				bar(1, 0, w-1, t)
			case 'b':
				bar(w-t, 1, w, h/2)
			case 'c':
				bar(w-t, h/2, w, h-1)
			case 'd':
				bar(1, h-t, w-1, h)
			case 'e':
				bar(0, h/2, t, h-1)
			case 'f':
				bar(0, 1, t, h/2)
			case 'g':
				bar(1, h/2-t/2, w-1, h/2+t/2)
			}
		}
		x += w + 5
	}
	return x - 5
}

func digitsWidth(s string) int {
	n := -5
	for _, d := range s {
		if d == ':' {
			n += 10
		} else {
			n += 20
		}
	}
	return n
}

const showL, showR = 146, 880 // the words on the display

// drawDisplay writes everything that stays during a song.
func (j *jukebox) drawDisplay(img *image.RGBA, st status) {
	t, _, _, _ := j.p.now()
	shine(img, display, func(img *image.RGBA) {
		x := showR
		// the battery: five cells
		body := image.Rect(x-50, 482, x-4, 504)
		c := glowOn
		if st.low() {
			c = color.RGBA{255, 120, 90, 255}
		}
		rounded(img, image.Rect(x-3, 488, x, 498), 1, c, c)
		draw.Draw(img, body, image.NewUniform(c), image.Point{}, draw.Src)
		draw.Draw(img, body.Inset(2), image.Black, image.Point{}, draw.Src)
		for i := range 5 {
			on := glowOff
			if st.pct > i*20 {
				on = c
			}
			cell := image.Rect(body.Min.X+4+i*8, body.Min.Y+4, body.Min.X+10+i*8, body.Max.Y-4)
			draw.Draw(img, cell, image.NewUniform(on), image.Point{}, draw.Src)
		}
		x = body.Min.X - 16
		if st.charging {
			boltIcon(img, x-4, 493, c)
			x -= 28
		}
		if st.blue != blueOff {
			on := glowDim
			if st.blue == blueUsed {
				on = glowOn
			}
			blueRune(img, x-4, 493, 22, on)
			x -= 28
		}
		text(img, soft(aquaTitle), glowOn, showL, 506, clip(aquaTitle, t.title, x-showL-10))
		text(img, soft(aquaSmall), glowDim, showL, 537, clip(aquaSmall, t.album.artist+"  ·  "+t.album.title, showR-showL-160))
		shuffle, loop := j.p.modes()
		sign := func(x int, key string, icon func(*image.RGBA, int, int, color.RGBA), on bool) {
			c := glowOff
			if on {
				c = glowOn
			}
			icon(img, x-14, 529, c)
			text(img, soft(18), glowDim, x-34-softWidth(18, key), 536, key)
		}
		if t.ep == nil {
			sign(showR, "R2", loopIcon(loop), loop != loopOff)
			sign(showR-76, "L2", shuffleIcon, shuffle)
		}
		if t.secs > 0 {
			long := clock(t.secs)
			digits(img, showR-digitsWidth(long), 556, long, glowDim)
		}
	})
}

// drawProgress draws the time, and the line when another block of it lights up or all is wanted.
func (j *jukebox) drawProgress(all bool) {
	const cells, from = 58, 252
	t, pos, _, _ := j.p.now()
	put := func(x0, x1 int, do func(*image.RGBA)) {
		img := image.NewRGBA(image.Rect(x0, progress.Min.Y, x1, progress.Max.Y))
		draw.Draw(img, img.Rect, j.tapeStill, img.Rect.Min, draw.Src)
		shine(img, img.Rect, do)
		for y := img.Rect.Min.Y; y < img.Rect.Max.Y; y++ {
			row := img.Pix[img.PixOffset(x0, y):]
			for x := range x1 - x0 {
				j.still[y*W+x0+x] = bgra(int(row[x*4]), int(row[x*4+1]), int(row[x*4+2]))
			}
		}
	}
	put(progress.Min.X, from-1, func(img *image.RGBA) { digits(img, showL, 556, clock(pos), glowOn) })
	lit := 0
	if t.secs > 0 {
		lit = min(1+int(pos/t.secs*cells), cells)
	}
	if lit == j.lit && !all {
		return
	}
	j.lit = lit
	put(from-1, 780, func(img *image.RGBA) {
		for i := range cells {
			c := glowOff
			if i < lit {
				c = glowOn
			}
			draw.Draw(img, image.Rect(from+i*9, 560, from+i*9+6, 578), image.NewUniform(c), image.Point{}, draw.Src)
		}
	})
}

// ---- the keys: they go down while their button is held, and Play stays down while music plays ----

const (
	keyRow   = 630 // their top
	keyShown = 180 * time.Millisecond
)

var keyEdges = [...]int{0, 278, 434, 590, 747, W}

// keyPad brings the keys on still up to date and says whether one moved.
func (j *jukebox) keyPad(now time.Time, all bool) bool {
	_, _, playing, _ := j.p.now()
	down := [5]bool{now.Before(j.pushed[0]), j.wind.dir < 0, playing, j.wind.dir > 0, now.Before(j.pushed[1])}
	moved := false
	for i := range down {
		if down[i] == j.keys[i] && !all {
			continue
		}
		from, top := j.deck.plate, 0
		if down[i] {
			from, top = j.deck.down, H-j.deck.down.Rect.Dy()
		}
		for y := keyRow; y < H; y++ {
			row := from.Pix[(y-top)*from.Stride:]
			for x := keyEdges[i]; x < keyEdges[i+1]; x++ {
				j.still[y*W+x] = bgra(int(row[x*4]), int(row[x*4+1]), int(row[x*4+2]))
			}
		}
		moved = true
	}
	j.keys = down
	return moved
}

// push shows the key for the previous or the next song going down.
func (j *jukebox) push(dir int) {
	j.pushed[(dir+1)/2] = time.Now().Add(keyShown)
}
