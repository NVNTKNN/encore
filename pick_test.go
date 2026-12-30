package main

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/image/font/gofont/gomonobold"
	"golang.org/x/image/font/opentype"
)

func init() { ttf, _ = opentype.Parse(gomonobold.TTF) }

func newPicker(t *testing.T) *picker {
	root = os.Getenv("PICK_ROOT")
	p := &picker{games: loadGames(), stats: map[string]*stat{}}
	b, _ := os.ReadFile(root + "/.userdata/shared/pick/state.json")
	json.Unmarshal(b, &p.stats)
	if len(p.games) != 103 {
		t.Fatalf("%d games", len(p.games))
	}
	return p
}

func TestPicks(t *testing.T) {
	genres := map[string]int{}
	for run := 0; run < 200; run++ {
		p := newPicker(t)
		seen := map[int]bool{}
		for i := 0; i < 30; i++ {
			g := p.choose()
			if seen[g] {
				t.Fatal("same game shown twice within 30 cards")
			}
			seen[g] = true
			p.seq = append(p.seq, g)
			if i < 10 {
				genres[p.games[g].genre]++
			}
		}
	}
	t.Log("genres in the first 10 cards, out of 2000:", genres)
}

func TestFirstCardIsRecentGame(t *testing.T) {
	p := newPicker(t)
	p.stat(5).Last, p.stat(5).LastMin = time.Now().Unix()-3600, 12
	if p.first() != 5 {
		t.Fatal("did not offer the game played an hour ago")
	}
}

func TestSkippedGamesFade(t *testing.T) {
	p := newPicker(t)
	n := [2]int{}
	for k := range n {
		p.stat(40).Skips = k * 5
		for i := 0; i < 40000; i++ {
			if p.choose() == 40 {
				n[k]++
			}
		}
	}
	if n[1]*3 > n[0] {
		t.Fatalf("skipping has too little effect: %v", n)
	}
	t.Log("shown before/after 5 skips:", n)
}

func TestGenreButtons(t *testing.T) {
	p := newPicker(t)
	seen := map[string]bool{}
	for range 10 {
		p.nextGenre(1)
		seen[p.genre] = true
		last := -1
		for range 60 {
			g := p.choose()
			if p.genre != "" && p.games[g].genre != p.genre {
				t.Fatalf("%s offered while on %s", p.games[g].title, p.genre)
			}
			if g == last {
				t.Fatalf("%s offered twice in a row", p.games[g].title)
			}
			last = g
			p.seq = append(p.seq, g)
		}
	}
	if len(seen) != 10 || p.genre != "" {
		t.Fatalf("10 presses visited %v and ended on %q", seen, p.genre)
	}
	b := &browser{shelves: loadShelves(p.games), art: newCovers(loadCover)}
	b.sel = make([]int, len(b.shelves))
	var names []string
	for range 12 {
		b.changeGenre(1)
		names = append(names, b.shelves[b.at].name)
	}
	b.changeGenre(-1)
	t.Log(names, "then L2:", b.shelves[b.at].name)
	if names[0] != "Racing" || names[11] != "Racing" || b.shelves[b.at].name != names[10] {
		t.Fatal("shelf genres do not wrap")
	}
}

func TestTextFits(t *testing.T) {
	p := newPicker(t)
	const room = W - 2*margin
	shrunk := 0
	for _, g := range p.games {
		const wide = cardWide
		size, title := cardTitle(g.title, wide)
		if size < 54 {
			shrunk++
		}
		if size < 30 || len(title) > 3 || widest(boldly(size), title) > wide || len(wrap(finely(25), g.hook, wide)) > 5 {
			t.Errorf("start screen: %q does not fit", g.title)
		}
	}
	t.Log(shrunk, "of 104 start screen titles need the smaller size")
	shelves, total, cut := loadShelves(p.games), 0, map[string]bool{}
	shrunk = 0
	for i, s := range shelves {
		if i > 0 && i < len(shelves)-1 && width(plainly(20), shelves[i-1].name+shelves[i+1].name) > room-70 {
			t.Errorf("names around %q overlap", s.name)
		}
		for _, g := range s.games {
			total++
			if width(boldly(40), g.title) > room-60 {
				shrunk++
			}
			size, title := fitLine(g.title)
			if width(boldly(size), title) > room-60 || len(title) < 10 && title != g.title {
				t.Errorf("shelf: %q does not fit", title)
			}
			if title != g.title {
				cut[title] = true
			}
		}
	}
	t.Log(shrunk, "of", total, "shelf titles need the smaller size;", len(cut), "cut short:", cut)
}

func TestMenuButton(t *testing.T) {
	in := &input{}
	press := func(code uint16, val int32) int { return in.key(event{1, code, val}) }
	if press(316, 1) != 0 || press(316, 0) != keyMenu {
		t.Fatal("tapping the TrimUI button did not open the menu")
	}
	press(316, 1)
	press(115, 1)
	press(115, 0)
	if press(316, 0) != 0 {
		t.Fatal("the menu opened after changing brightness")
	}
}

