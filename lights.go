package main

import (
	"fmt"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

// The coloured lights: eight in the bar on top, one in each F key and two in each trigger.
// Music mode shows how loud the song is, in the colour of its album. Games mode is terminal green.

var ledDir = "/sys/class/led_anim"

const (
	ledBar  = 8  // the first eight, from left to right
	ledAll  = 14 // then F2, F1 and the triggers
	ledFull = 30 // brightness of the driver, which goes to 60
	ledRest = 0.10
)

type glow struct { // what the lights should show
	on, meter bool
	c         color.RGBA
}

type loud struct { // how loud the song is at one moment, 0 to 1
	at        time.Time
	all, bass float64
}

type lights struct {
	mu    sync.Mutex
	want  glow
	ready bool // the driver takes our pictures
	shown string
	heard []loud
	sweep time.Time // when the last sweep began
	wake  chan bool
	peak  [2]float64 // the loudest of late, all and bass
	low   float64
	cur   loud
	files [2]int // the picture and its switch, kept open because opening costs more than writing
}

func newLights() *lights {
	l := &lights{wake: make(chan bool, 1)}
	go l.run()
	return l
}

func led(name, v string) { os.WriteFile(filepath.Join(ledDir, name), []byte(v), 0o644) }

func (l *lights) poke() {
	select {
	case l.wake <- true:
	default:
	}
}

// set may be called often; it does nothing when nothing changes.
func (l *lights) set(g glow) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if g == l.want {
		return
	}
	if !g.on {
		l.want = g
		l.dark()
		return
	}
	if !l.want.on || g.c != l.want.c {
		l.sweep = time.Now()
	}
	l.want = g
	l.poke()
}

// blip sends a light along the bar.
func (l *lights) blip() {
	l.mu.Lock()
	l.sweep = time.Now()
	l.mu.Unlock()
	l.poke()
}

func ledScale(n int) {
	for _, z := range []string{"", "_lr", "_f1f2"} {
		led("max_scale"+z, fmt.Sprint(n))
	}
}

func (l *lights) dark() {
	ledScale(0)
	l.ready, l.shown = false, ""
}

// hand leaves the lights in one dim colour, without us, for the game that starts now; or off.
func (l *lights) hand(g glow) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.want = glow{}
	l.dark()
	led("effect_enable", "1")
	if !g.on {
		return
	}
	for _, z := range []string{"m", "lr", "f1", "f2"} {
		led("effect_cycles_"+z, "-1")
		led("effect_duration_"+z, "1000")
		led("effect_rgb_hex_"+z, fmt.Sprintf("%02X%02X%02X ", g.c.R, g.c.G, g.c.B))
		led("effect_"+z, "4") // steady
	}
	ledScale(6)
}

func (l *lights) run() {
	for {
		l.mu.Lock()
		more := l.step(time.Now())
		l.mu.Unlock()
		if more {
			time.Sleep(60 * time.Millisecond)
			continue
		}
		<-l.wake
	}
}

// step shows this moment and says whether something is moving.
func (l *lights) step(now time.Time) bool {
	if !l.want.on {
		return false
	}
	if !l.ready {
		l.ready = true
		for _, z := range []string{"m", "lr", "f1", "f2"} {
			led("effect_"+z, "0")
		}
		ledScale(ledFull)
	}
	is := loud{all: l.cur.all * 0.77, bass: l.cur.bass * 0.62} // up at once, down slowly
	for len(l.heard) > 0 && !l.heard[0].at.After(now) {
		is.all, is.bass = max(is.all, l.heard[0].all), max(is.bass, l.heard[0].bass)
		l.heard = l.heard[1:]
	}
	if !l.want.meter {
		is, l.heard = loud{}, nil
	}
	l.cur = is
	var on [ledAll]float64
	for i := range on {
		on[i] = ledRest
	}
	if l.want.meter {
		for i := range ledBar / 2 { // from the middle outwards
			v := max(0, min(is.all*ledBar/2-float64(i), 1))
			on[ledBar/2+i] = max(ledRest/2, v*v)
			on[ledBar/2-1-i] = on[ledBar/2+i]
		}
		for i := ledBar + 2; i < ledAll; i++ {
			on[i] = max(ledRest/2, is.bass*is.bass, is.all*is.all*0.35) // the beat, or a glow without one
		}
	}
	const pace = 40 * time.Millisecond
	at := float64(now.Sub(l.sweep)) / float64(pace)
	moving := at < ledBar+4
	if moving {
		for i := range ledBar {
			if d := at - float64(i); d >= 0 && d < 4 {
				on[i] = max(on[i], 1-d/4)
			}
		}
	}
	var b strings.Builder
	for _, v := range on {
		fmt.Fprintf(&b, "%02X%02X%02X ", int(float64(l.want.c.R)*v), int(float64(l.want.c.G)*v), int(float64(l.want.c.B)*v))
	}
	if s := b.String(); s != l.shown {
		l.shown = s
		if l.files[0] == 0 {
			for i, name := range []string{"frame_hex", "effect_enable"} {
				l.files[i], _ = syscall.Open(filepath.Join(ledDir, name), syscall.O_WRONLY|syscall.O_CREAT|syscall.O_CLOEXEC, 0o644)
			}
		}
		syscall.Pwrite(l.files[0], []byte(s), 0)
		syscall.Pwrite(l.files[1], []byte("1"), 0) // the driver shows a picture when this goes off again
		syscall.Pwrite(l.files[1], []byte("0"), 0)
	}
	return moving || l.want.meter
}

// hear takes the sound on its way to aplay: 16 bits, two channels. It is heard after wait.
func (l *lights) hear(pcm []byte, wait time.Duration) {
	const parts, skip = 2, 16 // every fourth sample will do
	now := time.Now()
	size := len(pcm) / parts / skip * skip
	if size == 0 {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.want.on || !l.want.meter {
		return
	}
	for p := range parts {
		sum, deep := 0.0, 0.0
		for i := p * size; i < (p+1)*size; i += skip {
			v := float64(int16(uint16(pcm[i])|uint16(pcm[i+1])<<8)) / 32768
			l.low += (v - l.low) * 0.07 // about 140 Hz and below
			sum += v * v
			deep += l.low * l.low
		}
		n := float64(size / skip)
		is := loud{at: now.Add(wait + time.Duration(p)*50*time.Millisecond)}
		for i, v := range []float64{sum / n, deep / n} { // against the loudest of the last seconds
			l.peak[i] = max(l.peak[i]*0.992, v, 1e-5)
			v = max(0, (math.Sqrt(v/l.peak[i])-0.25)/0.75)
			if i == 0 {
				is.all = v
			} else {
				is.bass = v
			}
		}
		l.heard = append(l.heard, is)
	}
}

var ledGreen = color.RGBA{0, 255, 60, 255}

// lamp is the colour of an album for the lights, which need it strong.
func (p plastic) lamp() color.RGBA {
	if p.sat < 0.1 {
		return color.RGBA{255, 225, 190, 255} // no colour: a warm white
	}
	return plastic{hue: p.hue, sat: 1}.shade(0.5)
}
