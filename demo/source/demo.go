package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
	"unsafe"
)

const fps = 60

var (
	demoStart time.Time
	demoMusic bool
	pressed   []map[string]any
	sound     = make([]byte, bytesPerSec*120)
	soundAt   int
)

func at() float64 { return time.Since(demoStart).Seconds() }

func demoScreen() *screen {
	return &screen{fd: ^uintptr(0), pages: [2][]uint32{make([]uint32, W*H), make([]uint32, W*H)}}
}

func demoHear(pcm []byte, wait time.Duration) {
	t := int((at()+wait.Seconds())*48000) * 4
	if t > soundAt+bytesPerSec/5 || t < soundAt-bytesPerSec/2 {
		soundAt = t
	}
	copy(sound[min(soundAt, len(sound)):], pcm)
	soundAt += len(pcm)
}

func record(scr *screen, stop chan bool, done *sync.WaitGroup) {
	defer done.Done()
	c := exec.Command("ffmpeg", "-loglevel", "error", "-y", "-f", "rawvideo", "-pix_fmt", "bgra", "-s", fmt.Sprintf("%dx%d", W, H), "-r", fmt.Sprint(fps), "-i", "-",
		"-c:v", "libx264", "-preset", "ultrafast", "-qp", "0", "-pix_fmt", "yuv444p", "out/screen.mkv")
	c.Stderr = os.Stderr
	in, _ := c.StdinPipe()
	c.Start()
	w := bufio.NewWriterSize(in, 8<<20)
	leds, _ := os.Create("out/leds.txt")
	late, still := 0, make([]uint32, W*H)
	for n := 0; ; n++ {
		due := demoStart.Add(time.Duration(n) * time.Second / fps)
		if d := time.Until(due); d > 0 {
			time.Sleep(d)
		} else if d < -20*time.Millisecond {
			late++
		}
		copy(still, scr.pages[scr.page])
		p := still
		w.Write(unsafe.Slice((*byte)(unsafe.Pointer(&p[0])), W*H*4))
		fmt.Fprintln(leds, strings.TrimSpace(readStr("led/frame_hex")), readStr("led/max_scale"))
		select {
		case <-stop:
			w.Flush()
			in.Close()
			c.Wait()
			leds.Close()
			fmt.Fprintln(os.Stderr, "frames", n+1, "late", late)
			return
		default:
		}
	}
}

func demo(scr *screen, ch chan event) {
	demoStart = time.Now()
	stop, done := make(chan bool), &sync.WaitGroup{}
	done.Add(1)
	go record(scr, stop, done)
	note := func(k string, down bool) { pressed = append(pressed, map[string]any{"t": at(), "key": k, "down": down}) }
	codes := map[string]uint16{"A": 305, "B": 304, "X": 308, "Y": 307, "START": 315, "SELECT": 314}
	pads := map[string][2]int32{"LEFT": {16, -1}, "RIGHT": {16, 1}, "UP": {17, -1}, "DOWN": {17, 1}, "L2": {2, 255}, "R2": {5, 255}}
	b, _ := os.ReadFile("script.txt")
	for _, l := range strings.Split(string(b), "\n") {
		f := strings.Fields(l)
		if len(f) < 2 || f[0] == "#" {
			continue
		}
		var wait, hold float64
		fmt.Sscan(f[0], &wait)
		hold = 0.13
		if len(f) > 2 {
			fmt.Sscan(f[2], &hold)
		}
		time.Sleep(time.Duration(wait * float64(time.Second)))
		k := f[1]
		switch {
		case k == "MUSIC" || k == "GAMES":
			demoMusic = k == "MUSIC"
			note(k, true)
			time.Sleep(120 * time.Millisecond)
			v := int32(0)
			if demoMusic {
				v = 1
			}
			ch <- event{5, 1, v}
		case k == "END":
			stop <- true
			done.Wait()
			os.WriteFile("out/app.pcm", sound[:int(at()*48000)*4], 0o644)
			b, _ := json.Marshal(pressed)
			os.WriteFile("out/keys.json", b, 0o644)
			os.Exit(0)
		case codes[k] != 0:
			note(k, true)
			ch <- event{1, codes[k], 1}
			time.Sleep(time.Duration(hold * float64(time.Second)))
			ch <- event{1, codes[k], 0}
			note(k, false)
		default:
			p := pads[k]
			note(k, true)
			ch <- event{3, uint16(p[0]), p[1]}
			time.Sleep(time.Duration(hold * float64(time.Second)))
			ch <- event{3, uint16(p[0]), 0}
			note(k, false)
		}
	}
}

// pour stands in for aplay: it takes the sound as fast as it would be heard.
func pour(r io.Reader) {
	b := make([]byte, bytesPerSec/50)
	next := time.Now()
	for {
		if _, err := io.ReadFull(r, b); err != nil {
			return
		}
		next = next.Add(20 * time.Millisecond)
		time.Sleep(time.Until(next))
	}
}
