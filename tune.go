package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Tuning: the sound is bent to suit what it is heard on. The first number is how far everything
// is turned down, so that nothing boosted can clip.

type eqBand struct {
	kind       string // an ffmpeg filter: lowshelf, equalizer (a peak) or highshelf
	hz, q, dbs float64
}

type tuning struct {
	down  float64
	bands []eqBand
}

var (
	// What four measurements of the EarPods in AutoEq's collection have in common (they differ by
	// up to 12 dB elsewhere), towards the same target. oratory1990 has not published these.
	earPods = &tuning{6, []eqBand{
		{"lowshelf", 105, 0.7, 6},
		{"equalizer", 2150, 1.5, -4.5},
		{"equalizer", 6330, 1.6, -5.5},
	}}
	// Sony WH-1000XM5 on the cable and switched on: oratory1990, version 2.9.
	xm5 = &tuning{3.6, []eqBand{
		{"lowshelf", 105, 0.71, 5.5},
		{"lowshelf", 270, 0.71, -9.5},
		{"equalizer", 880, 3, -1.4},
		{"equalizer", 1170, 2, 1.9},
		{"equalizer", 1800, 3, -1.9},
		{"equalizer", 2230, 1.4, 6},
		{"equalizer", 3200, 1.8, -5.3},
		{"equalizer", 6200, 3.3, -3.8},
		{"equalizer", 8900, 6, -3},
		{"highshelf", 9000, 0.71, 3},
	}}
)

// tuned says what the sound is heard on: nil for the speaker, Bluetooth and unknown USB devices.
// The round socket cannot tell what is in it: a file called xm5.txt beside the app's own files says so.
func tuned() *tuning {
	if card := cable(); card != "" {
		if readStr("/proc/asound/card"+card+"/id") == "EarPods" {
			return earPods
		}
		return nil
	}
	b, _ := os.ReadFile("/dev/shm/SharedSettings")
	if sink() == "" && inSocket(b) && exists(filepath.Join(root, ".userdata/shared/pick/xm5.txt")) {
		return xm5
	}
	return nil
}

// filter is the tuning for ffmpeg. It works in fractions, so only the end result is rounded.
func (t *tuning) filter() string {
	if t == nil {
		return "anull"
	}
	f := []string{"aformat=sample_fmts=fltp", fmt.Sprintf("volume=%gdB", -t.down)}
	for _, b := range t.bands {
		f = append(f, fmt.Sprintf("%s=f=%g:t=q:w=%g:g=%g", b.kind, b.hz, b.q, b.dbs))
	}
	return strings.Join(f, ",")
}
