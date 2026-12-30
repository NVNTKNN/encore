package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Bluetooth headphones: letting go of them when nothing plays, and getting them back on play.

const phonesFile = "/tmp/pick_headphones" // "<address>\t<name>" of the last ones used, gone after a power cycle

var address = regexp.MustCompile(`(?:[0-9A-F]{2}:){5}[0-9A-F]{2}`)

func forgetPhones() { os.Remove(phonesFile) }

type phones struct {
	say    func(note)
	mu     sync.Mutex // one attempt at a time
	failed time.Time
}

// watch says when headphones come and go.
func (h *phones) watch() {
	name := "Headphones"
	found := func(addr string) {
		if d, _ := parseDevice(addr, btctl(4*time.Second, "info", addr)); d.name != "" {
			name = d.name
		}
		os.WriteFile(phonesFile, []byte(addr+"\t"+name), 0o644)
	}
	was := address.FindString(sink())
	if was != "" {
		found(was)
	}
	for ; ; time.Sleep(time.Second) {
		now := address.FindString(sink())
		if now == was {
			continue
		}
		if now != "" {
			found(now)
			h.say(note{kind: islePhones, title: name, line: "Connected"})
		} else {
			h.say(note{kind: islePhones, title: name, line: "Disconnected"})
		}
		was = now
	}
}

// release lets go of the headphones, so that a phone or computer can have them.
func (h *phones) release() {
	if addr := address.FindString(sink()); addr != "" {
		btctl(10*time.Second, "disconnect", addr)
	}
}

// ready gets the last headphones back before a song starts. No means: do not play,
// because it would come out of the speaker unexpectedly.
func (h *phones) ready() bool {
	start := time.Now()
	addr, name, _ := strings.Cut(readStr(phonesFile), "\t")
	on := regexp.MustCompile(`(?m)^bluetooth=1`).MatchString(readStr(filepath.Join(root, ".userdata/shared/minuisettings.txt")))
	if addr == "" || !on || sink() != "" {
		return true
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if sink() != "" {
		return true
	}
	if h.failed.After(start) { // while this one waited
		return false
	}
	h.say(note{kind: islePhones, title: name, line: "Connecting", busy: true})
	for i := 0; i < 16 && !strings.Contains(btctl(3*time.Second, "show"), "Powered: yes"); i++ {
		time.Sleep(500 * time.Millisecond) // Bluetooth is still starting after sleep
	}
	if btConnect(btDevice{addr: addr, paired: true}) == "Connected." {
		return true
	}
	h.failed = time.Now()
	forgetPhones()
	h.say(note{kind: islePhones, title: name, line: "Not found. Play again for speaker"})
	return false
}
