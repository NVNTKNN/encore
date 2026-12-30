package main

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"math/rand"
	"slices"
	"time"

	"golang.org/x/image/vector"
)

// The order songs play in: L2 turns shuffle on and off, R2 goes round the kinds of loop.

const (
	loopOff = iota
	loopAll // the album, or whatever else is playing, starts again
	loopOne // the same song again
)

// load puts songs on without starting them. An episode knows by itself where to go on.
func (p *player) load(q []track, at int, pos float64) {
	p.set(func() {
		if p.put(q, at); q[at].ep == nil {
			p.pos = pos
		}
	})
}

// put is for use with the lock held.
func (p *player) put(q []track, at int) {
	p.order, p.queue, p.at = q, q, at
	p.pos = p.from()
	if p.shuffle {
		p.mix()
	}
}

// mix leaves the song that is on where it is and puts the others after it in any order.
func (p *player) mix() {
	if len(p.order) == 0 || p.order[0].ep != nil { // episodes have an order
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
	if e := p.queue[p.at].ep; e != nil {
		return played && p.nextEpisode(e)
	}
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

// ---- episodes: each one goes on where it was left ----

// from is where the one that is up now begins, with the lock held.
func (p *player) from() float64 {
	p.noted = 0
	if len(p.queue) == 0 || p.queue[p.at].ep == nil {
		return 0
	}
	pods.mu.Lock()
	defer pods.mu.Unlock()
	if e := p.queue[p.at].ep; !e.Done {
		p.noted = e.Pos
	}
	return p.noted
}

// mark notes how far the episode that is on has got, if it moved, with the lock held.
func (p *player) mark() {
	if len(p.queue) == 0 || p.queue[p.at].ep == nil {
		return
	}
	pods.mu.Lock()
	defer pods.mu.Unlock()
	e, pos := p.queue[p.at].ep, max(p.pos, 0)
	if math.Abs(pos-p.noted) < 1 || e.Done && pos < 10 {
		return
	}
	e.Pos, e.Done, e.At, p.noted = pos, false, time.Now().Unix(), pos
	pods.dirty = true
}

// catchUp goes to where the episode was heard to elsewhere while it was paused here, with the lock held.
func (p *player) catchUp() {
	if len(p.queue) == 0 || p.queue[p.at].ep == nil {
		return
	}
	pods.mu.Lock()
	defer pods.mu.Unlock()
	if e := p.queue[p.at].ep; !e.Done && math.Abs(e.Pos-p.noted) >= 1 {
		p.pos, p.noted = e.Pos, e.Pos
	}
}

func (p *player) note() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.mark()
}

// episode is the one that is on, or nil.
func (p *player) episode() *episode {
	t, _, _, _ := p.now()
	return t.ep
}

// nextEpisode goes from one that was heard to the end to the next that was not.
func (p *player) nextEpisode(e *episode) bool {
	pods.mu.Lock()
	e.Pos, e.Done, e.At = 0, true, time.Now().Unix()
	pods.changed()
	at := slices.IndexFunc(p.queue[p.at+1:], func(t track) bool { return !t.ep.Done })
	pods.mu.Unlock()
	if at >= 0 {
		p.at += 1 + at
	}
	p.pos = p.from()
	return at >= 0
}

// the order as it is kept on the card
func (p *player) keep() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	all := len(p.order) > 0 && p.order[0].ep == nil && len(p.order) != len(p.order[0].album.tracks)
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
