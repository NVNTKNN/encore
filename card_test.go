package main

import (
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"golang.org/x/image/draw"
	"golang.org/x/image/font/gofont/gomonobold"
	"golang.org/x/image/font/opentype"
)

// strangerCard is a card with none of the files that games.txt names.
func strangerCard(t *testing.T, files ...string) {
	t.Helper()
	oldRoot, oldFont := root, softFont
	t.Cleanup(func() { root, softFont = oldRoot, oldFont })
	root = t.TempDir()
	ttf, _ = opentype.Parse(gomonobold.TTF)
	for _, f := range files {
		p := filepath.Join(root, f)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestStrangerCard(t *testing.T) {
	strangerCard(t,
		"Emus/tg5040/PS.pak/launch.sh", ".system/tg5040/paks/Emus/GBA.pak/launch.sh",
		"Roms/Sony PlayStation (PS)/Wipeout/Wipeout.cue", "Roms/Sony PlayStation (PS)/Wipeout/Wipeout (Track 01).bin",
		"Roms/Sony PlayStation (PS)/Big One/Big One.m3u", "Roms/Sony PlayStation (PS)/Big One/Big One (Disc 1).cue",
		"Roms/Sony PlayStation (PS)/Loose (USA).cue", "Roms/Sony PlayStation (PS)/Loose (USA) (Track 2).bin", "Roms/Sony PlayStation (PS)/Loose (USA).bin",
		"Roms/Game Boy Advance (GBA)/Advance Wars (Europe).zip", "Roms/Game Boy Advance (GBA)/.media/Advance Wars (Europe).png",
		"Roms/Game Boy Advance (GBA)/582 Need For Speed Porsche Unleashed (v2).zip", "Roms/Game Boy Advance (GBA)/Homebrew.gba", "Roms/Game Boy Advance (GBA)/Homebrew.sav",
		"Roms/No Emulator (XYZ)/Lost.bin", "Roms/No Tag/Odd.zip")
	gs := loadGames()
	var got []string
	for _, g := range gs {
		got = append(got, g.genre+": "+g.title)
		if g.title == "Advance Wars" && g.hook == "" {
			t.Error("a known game should keep its line of text")
		}
	}
	want := []string{"Game Boy Advance: Advance Wars", "Game Boy Advance: Homebrew", "Game Boy Advance: Need for Speed: Porsche Unleashed", "Sony PlayStation: Big One", "Sony PlayStation: Loose", "Sony PlayStation: Wipeout"}
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Fatalf("got %q", got)
	}
	p := &picker{games: gs, stats: map[string]*stat{}}
	for i := range gs {
		render(gs[i], p.reason(i), gs[i].genre, status{})
	}
	for range 50 {
		p.seq = append(p.seq, p.choose())
		p.nextGenre(1)
	}
	if n := len(loadShelves(gs)); n != 3 { // with the one that has no emulator
		t.Error(n, "shelves")
	}
}

func TestNoMusic(t *testing.T) {
	strangerCard(t)
	j := newJukebox(&player{})
	page := make([]uint32, W*H)
	j.refresh(status{})
	j.draw(page)
	if out := os.Getenv("SHOT"); out != "" {
		writeFrame(out, page, "", nil)
	}
	scr := &screen{fd: ^uintptr(0), pages: [2][]uint32{make([]uint32, W*H), make([]uint32, W*H)}}
	scr.isle = &island{ch: make(chan event, 64)}
	ch := make(chan event, 64)
	in := &input{ch: ch, last: time.Now(), music: true}
	for _, code := range []uint16{304, 305, 307, 308, 310, 311, 314, 315, 316} { // every button, the menu last
		ch <- event{1, code, 1}
		ch <- event{1, code, 0}
	}
	done := make(chan int, 1)
	go func() { done <- j.run(in, scr) }()
	select {
	case k := <-done:
		if k != keyMenu {
			t.Error("came back with", k)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("stuck")
	}
}

func TestCoverJPG(t *testing.T) {
	strangerCard(t, "Music/Someone/Something (1999)/01 - One.mp3")
	f, _ := os.Create(filepath.Join(root, "Music/Someone/Something (1999)/cover.jpg"))
	jpeg.Encode(f, &image.RGBA{Pix: slices.Repeat([]byte{250, 10, 10, 255}, 64*64), Stride: 64 * 4, Rect: image.Rect(0, 0, 64, 64)}, nil)
	f.Close()
	as := loadAlbums()
	if len(as) != 1 {
		t.Fatal(len(as), "albums")
	}
	if r, g, _, _ := as[0].picture().At(170, 170).RGBA(); r>>8 < 230 || g>>8 > 40 {
		t.Error("the cover was not used")
	}
}

func TestInputNamed(t *testing.T) {
	const early = "N: Name=\"Apple, Inc. EarPods\"\nH: Handlers=kbd event2 \n\n"
	const jack = "N: Name=\"audiocodec sunxi Audio Jack\"\nH: Handlers=kbd event3 \n\n"
	const pad = "N: Name=\"TRIMUI Player1\"\nH: Handlers=kbd js0 event4 \n"
	if d := inputNamed(early+jack+pad, "TRIMUI Player1", "event3"); d != "/dev/input/event4" {
		t.Error("earphones in at power-on:", d)
	}
	if d := inputNamed("", "TRIMUI Player1", "event3"); d != "/dev/input/event3" {
		t.Error("no list:", d)
	}
}

// On the Brick: go test -c, then run it there with BUTTONS=1 and press A within 20 seconds.
func TestButtonsHere(t *testing.T) {
	if os.Getenv("BUTTONS") == "" {
		t.Skip("only on the Brick")
	}
	dev := inputNamed(readStr("/proc/bus/input/devices"), "TRIMUI Player1", "event3")
	ch := make(chan event, 64)
	go readEvents(dev, ch)
	for late := time.After(20 * time.Second); ; {
		select {
		case e := <-ch:
			if e.typ == 1 && e.code == 305 {
				t.Log("A arrived from", dev)
				return
			}
		case <-late:
			t.Fatal("nothing from", dev)
		}
	}
}

func TestTubeKeepsColours(t *testing.T) {
	pic := image.NewRGBA(image.Rect(0, 0, 12, 12))
	draw.Draw(pic, pic.Rect, image.NewUniform(color.RGBA{200, 40, 0, 255}), image.Point{}, draw.Src)
	img := image.NewRGBA(pic.Rect)
	tube(img, pic)
	var sum [4][3]int
	for y := range 12 {
		for x := range 12 {
			for c := range 3 {
				sum[y%4][c] += int(img.Pix[img.PixOffset(x, y)+c])
			}
		}
	}
	for y, s := range sum {
		if s[0] < 3*s[1] || s[1] < 2*s[2] {
			t.Error("line", y, "is no longer orange:", s)
		}
	}
	if sum[0][0]*10 > sum[2][0]*6 {
		t.Error("no dark lines")
	}
}
