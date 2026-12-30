package main

import (
	"encoding/binary"
	"fmt"
	"image"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// ---- the library: Music/<artist>/<album (year)>/<NN - track>.flac or .mp3, cover.bmp ----

type track struct {
	path, title string
	disc, num   int
	secs        float64
	album       *album
	ep          *episode // when it is one
}

type album struct {
	dir, title, artist, year string
	tracks                   []track
	show                     *show // when it is one
	tip                      *tip  // or a show to try
	pic                      *image.RGBA
	art                      *photo
}

var (
	yearAtEnd  = regexp.MustCompile(`\((\d{4})\)$`)
	remastered = regexp.MustCompile(`(?i)\s*([\(\[][^)\]]*remaster[^)\]]*[\)\]]|- remaster.*$)`)
	trackNum   = regexp.MustCompile(`^(?:(\d+)-)?(\d+) - `)
)

func loadAlbums() (out []*album) {
	dirs, _ := filepath.Glob(filepath.Join(root, "Music/*/*"))
	for _, d := range dirs {
		name := filepath.Base(d)
		a := &album{dir: d, artist: filepath.Base(filepath.Dir(d))}
		if m := yearAtEnd.FindStringSubmatch(name); m != nil {
			a.year = m[1]
		}
		a.title = strings.TrimSpace(brackets.ReplaceAllString(name, ""))
		files, _ := os.ReadDir(d)
		for _, f := range files {
			ext := strings.ToLower(filepath.Ext(f.Name()))
			if (ext == ".flac" || ext == ".mp3") && !strings.HasPrefix(f.Name(), ".") {
				a.tracks = append(a.tracks, track{path: filepath.Join(d, f.Name()), album: a})
			}
		}
		if len(a.tracks) > 0 {
			out = append(out, a)
		}
	}
	var wg sync.WaitGroup
	slots := make(chan bool, 8)
	for _, a := range out {
		for i := range a.tracks {
			wg.Add(1)
			go func() {
				defer wg.Done()
				slots <- true
				a.tracks[i].read()
				<-slots
			}()
		}
	}
	wg.Wait()
	for _, a := range out {
		sort.SliceStable(a.tracks, func(i, j int) bool {
			x, y := a.tracks[i], a.tracks[j]
			return x.disc < y.disc || x.disc == y.disc && x.num < y.num
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].artist < out[j].artist || out[i].artist == out[j].artist && out[i].year < out[j].year
	})
	return
}

// read fills in title, number and length, from the file name and then from the tags.
func (t *track) read() {
	name := strings.TrimSuffix(filepath.Base(t.path), filepath.Ext(t.path))
	if m := trackNum.FindStringSubmatch(name); m != nil {
		t.disc, _ = strconv.Atoi(m[1])
		t.num, _ = strconv.Atoi(m[2])
		name = name[len(m[0]):]
	}
	t.title = name
	if strings.HasSuffix(strings.ToLower(t.path), ".flac") {
		t.readFlac()
	} else if b, err := exec.Command("ffprobe", "-v", "error", "-show_entries", "format=duration", "-of", "csv=p=0", t.path).Output(); err == nil {
		t.secs, _ = strconv.ParseFloat(strings.TrimSpace(string(b)), 64)
	}
	if s := remastered.ReplaceAllString(t.title, ""); s != "" {
		t.title = s
	}
}

func (t *track) readFlac() {
	f, err := os.Open(t.path)
	if err != nil {
		return
	}
	defer f.Close()
	h := make([]byte, 4)
	if _, err := io.ReadFull(f, h); err != nil || string(h) != "fLaC" {
		return
	}
	for {
		if _, err := io.ReadFull(f, h); err != nil {
			return
		}
		size := int(h[1])<<16 | int(h[2])<<8 | int(h[3])
		switch h[0] & 127 {
		case 0, 4:
			b := make([]byte, size)
			if _, err := io.ReadFull(f, b); err != nil {
				return
			}
			if h[0]&127 == 4 {
				t.comments(b)
			} else if size >= 18 {
				rate := int(b[10])<<12 | int(b[11])<<4 | int(b[12])>>4
				total := int64(b[13]&15)<<32 | int64(binary.BigEndian.Uint32(b[14:]))
				if rate > 0 {
					t.secs = float64(total) / float64(rate)
				}
			}
		default:
			f.Seek(int64(size), io.SeekCurrent)
		}
		if h[0]&128 != 0 {
			return
		}
	}
}

func (t *track) comments(b []byte) {
	next := func() string {
		if len(b) < 4 {
			b = nil
			return ""
		}
		n := int(binary.LittleEndian.Uint32(b))
		if n > len(b)-4 {
			b = nil
			return ""
		}
		s := string(b[4 : 4+n])
		b = b[4+n:]
		return s
	}
	next() // who made the file
	if len(b) < 4 {
		return
	}
	b = b[4:]
	for len(b) > 0 {
		k, v, _ := strings.Cut(next(), "=")
		n, _ := strconv.Atoi(strings.SplitN(v, "/", 2)[0])
		switch strings.ToUpper(k) {
		case "TITLE":
			if v != "" {
				t.title = v
			}
		case "TRACKNUMBER":
			t.num = n
		case "DISCNUMBER":
			t.disc = n
		}
	}
}

// ---- playing: ffmpeg decodes, aplay plays, and this passes the sound between them ----

const bytesPerSec = 48000 * 4

type player struct {
	mu      sync.Mutex
	queue   []track
	order   []track // the queue before it was mixed
	shuffle bool
	loop    int
	sounded bool // something could be played since the queue began
	at      int
	pos     float64
	noted   float64 // the place in an episode that was last written down
	playing bool
	winding bool // a button is held: silent while pos moves
	run     int  // goes up whenever the running stream should stop
	procs   []*os.Process
	heard   func(pcm []byte, wait time.Duration) // gets the sound, and how long until it is heard
	ready   func() bool                          // asked before sound starts; may take a while
}

// now is a safe copy of what is on.
func (p *player) now() (t track, pos float64, playing, loaded bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.queue) == 0 {
		return
	}
	return p.queue[p.at], max(p.pos, 0), p.playing, true
}

