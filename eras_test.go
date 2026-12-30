package main

import (
	"math"
	"slices"
	"testing"
	"time"
)

func at(folder, file string) game { return game{path: folder + "/" + file, title: cleanTitle(file)} }

func TestYears(t *testing.T) {
	for _, c := range []struct {
		g    game
		year int
		sure bool
	}{
		{at("Atari 2600 (A2600)", "Combat (USA).a26"), 1977, true},
		{at("Nintendo Entertainment System (FC)", "Castlevania (USA).zip"), 1987, true},
		{at("Super Nintendo (SFC)", "Legend of Zelda, The - A Link to the Past (USA).zip"), 1992, true},
		{at("Super Nintendo (SFC)", "296 RPG Soul Blader (USA).zip"), 1992, true},
		{at("Arcade (FBN)", "sf2.zip"), 1991, true},
		{at("Nintendo 64 (N64)", "Wave Race 64 (USA) (Rev A).z64"), 1996, true},
		{at("Game Boy (GB)", "Nobody Knows This One.gb"), 1994, false},
	} {
		if y, sure := c.g.year(); y != c.year || sure != c.sure {
			t.Errorf("%s: %d %v, want %d %v", c.g.path, y, sure, c.year, c.sure)
		}
	}
	for y, e := range map[int]int{1977: bw, 1983: bw, 1984: green1, 1989: green1, 1990: colour, 1995: lcd, 1999: lcd, 2000: flat, 2016: flat} {
		if eraOf(y) != e {
			t.Errorf("%d is on screen %d", y, eraOf(y))
		}
	}
}

func shelvesFor(t *testing.T) *timeline {
	return newTimeline([]shelf{{name: "all", games: []game{
		at("Super Nintendo (SFC)", "Contra III - The Alien Wars (USA).zip"),
		at("Atari 2600 (A2600)", "Pitfall! (USA).a26"),
		at("Atari 2600 (A2600)", "Combat (USA).a26"),
		at("Super Nintendo (SFC)", "Super Mario World (USA).zip"),
		at("Super Nintendo (SFC)", "Contra III - The Alien Wars (Europe).zip"),
		at("Game Boy Advance (GBA)", "Sword of Mana.zip"),
		at("Ports (PORTS)", "Rockbox.sh"),
	}}})
}

func TestTimelineTravels(t *testing.T) {
	l := shelvesFor(t)
	var order []int
	for e := range l.games {
		if !slices.IsSorted(l.when[e]) {
			t.Fatal("not by year:", l.when[e])
		}
		order = append(order, len(l.games[e]))
	}
	if !slices.Equal(order, []int{2, 0, 2, 0, 1}) {
		t.Fatal("games on the screens:", order)
	}
	year := func() int { return l.when[l.era][l.sel[l.era]] }
	seen := []int{year()}
	for range 6 {
		l.travel(1)
		seen = append(seen, year())
	}
	if !slices.Equal(seen, []int{1977, 1982, 1990, 1992, 2003, 2003, 2003}) {
		t.Fatal("down:", seen)
	}
	seen = nil
	for range 6 {
		l.travel(-1)
		seen = append(seen, year())
	}
	if !slices.Equal(seen, []int{1992, 1990, 1982, 1977, 1977, 1977}) {
		t.Fatal("up:", seen)
	}
	turns := 0
	for range 4 {
		if l.move(1) {
			turns++
		}
	}
	if turns != 2 || l.era != flat || l.move(1) || !l.move(-1) || l.cur().title != "Contra III: The Alien Wars" {
		t.Fatal("covers do not lead from screen to screen:", turns, l.era, l.cur().title)
	}
	if !l.goTo(at("Atari 2600 (A2600)", "Pitfall! (Europe).a26")) || year() != 1982 || l.goTo(at("Atari 2600 (A2600)", "Nothing.a26")) {
		t.Fatal("goTo")
	}
}

