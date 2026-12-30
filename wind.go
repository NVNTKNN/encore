package main

import "time"

// ---- Left and Right while a song is on: a tap jumps, two taps change the song, holding winds the tape ----

const (
	tapJump  = 5                      // seconds
	twoTaps  = 350 * time.Millisecond // from one press to the next
	holdTime = 300 * time.Millisecond
)

type winder struct {
	dir         int // the side that is held, or 0
	since, last time.Time
	winding     bool
	tapDir      int // the press before
	tapAt       time.Time
}

func (j *jukebox) press(dir int, now time.Time) {
	w := &j.wind
	if w.dir != 0 {
		j.lift()
	}
	if w.tapDir == dir && now.Sub(w.tapAt) < twoTaps {
		w.tapDir = 0
		j.another(dir)
		return
	}
	w.dir, w.since, w.tapDir, w.tapAt = dir, now, dir, now
}

// lift is the end of a press: a short one is a tap.
func (j *jukebox) lift() {
	w := &j.wind
	if w.winding {
		j.p.unwind()
		w.tapDir = 0
	} else if w.dir != 0 {
		j.p.seek(float64(w.dir) * tapJump)
	}
	w.dir, w.winding = 0, false
}

// held moves the tape on while the button is down. It says whether it is.
func (j *jukebox) held(key int, now time.Time) bool {
	w := &j.wind
	if w.dir == 0 {
		return false
	}
	if key != map[int]int{-1: keyLeft, 1: keyRight}[w.dir] {
		j.lift()
		return false
	}
	long := now.Sub(w.since) - holdTime
	if long < 0 {
		return true
	}
	if !w.winding {
		w.winding, w.last = true, now
		j.p.rewind()
	}
	speed := min(12+14*long.Seconds(), 60) // seconds of the song per second
	j.p.move(float64(w.dir) * speed * min(now.Sub(w.last), 100*time.Millisecond).Seconds())
	w.last = now
	return true
}

// another goes to the next or the previous song.
func (j *jukebox) another(dir int) {
	j.push(dir)
	j.p.step(dir)
}