// set changes what is playing. do runs with the lock held.
func (p *player) set(do func()) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.mark()
	do()
	p.run++
	for _, pr := range p.procs {
		pr.Kill()
	}
	p.procs = nil
	if p.playing && !p.winding && len(p.queue) > 0 {
		go p.stream(p.run)
	}
}

func (p *player) play(q []track, at int) {
	p.set(func() { p.put(q, at); p.playing = true })
}

func (p *player) toggle() {
	p.set(func() {
		if !p.playing {
			p.catchUp()
		}
		p.playing = !p.playing && len(p.queue) > 0
	})
}
func (p *player) stop() { p.set(func() { p.playing = false }) }

func (p *player) skip(by int) {
	p.set(func() {
		if by < 0 && p.pos > 3 { // like any CD player: first press restarts the song
			p.pos = 0
			return
		}
		if at, n := p.at+by, len(p.queue); at >= 0 && at < n {
			p.at = at
		} else if p.loop == loopAll && n > 0 {
			p.at = (at + n) % n
		}
		p.pos = p.from()
	})
}

func (p *player) seek(by float64) {
	p.set(func() { p.shift(by) })
}

func (p *player) shift(by float64) {
	if len(p.queue) > 0 {
		p.pos = max(0, p.pos+by)
		if secs := p.queue[p.at].secs; secs > 0 { // 0 when the length is not known
			p.pos = max(0, min(p.pos, secs-1))
		}
	}
}

// rewind starts winding, in either direction; move winds; unwind lets the music go on from there.
func (p *player) rewind() { p.set(func() { p.winding = true }) }
func (p *player) unwind() { p.set(func() { p.winding = false }) }
func (p *player) move(by float64) {
	p.mu.Lock()
	p.shift(by)
	p.mu.Unlock()
}

// step goes to the next song, round to the first after the last, or to the one before.
func (p *player) step(dir int) {
	p.set(func() {
		if n := len(p.queue); n > 0 {
			p.at = max(0, p.at+dir) % n
			p.pos = p.from()
		}
	})
}