func TestSideSwitch(t *testing.T) {
	in := &input{}
	if in.key(event{5, 1, 1}) != keyMode || !in.music || in.key(event{5, 1, 1}) != 0 || in.key(event{5, 1, 0}) != keyMode || in.music {
		t.Fatal("the side switch does not change mode")
	}
}

func TestSongDetails(t *testing.T) {
	f := filepath.Join(t.TempDir(), "2-07 - from the file name.flac")
	if out, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "sine=d=3", "-metadata", "title=Hey Jude (Remastered 2009)", "-metadata", "track=5/13", f).CombinedOutput(); err != nil {
		t.Skip(string(out))
	}
	s := track{path: f}
	s.read()
	if s.title != "Hey Jude" || s.num != 5 || s.disc != 2 || s.secs != 3 {
		t.Fatalf("%+v", s)
	}
}

func TestAlbums(t *testing.T) {
	newPicker(t)
	as, n := loadAlbums(), 0
	for _, a := range as {
		n += len(a.tracks)
		if a.title == "" || softWidth(aquaTitle, clip(aquaTitle, a.title, W-120)) > W-120 {
			t.Errorf("bad title %q for %s", a.title, a.dir)
		}
		t.Log(a.artist, "|", a.title, "|", a.year, "|", len(a.tracks))
	}
	if len(as) != 29 || n != 298 || len(everySong(as)) != 298 {
		t.Fatalf("%d albums, %d songs", len(as), n)
	}
}

func TestPlayerSkips(t *testing.T) {
	p := &player{queue: make([]track, 3), at: 1, pos: 10}
	p.queue[0].secs = 60
	p.skip(-1)
	if p.at != 1 || p.pos != 0 {
		t.Fatal("back should restart the song first")
	}
	p.skip(-1)
	p.skip(-1)
	p.seek(500)
	if p.at != 0 || p.pos != 59 {
		t.Fatal(p.at, p.pos)
	}
	p.skip(1)
	p.skip(1)
	p.skip(1)
	if p.at != 2 {
		t.Fatal(p.at)
	}
}

func TestTurnTo(t *testing.T) {
	p, j := &player{}, &jukebox{}
	for i := range 3 {
		a := &album{}
		a.tracks = []track{{path: fmt.Sprint(i, "a"), album: a}, {path: fmt.Sprint(i, "b"), album: a}}
		j.albums = append(j.albums, a)
	}
	j.p = p
	p.load(j.albums[1].tracks, 1, 30)
	j.at = 0 // looking at another one
	for _, want := range []string{"2a", "0a", "1a"} {
		j.turnTo(1)
		if on, pos, playing, _ := p.now(); on.path != want || pos != 0 || playing || j.albums[j.at] != on.album {
			t.Fatal(on.path, want, pos, playing)
		}
	}
	j.turnTo(-1)
	j.turnTo(-1)
	if on, _, _, _ := p.now(); on.path != "2a" {
		t.Fatal(on.path)
	}
	p.shuffle = true
	p.load(everySong(j.albums), 5, 0)
	j.turnTo(1)
	if on, _, _, _ := p.now(); on.album != j.albums[0] || len(p.queue) != 2 {
		t.Fatal("should be one album again")
	}
}

func TestOrder(t *testing.T) {
	al := &album{}
	for i := range 40 {
		al.tracks = append(al.tracks, track{path: fmt.Sprint(i), album: al})
	}
	p := &player{}
	p.load(al.tracks, 7, 12)
	p.toggleShuffle()
	if p.at != 0 || p.queue[0].path != "7" || p.pos != 12 {
		t.Fatal("the song that is on should go on")
	}
	seen := map[string]bool{}
	same := 0
	for i, tr := range p.queue {
		seen[tr.path] = true
		if tr.path == al.tracks[i].path {
			same++
		}
	}
	if len(seen) != 40 || same > 20 || al.tracks[0].path != "0" || al.tracks[7].path != "7" {
		t.Fatal("not mixed, or the album itself was", len(seen), same)
	}
	p.skip(1)
	on := p.queue[p.at].path
	p.toggleShuffle()
	if p.queue[p.at].path != on || fmt.Sprint(p.at) != on {
		t.Fatal("not back in order", p.at, on)
	}

	// the ends of songs
	p.load(al.tracks[:3], 2, 0)
	if p.over(true) || p.at != 0 {
		t.Fatal("should stop after the last")
	}
	p.nextLoop()
	p.load(al.tracks[:3], 2, 0)
	if !p.over(true) || p.at != 0 {
		t.Fatal("should start again")
	}
	p.sounded = false
	if !p.over(false) || !p.over(false) || p.over(false) {
		t.Fatal("songs that cannot be read should not go round for ever")
	}
	p.load(al.tracks[:3], 2, 0)
	p.skip(1)
	if p.at != 0 {
		t.Fatal("skip should go round", p.at)
	}
	p.skip(-1)
	if p.at != 2 {
		t.Fatal("and back", p.at)
	}
	p.nextLoop()
	if !p.over(true) || p.at != 2 {
		t.Fatal("should play it again")
	}
	if p.skip(-1); p.at != 1 {
		t.Fatal("skip still skips", p.at)
	}

	// kept for next time
	p.toggleShuffle()
	q := &player{}
	if all := q.recall(p.keep()); !all || !q.shuffle || q.loop != loopOne {
		t.Fatal(p.keep(), all, q.shuffle, q.loop)
	}
	if q := (&player{}); q.recall("") || q.shuffle || q.loop != loopOff {
		t.Fatal("nothing kept yet")
	}
}

