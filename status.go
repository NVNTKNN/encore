package main

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"strconv"
	"time"

	"golang.org/x/image/font"
	"golang.org/x/image/vector"
)

// The corner of every screen: Bluetooth and the battery.

const (
	blueOff  = iota
	blueOn   // on, with nothing connected
	blueUsed // headphones are connected
)

type status struct {
	pct      int
	charging bool
	blue     int
}

func (s status) low() bool { return s.pct <= 15 && !s.charging }

var (
	seen           status
	batAt, blueAt  time.Time
	previewStatus  *status // for -shot
	blueController = "/sys/class/bluetooth/hci0"
)

// statusNow may be called for every picture: it only looks again after a while.
func statusNow() status {
	if previewStatus != nil {
		return *previewStatus
	}
	if time.Since(batAt) > 5*time.Second {
		batAt = time.Now()
		seen.pct, seen.charging = battery()
	}
	if time.Since(blueAt) > time.Second {
		blueAt = time.Now()
		seen.blue = blueOff
		if exists(blueController) {
			seen.blue = blueOn
			if address.MatchString(sink()) {
				seen.blue = blueUsed
			}
		}
	}
	return seen
}

func battery() (pct int, charging bool) {
	m, _ := filepath.Glob("/sys/class/power_supply/*/capacity")
	for _, f := range m {
		pct, _ = strconv.Atoi(readStr(f))
		st := readStr(filepath.Join(filepath.Dir(f), "status"))
		charging = st == "Charging" || st == "Full"
	}
	return
}

// line draws a bent line through points measured from the middle x, y.
func line(img *image.RGBA, x, y int, thick float64, c color.RGBA, pts ...[2]float64) {
	const half = 20
	shape(img, image.Rect(x-half, y-half, x+half, y+half), c, c, func(z *vector.Rasterizer) {
		for i := 1; i < len(pts); i++ {
			a, b := pts[i-1], pts[i]
			dx, dy := b[0]-a[0], b[1]-a[1]
			n := thick / 2 / math.Hypot(dx, dy)
			dx, dy = dx*n, dy*n
			at := func(px, py float64) (float32, float32) { return float32(half + px), float32(half + py) }
			z.MoveTo(at(a[0]-dx-dy, a[1]-dy+dx))
			z.LineTo(at(b[0]+dx-dy, b[1]+dy+dx))
			z.LineTo(at(b[0]+dx+dy, b[1]+dy-dx))
			z.LineTo(at(a[0]-dx+dy, a[1]-dy-dx))
			z.ClosePath()
		}
	})
}

func blueRune(img *image.RGBA, x, y int, size float64, c color.RGBA) {
	h, w := size/2, size*0.27
	line(img, x, y, size/9, c, [2]float64{-w, -h / 2}, [2]float64{w, h / 2}, [2]float64{0, h}, [2]float64{0, -h}, [2]float64{w, -h / 2}, [2]float64{-w, h / 2})
}

func boltIcon(img *image.RGBA, x, y int, c color.RGBA) {
	r := image.Rect(x-6, y-9, x+6, y+9)
	shape(img, r, c, c, func(z *vector.Rasterizer) {
		z.MoveTo(8, 0)
		z.LineTo(0, 10.5)
		z.LineTo(5, 10.5)
		z.LineTo(4, 18)
		z.LineTo(12, 7.5)
		z.LineTo(7, 7.5)
		z.ClosePath()
	})
}

func part(img *image.RGBA, r image.Rectangle) *image.RGBA { return img.SubImage(r).(*image.RGBA) }

// softStatus is a glossy battery that fills up behind its number, with Bluetooth beside it.
// quiet is for Bluetooth with nothing connected.
func softStatus(img *image.RGBA, st status, quiet color.RGBA) {
	const right, mid = W - 40, 48
	wide := 62
	if st.charging {
		wide = 78
	}
	body := image.Rect(right-4-wide, mid-16, right-4, mid+16)
	rim := color.RGBA{70, 104, 138, 255}
	rounded(img, image.Rect(right-3, mid-6, right+1, mid+6), 2, rim, rim)
	rounded(img, body, 10, rim, rim)
	rounded(img, body.Inset(2), 8, color.RGBA{252, 254, 255, 255}, color.RGBA{218, 232, 243, 255})

	// light enough for the dark number to be read wherever the filling ends
	top, low := color.RGBA{158, 216, 252, 255}, color.RGBA{86, 174, 238, 255}
	if st.charging {
		top, low = color.RGBA{168, 234, 158, 255}, color.RGBA{98, 202, 104, 255}
	} else if st.low() {
		top, low = color.RGBA{255, 160, 150, 255}, color.RGBA{242, 98, 86, 255}
	}
	in := body.Inset(3)
	full := part(img, image.Rect(0, 0, in.Min.X+max(5, in.Dx()*min(st.pct, 100)/100), barH))
	rounded(full, in, 7, top, low)
	shine := in.Inset(1)
	shine.Max.Y = mid
	shape(full, shine, glass(150), glass(40), corners(shine.Dx(), shine.Dy(), 6, 0))

	n := fmt.Sprint(st.pct)
	f := soft(aquaSmall)
	x := (in.Min.X+in.Max.X)/2 - width(f, n)/2
	if st.charging {
		x -= 8
		boltIcon(img, x+width(f, n)+9, mid, ink)
	}
	text(img, f, ink, x, mid+8, n)

	x = body.Min.X - 28
	switch st.blue {
	case blueUsed:
		gel(img, image.Rect(x-12, mid-16, x+12, mid+16), 12)
		blueRune(img, x, mid, 20, white)
	case blueOn:
		blueRune(img, x, mid, 22, quiet)
	}
}

// greenStatus is the same for the terminal look: five blocks, and Bluetooth in reverse when in use.
func greenStatus(img *image.RGBA, st status, f font.Face) {
	const right, mid, block = W - margin, 50, 10
	on, off := green, color.RGBA{16, 64, 32, 255}
	if st.low() {
		on = red
	}
	body := image.Rect(right-5-(5*block+4*3+10), mid-13, right-5, mid+13)
	fill := func(r image.Rectangle, c color.RGBA) {
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X; x++ {
				img.SetRGBA(x, y, c)
			}
		}
	}
	fill(body, on)
	fill(body.Inset(2), black)
	fill(image.Rect(right-5, mid-5, right, mid+5), on)
	for i := range 5 {
		c := off
		if st.pct > i*20 {
			c = on
		}
		x := body.Min.X + 5 + i*(block+3)
		fill(image.Rect(x, body.Min.Y+5, x+block, body.Max.Y-5), c)
	}
	n := fmt.Sprintf("%d%%", st.pct)
	x := body.Min.X - 12 - width(f, n)
	text(img, f, on, x, mid+8, n)
	if st.charging {
		x -= 14
		boltIcon(img, x, mid, bright)
		x -= 6
	}
	x -= 24
	switch st.blue {
	case blueUsed:
		fill(image.Rect(x-11, mid-15, x+11, mid+15), green)
		blueRune(img, x, mid, 20, black)
	case blueOn:
		blueRune(img, x, mid, 22, dim)
	}
}