// own remembers a process so that set can end it. It says no if the stream is already over.
func (p *player) own(run int, c *exec.Cmd) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.run != run || c.Start() != nil {
		return false
	}
	p.procs = append(p.procs, c.Process)
	return true
}

func (p *player) stream(run int) {
	time.Sleep(120 * time.Millisecond) // lets quick repeated presses pass
	p.mu.Lock()
	over := p.run != run
	p.mu.Unlock()
	if over {
		return
	}
	if p.ready != nil && !p.ready() {
		p.halt(run)
		return
	}
	r, w, err := os.Pipe()
	if err != nil {
		return
	}
	defer w.Close()
	syscall.Syscall(syscall.SYS_FCNTL, w.Fd(), 1031, 16384) // F_SETPIPE_SZ: a short queue keeps the clock honest
	to := sink()
	out := exec.Command("aplay", "-q", "-D", device(to), "-t", "raw", "-f", "S16_LE", "-r", "48000", "-c", "2")
	out.Stdin = r
	ok := p.own(run, out)
	r.Close()
	if !ok {
		return
	}
	defer out.Wait()
	tune := tuned()
	go p.follow(run, tune, to)
	const delay = 0.25 // sound still waiting in the pipe and in aplay
	buf := make([]byte, bytesPerSec/10)
	wait := 150 * time.Millisecond
	if address.MatchString(to) {
		wait += 200 * time.Millisecond // the headphones are later
	}
	for {
		p.mu.Lock()
		if p.run != run {
			p.mu.Unlock()
			return
		}
		t, from := p.queue[p.at], max(p.pos, 0)
		p.mu.Unlock()
		dec := exec.Command("ffmpeg", "-nostdin", "-v", "error", "-ss", fmt.Sprintf("%.2f", from), "-i", t.path,
			"-vn", "-af", tune.filter(), "-f", "s16le", "-ar", "48000", "-ac", "2", "-")
		pcm, _ := dec.StdoutPipe()
		if !p.own(run, dec) {
			return
		}
		sent := 0
		for {
			n, err := io.ReadFull(pcm, buf)
			if n > 0 {
				if _, werr := w.Write(buf[:n]); werr != nil {
					p.halt(run) // the headphones went away: pause, as a phone does
					dec.Wait()
					return
				}
				if p.heard != nil {
					p.heard(buf[:n], wait)
				}
				sent += n
			}
			p.mu.Lock()
			if p.run != run {
				p.mu.Unlock()
				dec.Wait()
				return
			}
			p.pos = from + float64(sent)/bytesPerSec - delay
			p.mu.Unlock()
			if err != nil {
				break
			}
		}
		dec.Wait()
		p.mu.Lock()
		if p.run != run {
			p.mu.Unlock()
			return
		}
		p.procs = p.procs[:1] // aplay carries on into the next song
		if !p.over(sent > 0) {
			p.playing = false
			p.mu.Unlock()
			w.Close()
			return
		}
		p.mu.Unlock()
	}
}

func (p *player) halt(run int) {
	p.mu.Lock()
	current := p.run == run
	p.mu.Unlock()
	if current {
		p.stop()
	}
}

// sink is where the sound goes: "" for the speaker or a cable, else NextUI's note about the headphones.
func sink() string { return readStr(filepath.Join(root, ".userdata/tg5040/.asoundrc")) }

// follow moves the music to headphones when they connect, and pauses when they leave.
// Something put in the round socket, or taken out, only changes the tuning.
func (p *player) follow(run int, tune *tuning, was string) {
	for {
		time.Sleep(time.Second)
		p.mu.Lock()
		over := p.run != run
		p.mu.Unlock()
		if over {
			return
		}
		if now := sink(); now != was {
			p.set(func() { p.playing = now != "" })
			return
		}
		if tuned() != tune {
			p.set(func() {})
			return
		}
	}
}

// half says whether the queue is past its middle: side B.
func (p *player) half() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.queue) > 1 && p.at >= (len(p.queue)+1)/2
}

func clock(secs float64) string { return fmt.Sprintf("%d:%02d", int(secs)/60, int(secs)%60) }