func TestReels(t *testing.T) {
	l0, r0 := reels(0)
	l1, r1 := reels(1)
	if l0 != r1 || r0 != l1 || l0 <= r0 || l0+r0 > 2*hubGap {
		t.Fatal(l0, r0, l1, r1)
	}
}

func TestBluetoothInfo(t *testing.T) {
	info := "Device AA:BB (public)\n\tName: Buds\n\tAlias: My Buds: Two\n\tClass: 0x00240404\n\tPaired: yes\n\tConnected: no\n"
	d, ok := parseDevice("AA:BB", info)
	if !ok || d.name != "My Buds: Two" || !d.paired || d.connected {
		t.Fatal(d, ok)
	}
	if _, ok := parseDevice("AA:BB", "\tAlias: Laptop\n\tClass: 0x0000010c\n"); ok {
		t.Fatal("a laptop is not a speaker")
	}
	if _, ok := parseDevice("AA:BB", "\tAlias: AA-BB\n\tIcon: audio-card\n"); ok {
		t.Fatal("no name yet")
	}
}

func TestNetworks(t *testing.T) {
	scan := "bssid / frequency / signal level / flags / ssid\n" +
		"a\t2412\t-70\t[WPA2-PSK-CCMP][ESS]\tHome\nb\t5180\t-40\t[WPA2-PSK-CCMP][ESS]\tHome\n" +
		"c\t2412\t-60\t[ESS]\tCafe\nd\t2412\t-30\t[WPA2-EAP-CCMP][ESS]\tWork\ne\t2412\t-20\t[ESS]\t"
	ns := parseNetworks(scan, "network id / ssid / bssid / flags\n0\tHome\tany\t[CURRENT]")
	if len(ns) != 2 || ns[0] != (network{"Home", -40, true, true}) || ns[1] != (network{"Cafe", -60, false, false}) {
		t.Fatal(ns)
	}
	if len(parseNetworks("", "")) != 0 {
		t.Fatal("empty answer")
	}
	if ssidHex(`Caf\xc3\xa9 \"1\"`) != "436166c3a920223122" || ssidHex("Home") != "486f6d65" {
		t.Fatal(ssidHex(`Caf\xc3\xa9 \"1\"`))
	}
}

func TestKeyboard(t *testing.T) {
	for _, p := range keyPages {
		for _, l := range p {
			if len(l) != 10 {
				t.Fatalf("%q", l)
			}
		}
	}
	k := &keyboard{}
	if done, _ := k.press(keyStart); done {
		t.Fatal("too short")
	}
	for range 8 {
		k.press(keyA)
	}
	if done, ok := k.press(keyStart); !done || !ok || k.text != "11111111" {
		t.Fatal(k.text)
	}
	k.text = ""
	if done, ok := k.press(keyB); !done || ok {
		t.Fatal("B on an empty line should leave")
	}
}

func TestCorners(t *testing.T) {
	if reach, power := bend(18, 18); reach != 18 || math.Abs(power-2) > 1e-9 {
		t.Fatal("a pill should end in half circles", reach, power)
	}
	// how far the curve is from the corner of its box, along the diagonal
	cut := func(rad float64) float64 {
		reach, power := bend(rad, 1000)
		if power < 2.5 {
			t.Fatal("not a superellipse", power)
		}
		return math.Sqrt2 * reach * (1 - math.Pow(0.5, 1/power))
	}
	for _, c := range [][2]float64{{35, 20}, {24, 14}} {
		gap := c[0] - c[1]
		if d := gap*math.Sqrt2 + cut(c[1]) - cut(c[0]); math.Abs(d-gap) > 0.01 {
			t.Fatalf("%v: gap %.2f at the sides, %.2f at the corner", c, gap, d)
		}
	}
}

func TestIsland(t *testing.T) {
	s := &screen{fd: ^uintptr(0), isle: &island{ch: make(chan event, 1)}}
	for i := range s.pages {
		s.pages[i] = make([]uint32, W*H)
		for j := range s.pages[i] {
			s.pages[i][j] = 0xff102030
		}
	}
	now := time.Now()
	s.isle.tell(note{kind: islePhones, title: "Buds", line: "Connected"})
	run := func(d time.Duration) (again time.Duration) {
		for end := now.Add(d); now.Before(end); now = now.Add(16 * time.Millisecond) {
			again = s.tick(now)
		}
		return
	}
	run(time.Second)
	mid := 50*W + W/2 - 100
	if s.pages[0][mid] == 0xff102030 {
		t.Fatal("no island")
	}
	fresh := make([]uint32, W*H)
	for i := range fresh {
		fresh[i] = 0xff405060
	}
	s.patch(0, barH, fresh) // the clock changes while it is open
	if s.pages[0][mid] == 0xff405060 || s.pages[0][50*W] != 0xff405060 {
		t.Fatal("patched over the island")
	}
	copy(s.pages[s.hidden()], fresh) // and a whole new page is shown
	s.reveal(1)
	if s.pages[1][mid] == 0xff405060 {
		t.Fatal("the new page should carry the island")
	}
	if again := run(5 * time.Second); again != 0 || s.isle.alive {
		t.Fatal("it should have gone")
	}
	s.hidden()
	for y := 0; y < barH; y++ {
		for x := 0; x < W; x++ {
			if s.pages[0][y*W+x] != 0xff405060 || s.pages[1][y*W+x] != 0xff405060 {
				t.Fatal("something was left behind at", x, y)
			}
		}
	}
}

