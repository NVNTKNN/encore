package main

import (
	"bytes"
	_ "embed"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"math"
	"os"
	"time"
)

// The Brick shows logo/bootlogo.bmp while it starts. The first screen after that comes out of the
// little screen in the picture. logo/make.py draws it.

//go:embed logo/logo.png
var logoPNG []byte

const bootedFile = "/tmp/pick_booted" // gone after every start of the Brick

var (
	logoScreen = image.Rect(316, 76, 708, 370)  // the little screen, 4:3 as the real one
	logoCursor = image.Rect(562, 276, 600, 340) // with its glow
)

func bootLogo() []uint32 {
	img := image.NewRGBA(image.Rect(0, 0, W, H))
	if pic, err := png.Decode(bytes.NewReader(logoPNG)); err == nil {
		draw.Draw(img, img.Rect, pic, image.Point{}, draw.Src)
	}
	fr := make([]uint32, W*H)
	pack(img, fr)
	return fr
}

// dive draws the moment p, from 0 (the logo) to 1 (the first screen).
func dive(page, logo, first []uint32, p float64) {
	if p >= 1 {
		copy(page, first)
		return
	}
	full := float64(W) / float64(logoScreen.Dx())
	zoom := math.Pow(full, p)
	// the point that stays where it is
	cx, cy := float64(logoScreen.Min.X)*full/(full-1), float64(logoScreen.Min.Y)*full/(full-1)
	seen := ease(p, 0.05, 0.6)
	step := int(65536 / zoom)
	parallel(H, func(from, to int) {
		for y := from; y < to; y++ {
			row := page[y*W : (y+1)*W]
			fy := (float64(y)+0.5-cy)/zoom + cy
			line := logo[max(0, min(int(fy), H-1))*W:][:W]
			inside := fy >= float64(logoScreen.Min.Y) && fy < float64(logoScreen.Max.Y)
			var pic []uint32
			if inside {
				pic = first[min(int((fy-float64(logoScreen.Min.Y))*full), H-1)*W:][:W]
			}
			sx := int(((0.5-cx)/zoom + cx) * 65536)
			for x := range row {
				c := line[max(0, min(sx>>16, W-1))]
				if in := sx - logoScreen.Min.X<<16; inside && in >= 0 && in < logoScreen.Dx()<<16 {
					c = melt(c, pic[min(in*W/logoScreen.Dx()>>16, W-1)], seen)
				}
				row[x] = c
				sx += step
			}
		}
	})
}

// hideCursor fills its place from the lines above and below, which have the same stripes.
func hideCursor(page, logo []uint32) {
	r := logoCursor
	for y := r.Min.Y; y < r.Max.Y; y++ {
		above, below := logo[(r.Min.Y-4+y%4)*W:], logo[(r.Max.Y+y%4)*W:]
		for x := r.Min.X; x < r.Max.X; x++ {
			page[y*W+x] = melt(above[x], below[x], uint32(256*(y-r.Min.Y)/r.Dy()))
		}
	}
}

// boot keeps the logo up, its cursor blinking, until ready has made the first screen, and dives in.
func (s *screen) boot(ready func() []uint32) {
	logo, began := bootLogo(), time.Now()
	put := func(draw func(page []uint32)) {
		page := s.hidden()
		draw(s.pages[page])
		s.version[page] = 0
		s.reveal(page)
	}
	done := make(chan []uint32, 1)
	go func() { done <- ready() }()
	var first []uint32
	for on := false; first == nil; on = !on {
		select {
		case first = <-done:
		case <-time.After(350 * time.Millisecond):
			put(func(page []uint32) {
				copy(page, logo)
				if !on {
					hideCursor(page, logo)
				}
			})
		}
	}
	const long = 650 * time.Millisecond
	start, frames := time.Now(), 0
	for p := 0.0; p < 1; frames++ {
		t := min(float64(time.Since(start))/float64(long), 1)
		p = t * t * (3 - 2*t)
		put(func(page []uint32) { dive(page, logo, first, p) })
	}
	fmt.Fprintf(os.Stderr, "boot: first screen in %v, %d frames in %v\n", start.Sub(began), frames, time.Since(start))
}