func TestTimelineDraws(t *testing.T) {
	l := shelvesFor(t)
	for e := range eras {
		if len(l.games[e]) == 0 {
			l.games[e], l.when[e], l.sure[e] = []game{at("X (X)", "A Very Long Name That Can Not Possibly Fit On One Line Of Any Screen.zip")}, []int{1985 + e}, []bool{false}
		}
	}
	l.first, l.last = 1977, 2016
	page, on, dark := make([]uint32, W*H), make([]uint32, W*H), make([]uint32, W*H)
	for e := range eras {
		l.era = e
		for l.askForCovers(); l.art[e].loading(); {
			time.Sleep(time.Millisecond)
		}
		l.settle(status{pct: 50})
		if l.waiting() {
			t.Fatal("the words are not there")
		}
		tv := l.sets[e]()
		for _, l.pos = range []float64{0, 0.3, 0.77, 1, 40} {
			l.draw(page, 0)
		}
		l.pos = 0
		l.draw(page, 0)
		l.draw(on, 0)
		l.pos = 0.5
		l.draw(on, l.version)
		l.pos = 0
		if l.draw(on, l.version); !slices.Equal(page, on) {
			t.Fatal("something of an older picture stays, screen", e)
		}
		for i, c := range page {
			if tv.glass[i]>>24 == 0 && c&0xffffff != tv.glass[i]&0xffffff {
				t.Fatalf("screen %d draws outside its glass at %d, %d", e, i%W, i/W)
			}
		}
		tv.dark(dark)
		for _, k := range []float64{0, 0.01, 0.4, 0.649, 0.65, 0.99, 1} {
			tv.power(on, page, dark, k)
			if k == 1 && e > colour && !slices.Equal(on, dark) {
				t.Fatal("screen", e, "is not off at the end")
			}
		}
	}
}

func TestLightStaysInRange(t *testing.T) { // behind adds without looking
	for e := range eras {
		tv := newTV(e)
		for i, g := range tv.glass {
			m := g >> 24
			m += m >> 7
			for shift := 0; shift < 24; shift += 8 {
				if 255*m>>8+g>>shift&255 > 255 {
					t.Fatalf("screen %d is too bright at %d, %d: %08x", e, i%W, i/W, g)
				}
			}
		}
	}
}

func TestColourComesWhenResting(t *testing.T) {
	l := shelvesFor(t)
	now := time.Now()
	l.rested = now
	if l.heat(now, 0, true); l.warm != 0 {
		t.Fatal("in colour at once")
	}
	for range 200 {
		now = now.Add(16 * time.Millisecond)
		l.heat(now, 16*time.Millisecond, true)
	}
	if l.warm != 1 || l.warmOf != 0 || l.heat(now, 0, true) != 0 {
		t.Fatal("not in colour after a while", l.warm)
	}
	l.sel[l.era] = 1
	l.heat(now, 16*time.Millisecond, false)
	if l.warm == 0 || l.warm == 1 {
		t.Fatal("the colour does not fade")
	}
	for range 200 {
		now = now.Add(16 * time.Millisecond)
		l.heat(now, 16*time.Millisecond, true)
	}
	if math.Abs(l.warm-1) > 0 || l.warmOf != 1 {
		t.Fatal("the next one does not get its colour")
	}
}

func TestShelfOfAGame(t *testing.T) {
	racer, other := at("Game Boy (GB)", "Racer (USA).gb"), at("Game Boy (GB)", "Other.gb")
	racer.genre = "Racing"
	b := &browser{art: newCovers(loadCover), shelves: []shelf{{name: "Recent", games: []game{other, racer}}, {name: "Racing", games: []game{racer}},
		{name: racer.system(), games: []game{other, at("Game Boy (GB)", "Racer (Europe).gb")}}, {name: "Else", games: []game{at("X (X)", "X.x")}}}}
	b.sel = make([]int, len(b.shelves))
	for _, c := range []struct {
		from, at, sel int
		g             game
	}{{3, 1, 0, racer}, {0, 0, 1, racer}, {3, 2, 0, other}, {2, 2, 1, racer}, {1, 1, 0, at("Y (Y)", "Unknown.y")}} {
		b.at = c.from
		if b.find(c.g); b.at != c.at || b.sel[b.at] != c.sel {
			t.Errorf("%s from shelf %d: shelf %d, place %d", c.g.title, c.from, b.at, b.sel[b.at])
		}
	}
}