func TestLevel(t *testing.T) {
	b := make([]byte, 33*4)
	set := func(i, v int) { binary.LittleEndian.PutUint32(b[i*4:], uint32(int32(v))) }
	for i, v := range map[int]int{0: 11, 1: 3, 2: 22, 3: 14, 4: 15, 9: -69, 10: -69, 14: -69} {
		set(i, v)
	}
	check := func(kind, want int) {
		t.Helper()
		if v, _ := parseLevel(b, kind); v != want {
			t.Fatal(kind, v, want)
		}
	}
	check(isleVolume, 15)
	check(isleLight, 3)
	check(isleWarm, 22)
	set(28, 1) // Bluetooth
	set(5, 1)  // side switch on, with no values of its own
	check(isleVolume, 14)
	set(14, 0)
	check(isleVolume, 0)
	if v, top := parseLevel(nil, isleVolume); v != 0 || top != 20 {
		t.Fatal(v, top)
	}
}

func TestVolumeKeys(t *testing.T) {
	var got []int
	in := &input{knob: func(kind int, down bool) {
		if down {
			got = append(got, kind)
		}
	}}
	for _, e := range []event{{1, 115, 1}, {1, 115, 0}, {1, 316, 1}, {1, 115, 1}, {1, 316, 0}, {1, 314, 1}, {1, 114, 1}, {1, 314, 0}, {1, 114, 1}} {
		in.knobs(e)
	}
	if fmt.Sprint(got) != fmt.Sprint([]int{isleVolume, isleLight, isleWarm, isleVolume}) {
		t.Fatal(got)
	}
}

func TestIsSearch(t *testing.T) {
	for line, want := range map[string]bool{
		"bluetoothctl\x00--timeout\x0060\x00scan\x00on\x00": true,
		"/usr/bin/bluetoothctl\x00scan\x00on\x00":           true,
		"bluetoothctl\x00connect\x00AA\x00":                 false,
		"sh\x00-c\x00bluetoothctl scan on\x00":              false,
		"":                                                  false,
	} {
		if isSearch(line) != want {
			t.Errorf("%q", line)
		}
	}
}

// Only on the Brick: a search is ended for real.
func TestEndSearch(t *testing.T) {
	if !daemon("bluetoothd") {
		t.Skip("no Bluetooth here")
	}
	c := exec.Command("bluetoothctl", "--timeout", "30", "scan", "on")
	c.Start()
	go c.Wait()
	time.Sleep(3 * time.Second)
	if !strings.Contains(btctl(3*time.Second, "show"), "Discovering: yes") {
		t.Fatal("the search did not start")
	}
	endSearch()
	time.Sleep(1500 * time.Millisecond)
	if !strings.Contains(btctl(3*time.Second, "show"), "Discovering: no") {
		t.Fatal("still searching")
	}
}

// Moving only the bars must give the same picture as drawing the whole island.
func TestBars(t *testing.T) {
	s := benchScreen()
	now := s.isle.at.Add(130 * time.Millisecond)
	before := slices.Clone(s.pages[0])
	s.tick(now)
	quick := slices.Clone(s.pages[0])
	s.picAt = time.Time{}
	s.lay(0)
	if !slices.Equal(quick, s.pages[0]) || slices.Equal(quick, before) {
		t.Fatal("the quick way drew something else, or nothing")
	}
}

func TestSelect(t *testing.T) {
	in := &input{}
	if in.key(event{1, 314, 1}) != 0 || in.key(event{1, 314, 0}) != keySelect {
		t.Fatal("a tap should count, on letting go")
	}
	in.key(event{1, 314, 1})
	in.key(event{1, 115, 1})
	in.key(event{1, 115, 0})
	if in.key(event{1, 314, 0}) != 0 {
		t.Fatal("Select + volume is warmth, not a tap")
	}
	j := &jukebox{p: &player{}, view: viewSongs}
	if j.toTape() || j.view != viewSongs {
		t.Fatal("nothing to show yet")
	}
	j.p.queue = []track{{}}
	if !j.toTape() || !j.toTape() || j.view != viewTape || j.from != viewSongs {
		t.Fatal("should remember where it came from")
	}
}

