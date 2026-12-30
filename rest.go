package main

import (
	"fmt"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/image/draw"
)

// Resting: a dim clock that is redrawn once a minute, or no light at all, while the processor
// runs slowly. The music goes on.

const (
	restWoken = iota
	restSleep // there is nothing left to stay awake for
	restPowerOff
)

const (
	dimLight  = 8         // of 255; NextUI's lowest brightness but one
	slowSpeed = "816000"  // kHz; plenty for sound
	clockOnly = time.Hour // how long a clock asked for from the menu stays without a charger
)

var (
	resting  atomic.Bool    // background work can wait
	lighting sync.WaitGroup // the light is still coming back up
)

type lamp struct{ f *os.File }

func (l lamp) call(req uintptr, v uint64) uint64 {
	arg := [4]uint64{0, v}
	n, _, _ := syscall.Syscall(syscall.SYS_IOCTL, l.f.Fd(), req, uintptr(unsafe.Pointer(&arg)))
	return uint64(n)
}
func (l lamp) get() uint64  { return l.call(0x103, 0) }
func (l lamp) set(v uint64) { l.call(0x102, v) }

func (l lamp) fade(from, to uint64) {
	const steps = 14
	for i := 1; i <= steps; i++ {
		l.set(uint64(int(from) + (int(to)-int(from))*i/steps))
		time.Sleep(16 * time.Millisecond)
	}
}

// slowDown limits the processor and gives back the way to undo it. launch.sh undoes it too.
func slowDown() func() {
	f := "/sys/devices/system/cpu/cpufreq/policy0/scaling_max_freq"
	was := readStr(f)
	os.WriteFile(f, []byte(slowSpeed), 0o644)
	return func() { os.WriteFile(f, []byte(was), 0o644) }
}

func powered() bool {
	_, charging := battery()
	return charging || onComputer()
}

type nap struct {
	scr    *screen
	songs  *player
	ch     <-chan event
	soft   bool              // the look of music mode
	song   func() nowSong    // asked only when a song is loaded
	dark   bool              // no light
	chosen bool              // a clock from the menu
	free   func()            // lets the headphones go
	ears   func(presses int) // the earphones' middle button
}

// run rests until a button is pressed or there is no reason to stay awake. The light comes back
// by itself on waking; for going to sleep, the caller calls relight once the screen is black.
func (n *nap) run() (why int, relight func()) {
	f, err := os.OpenFile("/dev/disp", os.O_RDWR, 0)
	if err != nil {
		return restSleep, func() {}
	}
	lighting.Wait()
	l := lamp{f}
	light := l.get()
	fmt.Fprintln(os.Stderr, "resting, light was", light, "dark:", n.dark)
	relight = func() { l.set(light); f.Close() }
	resting.Store(true)
	defer resting.Store(false)
	defer slowDown()()
	if n.dark {
		l.set(0)
	} else {
		n.face()
		l.fade(light, min(light, dimLight))
	}
	if why = n.wait(l); why == restWoken {
		lighting.Add(1)
		go func() { // once the screen has something else on it
			defer lighting.Done()
			time.Sleep(90 * time.Millisecond)
			l.fade(min(light, dimLight), light)
			f.Close()
		}()
	}
	return
}

func (n *nap) face() string {
	now, st := time.Now(), statusNow()
	var s *nowSong
	path := ""
	if t, _, playing, _ := n.songs.now(); playing && n.soft {
		is := n.song()
		s, path = &is, t.path
	}
	key := fmt.Sprint(now.Format("15:04"), st, path)
	n.scr.show(clockFace(now, st, n.soft, s))
	return key
}

