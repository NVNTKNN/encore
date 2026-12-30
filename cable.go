package main

import (
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Earphones on the USB-C port: their buttons, and their volume.

const (
	earKey   = 0xffe                  // an event type of our own: the middle button, pressed code times
	clickGap = 400 * time.Millisecond // this long after the last press, the presses are counted
	earsWait = 5 * time.Minute        // how long a resting Brick waits for play after such a press
)

var (
	cardLine  = regexp.MustCompile(`\bcard (\d+)`)
	eventName = regexp.MustCompile(`\bevent\d+`)
	keyBits   = regexp.MustCompile(`(?m)^B: KEY=(.*)$`)
	mixerName = regexp.MustCompile(`^'(.*)',(\d+)`)
)

// cable is the number of the USB sound card in use, or "".
func cable() string { return cardIn(sink()) }

func cardIn(s string) string {
	if m := cardLine.FindStringSubmatch(s); m != nil && !address.MatchString(s) {
		return m[1]
	}
	return ""
}

// device names the sound card for a sink. The Brick's "default" is card 1 whenever there is one,
// and with earphones in at power-on that is its own speaker.
func device(sink string) string {
	if card := cardIn(sink); card != "" {
		return "plughw:" + card
	}
	return "default"
}

// cableButtons finds the USB device with a play button in /proc/bus/input/devices.
func cableButtons(devices string) string {
	for _, d := range strings.Split(devices, "\n\n") {
		m := keyBits.FindStringSubmatch(d)
		if m == nil || !strings.Contains(d, "Bus=0003") {
			continue
		}
		words := strings.Fields(m[1]) // 64 keys each, the last word first
		if len(words) < 3 {
			continue
		}
		if w, _ := strconv.ParseUint(words[len(words)-3], 16, 64); w>>(164-128)&1 != 0 {
			return "/dev/input/" + eventName.FindString(d)
		}
	}
	return ""
}

// musicControl finds the volume of the music in amixer's list. NextUI sets the first one
// with the right name, which on Apple's EarPods is how loud you hear your own microphone.
func musicControl(list string) string {
	for _, c := range strings.Split(list, "Simple mixer control ")[1:] {
		if strings.Contains(c, " pvolume") && strings.Contains(c, "Playback channels: Front Left - Front Right") {
			if m := mixerName.FindStringSubmatch(c); m != nil {
				return m[1] + "," + m[2]
			}
		}
	}
	return ""
}

// watchCable looks after the earphones for as long as they are plugged in.
func watchCable(ch chan<- event) {
	for ; ; time.Sleep(time.Second) {
		if card := cable(); card != "" {
			useCable(card, ch)
		}
	}
}

func useCable(card string, ch chan<- event) {
	gone := make(chan bool)
	if f, err := os.Open(cableButtons(readStr("/proc/bus/input/devices"))); err == nil {
		defer f.Close()
		keys := make(chan event)
		go func() {
			readFrom(f, keys)
			close(keys)
		}()
		go func() {
			defer close(gone)
			out, err := os.OpenFile("/dev/input/event0", os.O_WRONLY, 0)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return
			}
			defer out.Close()
			cableKeys(keys, ch, func(code uint16, val int32) {
				b := make([]byte, 48) // the key, then "that is all"
				binary.LittleEndian.PutUint16(b[16:], 1)
				binary.LittleEndian.PutUint16(b[18:], code)
				binary.LittleEndian.PutUint32(b[20:], uint32(val))
				out.Write(b)
			})
		}()
	}
	list, _ := exec.Command("amixer", "-c", card, "scontents").Output()
	control := musicControl(string(list))
	fmt.Fprintf(os.Stderr, "cable: card %s, volume %q\n", card, control)
	pressed := make(chan event, 64)
	if f, err := os.Open("/dev/input/event0"); err == nil {
		defer f.Close()
		go readFrom(f, pressed)
	}
	var until time.Time // look often until then: NextUI is changing the volume
	for was := -1; cable() == card; {
		if v, top := level(isleVolume); v != was && control != "" {
			was = v
			sound := "unmute"
			if v == 0 {
				sound = "mute"
			}
			exec.Command("amixer", "-q", "-c", card, "-M", "sset", control, fmt.Sprintf("%d%%", v*100/top), sound).Run()
		}
		wait := time.Second
		if time.Now().Before(until) {
			wait = 100 * time.Millisecond
		}
		select {
		case <-gone:
			return
		case e := <-pressed:
			if e.typ == 1 && e.val != 0 { // held, it goes on changing
				until = time.Now().Add(10 * time.Second)
			} else if e.typ == 1 {
				until = time.Now().Add(500 * time.Millisecond)
			}
		case <-time.After(wait):
		}
	}
}

// cableKeys passes volume keys on as the Brick's own, and counts presses of the middle button.
func cableKeys(keys <-chan event, ch chan<- event, volume func(code uint16, val int32)) {
	var held uint16
	var presses uint16
	var counted <-chan time.Time
	for {
		select {
		case e, ok := <-keys:
			switch {
			case !ok:
				if held != 0 { // unplugged with the button down
					volume(held, 0)
				}
				return
			case e.typ == 1 && (e.code == 114 || e.code == 115):
				held = 0
				if e.val != 0 {
					held = e.code
				}
				volume(e.code, e.val)
			case e.typ == 1 && e.code == 164 && e.val == 1:
				presses++
				counted = time.After(clickGap)
			}
		case <-counted:
			ch <- event{typ: earKey, code: presses}
			presses, counted = 0, nil
		}
	}
}