// The growing must start and end on exactly the screens it joins, or it would jump.
func TestGrow(t *testing.T) {
	fill := func(c uint32) []uint32 {
		f := make([]uint32, W*H)
		for i := range f {
			f[i] = c + uint32(i%W)
		}
		return f
	}
	g := &growth{small: fill(0xff100000), tape: fill(0xff200000), sky: fill(0xff300000), w: faceW, h: faceH, y: 12}
	page := make([]uint32, W*H)
	g.frame(page, 0)
	if page[200*W+5] != g.small[5] || page[50*W+W/2] == g.small[W/2] {
		t.Fatal("0 should be the first screen with the island on it")
	}
	g.frame(page, 1)
	for _, at := range [][2]int{{5, 5}, {W / 2, 300}, {300, 200}, {W / 2, 600}, {700, 450}} {
		if i := at[1]*W + at[0]; page[i] != g.tape[i] {
			t.Fatalf("1 should be the cassette screen at %v: %x %x", at, page[i], g.tape[i])
		}
	}
	g.frame(page, 1.04) // the spring goes a little too far
}

func BenchmarkGrow(b *testing.B) {
	g := &growth{small: make([]uint32, W*H), tape: make([]uint32, W*H), sky: make([]uint32, W*H), face: make([]uint32, faceW*faceH), w: faceW, h: faceH, y: 12}
	page := make([]uint32, W*H)
	for i := 0; i < b.N; i++ {
		g.frame(page, float64(i%10)/10)
	}
}

func testScreen() *screen {
	return &screen{fd: ^uintptr(0), isle: &island{}, pages: [2][]uint32{make([]uint32, W*H), make([]uint32, W*H)}}
}

func TestResting(t *testing.T) {
	rest := func(n nap, es ...event) int {
		ch := make(chan event, 8)
		for _, e := range es {
			ch <- e
		}
		n.scr, n.ch, n.free = testScreen(), ch, func() {}
		if n.songs == nil {
			n.songs = &player{}
		}
		return n.wait(lamp{})
	}
	on := &player{queue: []track{{path: "x", album: &album{}}}, playing: true}
	up, a := event{1, 115, 1}, event{1, 305, 1}
	for name, c := range map[string][2]int{
		"no light and no music":             {rest(nap{dark: true}), restSleep},
		"no charger and no music":           {rest(nap{}), restSleep},
		"clock from the menu, then A":       {rest(nap{chosen: true}, up, a), restWoken},
		"music in the dark, then A":         {rest(nap{dark: true, songs: on}, up, a), restWoken},
		"power tapped on the clock":         {rest(nap{chosen: true}, event{1, 116, 1}, event{1, 116, 0}), restSleep},
		"power tapped with music, then A":   {rest(nap{songs: on}, event{1, 116, 1}, event{1, 116, 0}, a), restWoken},
		"power held on the clock":           {rest(nap{chosen: true}, event{1, 116, 1}), restPowerOff},
		"letting go of the button it began": {rest(nap{chosen: true}, event{1, 316, 0}, event{1, 116, 0}, a), restWoken},
	} {
		if c[0] != c[1] {
			t.Errorf("%s: got %d, want %d", name, c[0], c[1])
		}
	}
	pausing := &player{queue: on.queue, playing: true}
	ears := func(int) { pausing.mu.Lock(); pausing.playing = false; pausing.mu.Unlock() }
	if got := rest(nap{dark: true, songs: pausing, ears: ears}, event{typ: earKey, code: 1}, a); got != restWoken {
		t.Error("paused from the earphones, it did not wait for play:", got)
	}
	if resting.Load() {
		t.Error("still resting")
	}
}

// Drawing only the hubs must give the same picture as drawing the whole window.
func TestHubsAlone(t *testing.T) {
	tp, under := newTape(), make([]uint32, W*H)
	a, b := make([]uint32, W*H), make([]uint32, W*H)
	tp.frame(a, under, 0.3, 4, true)
	tp.frame(a, under, 0.3, 11, false)
	tp.frame(b, under, 0.3, 11, true)
	for y := window.Min.Y; y < window.Max.Y; y++ {
		for x := window.Min.X; x < window.Max.X; x++ {
			p, q := a[y*W+x], b[y*W+x]
			for s := 0; s < 24; s += 8 {
				if d := int(p>>s&255) - int(q>>s&255); d < -1 || d > 1 {
					t.Fatalf("different at %d,%d: %x %x", x, y, p, q)
				}
			}
		}
	}
}

func TestStatusStaysInItsCorner(t *testing.T) {
	for _, st := range []status{{100, true, blueUsed}, {0, false, blueUsed}, {9, false, blueOn}, {100, false, blueOff}} {
		for _, draw := range []func(*image.RGBA){
			func(i *image.RGBA) { softStatus(i, st, inkSoft) },
			func(i *image.RGBA) { greenStatus(i, st, face(small)) },
			func(i *image.RGBA) { charge(i, st) },
		} {
			img := image.NewRGBA(image.Rect(0, 0, W, 104))
			draw(img)
			for y := 0; y < 104; y++ {
				for x := 0; x < W; x++ {
					if img.RGBAAt(x, y).A+img.RGBAAt(x, y).R+img.RGBAAt(x, y).G != 0 && (x < isleBox.Max.X-60 || y < 25 || y > 70) {
						t.Fatalf("%+v draws at %d,%d", st, x, y)
					}
				}
			}
		}
	}
}

