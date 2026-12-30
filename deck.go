package main

import (
	"embed"
	"fmt"
	"image"
	"image/png"
	"math"
	"strings"
	"time"
)

// The now-playing screen is the front of a tape deck. Blender drew it (see deck/scene.py): the front, and 30 pictures from the closed
// door to the cassette being gone, played there and back when the song changes. In each picture
// red, green and blue are its own light, and alpha is how much of the cassette shows through.

//go:embed deck/*.png deck/poses.txt
var deckFiles embed.FS

const (
	deckSteps = 30
	swapTime  = 1200 * time.Millisecond
)

var zone = image.Rect(150, 0, 874, 470) // what the pictures cover

type deck struct {
	plate *image.RGBA // the whole front, with the words on the metal
	down  *image.RGBA // its lower part with all keys pressed
	pics  [deckSteps]*image.NRGBA
	poses [deckSteps][4][2]float64 // the corners of the cassette, clockwise from the top left
	ready chan struct{}
}

func newDeck() *deck {
	d := &deck{ready: make(chan struct{})}
	b, _ := deckFiles.ReadFile("deck/poses.txt")
	from := strings.NewReader(string(b))
	for n := range d.poses {
		for c := range d.poses[n] {
			fmt.Fscan(from, &d.poses[n][c][0], &d.poses[n][c][1])
		}
	}
	d.load(0)
	d.plate, d.down = picture("plate"), picture("keys")
	for i, s := range []string{"UP", "LEFT", "START", "RIGHT", "DOWN"} { // the buttons on the Brick
		centred(d.plate, 18, engraved, (2*201+i*310)/2, 626, s)
	}
	go func() {
		parallel(deckSteps-1, func(from, to int) {
			for n := from; n < to; n++ {
				d.load(n + 1)
			}
		})
		close(d.ready)
	}()
	return d
}

func picture(name string) *image.RGBA {
	f, _ := deckFiles.Open("deck/" + name + ".png")
	img, _ := png.Decode(f)
	return img.(*image.RGBA)
}

func (d *deck) load(n int) {
	f, _ := deckFiles.Open(fmt.Sprintf("deck/%02d.png", n))
	img, _ := png.Decode(f)
	d.pics[n] = img.(*image.NRGBA)
}

// veiled is a point of the cassette as seen through the deck.
func veiled(c uint32, p []uint8) uint32 {
	m := uint32(p[3])
	m += m >> 7
	return 0xff000000 + (c&0xff00ff)*m>>8&0xff00ff + (c&0xff00)*m>>8&0xff00 + uint32(p[0])<<16 + uint32(p[1])<<8 + uint32(p[2])
}

// draw puts picture n on a page, with the cassette that lies at shell in tape.
func (d *deck) draw(page, tape []uint32, n int) {
	pic, c := d.pics[n], &d.poses[n]
	wide0, wide1 := c[1][0]-c[0][0], c[2][0]-c[3][0]
	const one = 1 << 16
	parallel(zone.Dy(), func(a, b int) {
		for i := a; i < b; i++ {
			y := zone.Min.Y + i
			row, from := page[y*W+zone.Min.X:y*W+zone.Max.X], pic.Pix[i*pic.Stride:]
			// The deck only tilts towards us, so a line of the screen is a line of the cassette.
			s := (float64(y) + 0.5 - c[0][1]) / (c[3][1] - c[0][1])
			wide := max(wide0+(wide1-wide0)*s, 1)
			v := float64(shell.Dy())*s*wide1/wide - 0.5
			step := float64(shell.Dx()) / wide
			u := (float64(zone.Min.X) + 0.5 - c[0][0] - (c[3][0]-c[0][0])*s) * step
			sx, dx := int((u-0.5)*one), int(step*one)
			v = max(0, min(v, float64(shell.Dy()-1)))
			line := int(v)
			ty := uint32((v - float64(line)) * 256)
			top := tape[(shell.Min.Y+line)*W+shell.Min.X:][:shell.Dx()]
			low := top
			if line < shell.Dy()-1 {
				low = tape[(shell.Min.Y+line+1)*W+shell.Min.X:][:shell.Dx()]
			}
			for x := range row {
				p := from[x*4 : x*4+4 : x*4+4]
				if p[3] == 0 {
					row[x] = 0xff000000 | uint32(p[0])<<16 | uint32(p[1])<<8 | uint32(p[2])
					sx += dx
					continue
				}
				at := max(0, min(sx, (shell.Dx()-1)*one-1))
				k, tx := at>>16, uint32(at>>8&255)
				c := melt(top[k], top[k+1], tx)
				if ty > 0 {
					c = melt(c, melt(low[k], low[k+1], tx), ty)
				}
				row[x] = veiled(c, p)
				sx += dx
			}
		}
	})
}

// ---- another song: the door opens, one cassette goes and the next comes ----

type swap struct {
	from, to []uint32 // the cassettes
	still    []uint32 // the screen around the door
	start    time.Time
	frames   int
}

func (s *swap) at(now time.Time) float64 { return float64(now.Sub(s.start)) / float64(swapTime) }

// frame draws the moment p, from 0 to 1.
func (s *swap) frame(page []uint32, d *deck, p float64) {
	for y := zone.Min.Y; y < zone.Max.Y; y++ {
		copy(page[y*W:y*W+zone.Min.X], s.still[y*W:])
		copy(page[y*W+zone.Max.X:(y+1)*W], s.still[y*W+zone.Max.X:])
	}
	copy(page[zone.Max.Y*W:], s.still[zone.Max.Y*W:])
	tape := s.from
	if p > 0.5 {
		tape = s.to
	}
	d.draw(page, tape, int(math.Round((1-math.Abs(2*p-1))*(deckSteps-1))))
}

// eject starts changing the cassette. What is on the screen now becomes the one that leaves.
func (j *jukebox) eject(now time.Time) {
	p := 0.0
	if j.swap != nil {
		if p = 1 - j.swap.at(now); p > 0.5 { // the old one is still leaving: only the next is another
			return
		}
		p = max(p, 0) // the one that was coming in turns round
	}
	j.reel(j.tapeOn, j.done)
	j.tapeOn, j.tapeOff = j.tapeOff, j.tapeOn
	j.swap = &swap{start: now.Add(-time.Duration(p * float64(swapTime)))}
}

// reel draws the window of a cassette that is not behind the door.
func (j *jukebox) reel(tape []uint32, done float64) {
	if j.tape == nil {
		j.tape = newTape()
	}
	j.tape.veil = nil
	j.tape.frame(tape, tape, done, j.count, true)
	j.tape.veil = j.deck.pics[0]
}
