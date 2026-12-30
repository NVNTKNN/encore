package main

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"math/rand"
	"slices"

	"golang.org/x/image/vector"
)

// The order songs play in: L2 turns shuffle on and off, R2 goes round the kinds of loop.

const (
	loopOff = iota
	loopAll // the album, or whatever else is playing, starts again
	loopOne // the same song again
)

// load puts songs on without starting them.
func (p *player) load(q []track, at int, pos float64) {
	p.set(func() { p.put(q, at); p.pos = pos })
}

// put is for use with the lock held.
func (p *player) put(q []track, at int) {
	p.order, p.queue, p.at, p.pos = q, q, at, 0
	if p.shuffle {
		p.mix()
	}
}

// mix leaves the song that is on where it is and puts the others after it in any order.
func (p *player) mix() {
	if len(p.order) == 0 {
		return
	}
	q := slices.Clone(p.queue) // the queue may be an album's own list
	q[0], q[p.at] = q[p.at], q[0]
	rand.Shuffle(len(q)-1, func(i, j int) { q[i+1], q[j+1] = q[j+1], q[i+1] })
	p.queue, p.at = q, 0
}

// playAll plays every song there is, mixed.
func (p *player) playAll(q []track) {
	p.set(func() {
		p.shuffle, p.playing = true, true
		p.put(q, rand.Intn(len(q)))
	})
}

// toggleShuffle changes what comes next; the song that is on just goes on.
func (p *player) toggleShuffle() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.shuffle = !p.shuffle; p.shuffle {
		p.mix()
	} else if len(p.queue) > 0 {
		at := indexOf(p.order, p.queue[p.at].path)
		p.queue, p.at = p.order, max(0, at)
	}
}

func (p *player) nextLoop() {
	p.mu.Lock()
	p.loop = (p.loop + 1) % 3
	p.mu.Unlock()
}

func (p *player) modes() (shuffle bool, loop int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.shuffle, p.loop
}

// over moves on after a song has ended by itself, with the lock held. played says whether it made
// any sound: one that cannot be read must not go round for ever. It says no when all is done.
func (p *player) over(played bool) bool {
	p.pos = 0
	p.sounded = p.sounded || played
	if p.loop == loopOne && played {
		return true
	}
	if p.at++; p.at < len(p.queue) {
		return true
	}
	p.at = 0
	again := p.loop == loopAll && p.sounded
	p.sounded = false
	return again
}

// the order as it is kept on the card
func (p *player) keep() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	all := len(p.order) > 0 && len(p.order) != len(p.order[0].album.tracks)
	return fmt.Sprintf("shuffle %t, loop %d, all songs %t", p.shuffle, p.loop, all)
}

func (p *player) recall(s string) (all bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	fmt.Sscanf(s, "shuffle %t, loop %d, all songs %t", &p.shuffle, &p.loop, &all)
	p.loop = max(loopOff, min(p.loop, loopOne))
	return
}

func everySong(as []*album) (q []track) {
	for _, a := range as {
		q = append(q, a.tracks...)
	}
	return
}

func shuffleNote(on bool) note {
	n := note{kind: islePhones, title: "Shuffle off", line: "Songs in order", icon: shuffleIcon}
	if on {
		n.title, n.line = "Shuffle on", "Songs in any order"
	}
	return n
}

func loopNote(loop int) note {
	n := note{kind: islePhones, icon: loopIcon(loop)}
	n.title = [...]string{"Loop off", "Loop all", "Loop this song"}[loop]
	n.line = [...]string{"Stops after the last song", "Starts again after the last", "Plays it again and again"}[loop]
	return n
}

// ---- the two signs, 28 wide and 20 high, around x and y ----

type stroke [][2]float32

// strokes draws lines as thick as a pen; heads are arrow points, each at x, y and pointing right or left.
func strokes(img *image.RGBA, x, y int, c color.RGBA, lines []stroke, heads [][3]float32) {
	const pen = 1.4 // half as thick
	shape(img, image.Rect(x-14, y-10, x+14, y+10), c, c, func(z *vector.Rasterizer) {
		quad := func(ps ...[2]float32) {
			z.MoveTo(ps[0][0], ps[0][1])
			for _, p := range ps[1:] {
				z.LineTo(p[0], p[1])
			}
			z.ClosePath()
		}
		for _, l := range lines {
			for i := range l[1:] {
				a, b := l[i], l[i+1]
				dx, dy := b[0]-a[0], b[1]-a[1]
				n := pen / float32(math.Hypot(float64(dx), float64(dy)))
				dx, dy = dx*n, dy*n
				quad([2]float32{a[0] - dx + dy, a[1] - dy - dx}, [2]float32{b[0] + dx + dy, b[1] + dy - dx},
					[2]float32{b[0] + dx - dy, b[1] + dy + dx}, [2]float32{a[0] - dx - dy, a[1] - dy + dx})
			}
		}
		for _, h := range heads {
			d := h[2] // 1 to the right, -1 to the left
			quad([2]float32{h[0], h[1]}, [2]float32{h[0] - 6*d, h[1] + 4*d}, [2]float32{h[0] - 6*d, h[1] - 4*d})
		}
	})
}

func shuffleIcon(img *image.RGBA, x, y int, c color.RGBA) {
	strokes(img, x, y, c, []stroke{
		{{2, 5}, {7, 5}, {16, 15}, {21, 15}},
		{{2, 15}, {7, 15}, {9.5, 12.2}}, {{13.5, 7.8}, {16, 5}, {21, 5}},
	}, [][3]float32{{27, 5, 1}, {27, 15, 1}})
}

func loopIcon(loop int) func(*image.RGBA, int, int, color.RGBA) {
	return func(img *image.RGBA, x, y int, c color.RGBA) {
		lines := []stroke{{{2, 9}, {2, 6}, {4, 4}, {19, 4}}, {{26, 11}, {26, 14}, {24, 16}, {9, 16}}}
		if loop == loopOne {
			lines = append(lines, stroke{{12.9, 8.4}, {14.6, 7.8}, {14.6, 12.4}})
		}
		strokes(img, x, y, c, lines, [][3]float32{{25, 4, 1}, {3, 16, -1}})
	}
}