func TestSeekWithoutLength(t *testing.T) {
	p := &player{queue: []track{{secs: 0}}, pos: 40}
	p.seek(10)
	if p.pos != 50 {
		t.Fatal(p.pos)
	}
	p.queue[0].secs = 55
	p.seek(10)
	if p.pos != 54 {
		t.Fatal(p.pos)
	}
}

func TestPlastic(t *testing.T) {
	cover := func(c, other color.RGBA) *image.RGBA { // a third in one colour
		img := image.NewRGBA(image.Rect(0, 0, 90, 90))
		for y := range 90 {
			for x := range 90 {
				img.SetRGBA(x, y, other)
				if y < 30 {
					img.SetRGBA(x, y, c)
				}
			}
		}
		return img
	}
	grey := color.RGBA{128, 128, 128, 255}
	for hue, c := range map[float64]color.RGBA{0: {220, 20, 20, 255}, 120: {20, 220, 20, 255}, 240: {20, 20, 220, 255}, 60: {220, 220, 20, 255}} {
		p := plasticOf(cover(c, grey))
		if d := math.Abs(math.Mod(p.hue-hue+540, 360) - 180); d > 3 || p.sat < 0.5 {
			t.Errorf("%v gave %+v", c, p)
		}
	}
	if p := plasticOf(cover(grey, white)); p.sat > 0.1 {
		t.Errorf("a grey cover gave %+v", p)
	}
	if c := (plastic{hue: 0, sat: 1}).shade(0.5); c != (color.RGBA{255, 0, 0, 255}) {
		t.Error("red is", c)
	}
}

func TestDive(t *testing.T) {
	logo, first, page := bootLogo(), make([]uint32, W*H), make([]uint32, W*H)
	for i := range first {
		first[i] = 0xff000000 | uint32(i)
	}
	if logo[100*W+500] == 0 || logo[308*W+576]&0xff00 < 0x8000 {
		t.Fatal("no logo, or its cursor is elsewhere")
	}
	dive(page, logo, first, 0)
	if !slices.Equal(page, logo) {
		t.Error("it does not start from the logo")
	}
	for p := 0.0; p < 1; p += 0.07 {
		dive(page, logo, first, p)
	}
	dive(page, logo, first, 0.99999) // the last step must not jump
	for _, at := range [][2]int{{0, 0}, {W - 1, 0}, {500, 400}, {0, H - 1}, {W - 1, H - 1}} {
		if c := int(page[at[1]*W+at[0]] & 0xffffff); max(c%W-at[0], at[0]-c%W, c/W-at[1], at[1]-c/W) > 3 {
			t.Errorf("%v shows %d,%d", at, c%W, c/W)
		}
	}
	dive(page, logo, first, 1)
	if !slices.Equal(page, first) {
		t.Error("it does not end on the first screen")
	}
}

func TestLights(t *testing.T) {
	was := ledDir
	ledDir = t.TempDir()
	defer func() { ledDir = was }()
	l, now := &lights{wake: make(chan bool, 1)}, time.Now()
	frame := func() (v []int) {
		for _, s := range strings.Fields(readStr(filepath.Join(ledDir, "frame_hex"))) {
			n, _ := strconv.ParseInt(s, 16, 32)
			v = append(v, int(n>>8&255))
		}
		return
	}
	l.set(glow{true, false, ledGreen})
	if !l.step(now) {
		t.Error("no sweep at the start")
	}
	if l.step(now.Add(2*time.Second)) || len(frame()) != ledAll || frame()[0] != 25 {
		t.Error("not at rest", frame())
	}
	l.set(glow{true, true, ledGreen}) // music
	pcm := make([]byte, bytesPerSec/10)
	for i := 0; i+1 < len(pcm); i += 2 {
		v := int16(20000 * math.Sin(float64(i/4)/48000*2*math.Pi*80))
		pcm[i], pcm[i+1] = byte(v), byte(uint16(v)>>8)
	}
	l.hear(pcm, 0)
	if !l.step(now.Add(3 * time.Second)) {
		t.Error("the meter stopped")
	}
	if f := frame(); f[0] < 200 || f[3] < 200 || f[ledAll-1] < 200 {
		t.Error("loud, but dark", f)
	}
	for i := range 60 {
		l.step(now.Add(4*time.Second + time.Duration(i)*45*time.Millisecond))
	}
	if f := frame(); f[0] > 30 || f[3] > 30 {
		t.Error("silent, but bright", f)
	}
	l.set(glow{})
	if l.step(now.Add(9*time.Second)) || readStr(filepath.Join(ledDir, "max_scale")) != "0" {
		t.Error("not off")
	}
	l.hand(glow{on: true, c: ledGreen})
	if readStr(filepath.Join(ledDir, "effect_rgb_hex_m")) != "00FF3C" || readStr(filepath.Join(ledDir, "effect_enable")) != "1" {
		t.Error("nothing left for the game")
	}
}