func (n *nap) wait(l lamp) int {
	var power time.Time // when the power button went down
	var eared time.Time // when the earphones' button was pressed
	quiet, freed := time.Now(), time.Time{}
	if n.chosen {
		freed = quiet
	}
	shown := ""
	for {
		now := time.Now()
		t, _, playing, _ := n.songs.now()
		getting := pods.busy()
		if playing || getting {
			quiet, freed = now, now
		}
		switch {
		case !power.IsZero() && now.Sub(power) >= time.Second:
			return restPowerOff
		case playing, getting:
		case now.Sub(eared) < earsWait: // paused there, so it may go on from there
		case n.dark:
			return restSleep
		case !powered() && !(n.chosen && now.Sub(quiet) < clockOnly):
			return restSleep
		case now.Sub(freed) >= idleSleep:
			freed = now
			n.free()
		}
		if !n.dark {
			path := ""
			if playing && n.soft {
				path = t.path
			}
			if fmt.Sprint(now.Format("15:04"), statusNow(), path) != shown {
				shown = n.face()
			}
		}
		d := min(10*time.Second, now.Truncate(time.Minute).Add(time.Minute+20*time.Millisecond).Sub(now))
		if playing {
			d = min(d, 4*time.Second) // the next song
		}
		if !power.IsZero() {
			d = min(d, power.Add(time.Second).Sub(now))
		}
		timer := time.NewTimer(d)
		select {
		case <-timer.C:
		case e := <-n.ch:
			timer.Stop()
			switch {
			case e.typ == earKey:
				eared = time.Now()
				n.ears(int(e.code))
			case e.typ == wakeUp: // headphones came or went
				blueAt = time.Time{}
			case e.typ == 1 && e.code == 116 && !n.dark:
				if e.val == 1 {
					power = time.Now()
				} else if e.val == 0 && !power.IsZero() {
					if !playing && !getting {
						return restSleep
					}
					power, n.dark = time.Time{}, true
					l.set(0)
				}
			case e.typ == 1 && (e.code == 114 || e.code == 115): // volume works without waking
			case e.typ == 1 && e.val == 1, e.typ == 5 && e.code == 1,
				e.typ == 3 && (e.code == 16 || e.code == 17) && e.val != 0,
				e.typ == 3 && (e.code == 2 || e.code == 5) && e.val > 127:
				return restWoken
			}
		}
	}
}

// clockText follows NextUI's choice of 12 or 24 hours.
func clockText(now time.Time) string {
	if strings.Contains("\n"+readStr(filepath.Join(root, ".userdata/shared/minuisettings.txt")), "\nclock24h=1") {
		return now.Format("15:04")
	}
	return now.Format("3:04")
}

func clockFace(now time.Time, st status, softLook bool, s *nowSong) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, W, H))
	hour, day := clockText(now), now.Format("Monday, 2 January")
	if !softLook {
		draw.Draw(img, img.Rect, image.NewUniform(black), image.Point{}, draw.Src)
		header(img, "encore:~$ ", "clock", "", st)
		text(img, face(240), green, (W-measure(240, hour))/2, 440, hour)
		text(img, face(body), dim, (W-measure(body, day))/2, 530, day)
		scanlines(img)
		return img
	}
	draw.Draw(img, img.Rect, image.NewUniform(color.RGBA{0, 0, 0, 255}), image.Point{}, draw.Src)
	quiet := color.RGBA{160, 184, 206, 255}
	softStatus(img, st, quiet)
	y := 440
	if s != nil {
		y = 380
	}
	centred(img, 260, white, W/2, y, hour)
	centred(img, 34, quiet, W/2, y+84, day)
	if s == nil {
		return img
	}
	const side, gap = 96, 24 // the song, as one centred group
	title, artist := clip(30, s.title, 560), clip(aquaBody, s.album.artist, 560)
	wide := side + gap + max(softWidth(30, title), softWidth(aquaBody, artist))
	x := (W - wide) / 2
	at := image.Rect(x, 584, x+side, 584+side)
	small := image.NewRGBA(image.Rect(0, 0, side, side))
	draw.CatmullRom.Scale(small, small.Rect, s.cover, s.cover.Rect, draw.Src, nil)
	draw.DrawMask(img, at, small, image.Point{}, cut(side, side, corners(side, side, 18, 18)), image.Point{}, draw.Over)
	text(img, soft(30), white, at.Max.X+gap, 624, title)
	text(img, soft(aquaBody), quiet, at.Max.X+gap, 662, artist)
	return img
}