func TestWinder(t *testing.T) {
	p := &player{queue: []track{{path: "a", secs: 200}, {path: "b", secs: 200}, {path: "c", secs: 200}}, at: 1, pos: 100}
	j, now := &jukebox{p: p}, time.Now()
	at := func(ms int) time.Time { return now.Add(time.Duration(ms) * time.Millisecond) }
	is := func(what string, song int, pos float64) {
		t.Helper()
		if p.at != song || math.Abs(p.pos-pos) > 0.5 {
			t.Fatalf("%s: song %d at %.1f", what, p.at, p.pos)
		}
	}
	j.press(1, at(0))
	j.held(keyRight, at(50))
	is("still pressed", 1, 100)
	j.held(0, at(100))
	is("one tap", 1, 105)
	j.press(-1, at(200))
	j.held(0, at(250))
	is("the other side is not a second tap", 1, 100)
	j.press(1, at(1000))
	j.held(0, at(1080))
	j.press(1, at(1200))
	is("two taps", 2, 0)
	if j.held(keyRight, at(2500)) {
		t.Fatal("the second tap should not wind")
	}
	j.press(1, at(3000))
	is("a third is a new one", 2, 0)
	j.held(0, at(3050))
	j.press(-1, at(4000))
	j.held(0, at(4050))
	j.press(-1, at(4100))
	is("two taps back", 1, 0)
	j.press(1, at(5000))
	for ms := 5000; ms <= 7300; ms += 15 { // two seconds of winding
		j.held(keyRight, at(ms))
	}
	if !p.winding || p.pos < 45 || p.pos > 60 {
		t.Fatal("winding", p.winding, p.pos)
	}
	was := p.pos
	j.held(0, at(7310))
	is("let go", 1, was)
	if p.winding {
		t.Fatal("still winding")
	}
	j.press(1, at(7400))
	is("not a second tap after winding", 1, was)
	j.lift()
	j.another(1)
	j.another(1)
	is("round to the first", 0, 0)
	j.another(-1)
	is("nothing before it", 0, 0)
}

// Changing the cassette must start on the old screen and end on the new one, or it would jump.
func TestSwap(t *testing.T) {
	d := newDeck()
	<-d.ready
	fill := func(c uint32) []uint32 {
		f := make([]uint32, W*H)
		for i := range f {
			f[i] = c
		}
		return f
	}
	red, green := fill(0xffff0000), fill(0xff00ff00)
	s := &swap{from: red, to: green, still: fill(0xff808080)}
	old, new, page := make([]uint32, W*H), make([]uint32, W*H), make([]uint32, W*H)
	d.draw(old, red, 0)
	d.draw(new, green, 0)
	in := func(f []uint32) []uint32 { return f[zone.Min.Y*W+zone.Min.X : zone.Min.Y*W+zone.Max.X] }
	mid := 230*W + W/2
	s.frame(page, d, 0)
	if !slices.Equal(in(page), in(old)) || page[mid] != old[mid] || page[mid]>>16&255 < 200 {
		t.Fatalf("does not start on the old screen: %x", page[mid])
	}
	s.frame(page, d, 0.5)
	for x := shell.Min.X; x < shell.Max.X; x++ { // nothing red or green is left
		if c := page[180*W+x]; int(c>>16&255) > int(c&255)+40 || int(c>>8&255) > int(c&255)+40 {
			t.Fatalf("a cassette in the empty deck at %d: %x", x, c)
		}
	}
	s.frame(page, d, 0.9999)
	if page[mid] != new[mid] || page[mid]>>8&255 < 200 || page[600*W+10] != 0xff808080 {
		t.Fatalf("does not end on the new screen: %x %x", page[mid], new[mid])
	}
}

// The next song during a change must not make the picture jump either.
func TestEject(t *testing.T) {
	now := time.Now()
	j := &jukebox{p: &player{}, tapeOn: make([]uint32, W*H), tapeOff: make([]uint32, W*H), deck: newDeck()}
	j.eject(now)
	on := &j.tapeOn[0]
	j.eject(now.Add(swapTime / 4))
	if &j.tapeOn[0] != on || j.swap.at(now) != 0 {
		t.Fatal("the old cassette should keep leaving")
	}
	j.eject(now.Add(swapTime * 3 / 4))
	if p := j.swap.at(now.Add(swapTime * 3 / 4)); &j.tapeOn[0] == on || math.Abs(p-0.25) > 0.001 {
		t.Fatal("the new cassette should turn round where it is", p)
	}
}

func TestDress(t *testing.T) {
	for hue := 0.0; hue < 360; hue += 20 {
		for _, sat := range []float64{0.07, 0.4, 0.72} {
			for light := 0.0; light <= 1; light += 0.1 {
				d := plastic{hue, sat, light}.dress()
				if contrast(d.main, d.top) < 4.5 || contrast(d.main, d.low) < 4.5 || contrast(d.quiet, d.low) < 3 || contrast(d.quiet, d.top) < 3 {
					t.Fatal("hard to read", hue, sat, light, d)
				}
			}
		}
	}
}

// Left, Right, Play and the two song keys must go down and come up again, each on its own.
func TestKeyPad(t *testing.T) {
	now := time.Now()
	j := &jukebox{p: &player{queue: []track{{}}}, still: make([]uint32, W*H), deck: newDeck()}
	if j.keyPad(now, false) || !j.keyPad(now, true) {
		t.Fatal("nothing moved")
	}
	up := slices.Clone(j.still)
	j.p.playing, j.wind.dir = true, -1
	if !j.keyPad(now, false) || j.keys != [5]bool{false, true, true, false, false} {
		t.Fatal(j.keys)
	}
	for x, changed := range map[int]bool{140: false, 300: true, 450: true, 700: false, 890: false} {
		if (j.still[700*W+x] != up[700*W+x]) != changed {
			t.Error("the wrong key moved at", x)
		}
	}
	j.p.playing, j.wind.dir = false, 0
	j.push(1)
	if j.keyPad(now, false); j.keys != [5]bool{false, false, false, false, true} {
		t.Fatal(j.keys)
	}
	if j.keyPad(now.Add(time.Second), false); !slices.Equal(up, j.still) {
		t.Fatal("not all up again")
	}
}

func TestCable(t *testing.T) {
	devices := `I: Bus=0003 Vendor=045e Product=028e Version=0114
N: Name="TRIMUI Player1"
H: Handlers=kbd js0 event3 
B: KEY=7cdb000000000000 0 0 c000000000000 1800000000000000

I: Bus=0003 Vendor=05ac Product=110b Version=0111
N: Name="Apple, Inc. EarPods"
H: Handlers=kbd event4 
B: KEY=40 0 0 0 0 0 0 1000000000 c000000000000 0
`
	if d := cableButtons(devices); d != "/dev/input/event4" {
		t.Fatal(d)
	}
	mixer := `Simple mixer control 'Headset',0
  Capabilities: pvolume pvolume-joined cvolume cvolume-joined pswitch
  Playback channels: Mono
Simple mixer control 'Headset',1
  Capabilities: pvolume pswitch pswitch-joined
  Playback channels: Front Left - Front Right
`
	if c := musicControl(mixer); c != "Headset,1" {
		t.Fatal(c)
	}
}

func TestSoundDevice(t *testing.T) {
	usb := "pcm.!default {\n    type hw\n    card 0\n}\n"
	bt := "defaults.bluealsa.device \"AA:BB:CC:DD:EE:0F\"\n\npcm.!default {\n    type plug\n}\n"
	for sink, want := range map[string]string{usb: "plughw:0", bt: "default", "": "default"} {
		if d := device(sink); d != want {
			t.Fatal(sink, d)
		}
	}
}

func TestCableKeys(t *testing.T) {
	keys, ch, end := make(chan event), make(chan event, 9), make(chan bool)
	var volume []string
	go func() {
		cableKeys(keys, ch, func(code uint16, val int32) { volume = append(volume, fmt.Sprint(code, val)) })
		close(end)
	}()
	for want := uint16(1); want <= 3; want++ {
		for i := uint16(0); i < want; i++ {
			keys <- event{1, 164, 1}
			keys <- event{1, 164, 0}
		}
		if e := <-ch; e != (event{typ: earKey, code: want}) {
			t.Fatal(e, want)
		}
	}
	keys <- event{1, 115, 1}
	keys <- event{1, 115, 0}
	keys <- event{1, 114, 1}
	close(keys) // unplugged
	<-end
	if fmt.Sprint(volume) != "[115 1 115 0 114 1 114 0]" {
		t.Fatal(volume)
	}
}

// Nothing may come out louder than it went in: that would clip.
func TestTuning(t *testing.T) {
	for name, tune := range map[string]*tuning{"EarPods": earPods, "XM5": xm5, "none": nil} {
		for _, hz := range []int{20, 40, 80, 400, 1000, 1500, 2300, 3200, 6300, 9000, 12000, 16000} {
			src := fmt.Sprintf("sine=f=%d:r=48000:d=1,volume=4", hz) // half of full scale
			level := func(filter string) float64 {
				out, err := exec.Command("ffmpeg", "-nostdin", "-v", "error", "-f", "lavfi", "-i", src, "-af", filter, "-f", "s16le", "-").Output()
				if err != nil {
					t.Skip(err)
				}
				sum := 0.0
				for i := len(out) / 2 &^ 1; i+1 < len(out); i += 2 {
					v := float64(int16(binary.LittleEndian.Uint16(out[i:])))
					sum += v * v
				}
				return 10 * math.Log10(sum/float64(len(out)/4))
			}
			change := level(tune.filter()) - level("anull")
			t.Logf("%-8s %6d Hz %+.1f dB", name, hz, change)
			if change > 0.1 {
				t.Errorf("%s: %d Hz comes out %.1f dB louder", name, hz, change)
			}
		}
	}
	b := make([]byte, 33*4)
	b[0] = 11
	if inSocket(b) || inSocket(nil) {
		t.Error("nothing is in the socket")
	}
	if b[27*4] = 1; !inSocket(b) {
		t.Error("something is in the socket")
	}
}
