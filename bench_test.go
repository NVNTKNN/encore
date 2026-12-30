package main

import (
	"image"
	"testing"
	"time"
)

func benchScreen() *screen {
	al := &album{title: "x"}
	pic := image.NewRGBA(image.Rect(0, 0, 300, 300))
	is := &island{soft: true, rest: true, song: func() nowSong { return nowSong{"Aerodynamic", 31, 212, true, al, pic} }}
	s := &screen{fd: ^uintptr(0), isle: is, pages: [2][]uint32{make([]uint32, W*H), make([]uint32, W*H)}}
	now := time.Now()
	for i := 0; i < 80; i++ {
		now = now.Add(16 * time.Millisecond)
		s.tick(now)
	}
	return s
}

func BenchmarkLay(b *testing.B) {
	s := benchScreen()
	for i := 0; i < b.N; i++ {
		s.picAt = time.Time{}
		s.lay(0)
	}
}

func BenchmarkPill(b *testing.B) {
	img := image.NewRGBA(isleBox)
	for i := 0; i < b.N; i++ {
		rounded(img, image.Rect(272, 12, 752, 88), 32, white, ink)
	}
}

func BenchmarkText(b *testing.B) {
	img := image.NewRGBA(isleBox)
	for i := 0; i < b.N; i++ {
		text(img, soft(aquaBody), white, 300, 40, "Aerodynamic")
	}
}

func BenchmarkBars(b *testing.B) {
	s := benchScreen()
	now := s.isle.at
	for i := 0; i < b.N; i++ {
		now = now.Add(130 * time.Millisecond)
		s.tick(now)
	}
}
func BenchmarkCard(b *testing.B) {
	gs := loadGames()
	for i := 0; i < b.N; i++ {
		render(gs[i%len(gs)], "Something different", "", statusNow())
	}
}
func BenchmarkMenuDraw(b *testing.B) {
	for i := 0; i < b.N; i++ {
		renderMenu(0, statusNow())
	}
}
func benchBox() *jukebox {
	songs := &player{}
	j := newJukebox(songs)
	songs.queue, songs.pos = j.albums[3].tracks, 83
	return j
}
func BenchmarkAlbumFrame(b *testing.B) {
	j := benchBox()
	j.refresh(statusNow())
	page := make([]uint32, W*H)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		j.pos = float64(i%100) / 10
		j.draw(page)
	}
}
func BenchmarkAlbumStill(b *testing.B) {
	j := benchBox()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		j.at = i % 20
		j.refresh(statusNow())
	}
}
func BenchmarkSongs(b *testing.B) {
	j := benchBox()
	j.view = viewSongs
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		j.song = i % len(j.albums[j.at].tracks)
		j.refresh(statusNow())
	}
}
func BenchmarkReels(b *testing.B) {
	j := benchBox()
	j.view = viewTape
	j.refresh(statusNow())
	page := make([]uint32, W*H)
	j.draw(page)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		j.count++
		j.turn(page, false)
	}
}
func BenchmarkTapeSecond(b *testing.B) {
	j := benchBox()
	j.view = viewTape
	j.refresh(statusNow())
	s := &screen{fd: ^uintptr(0), pages: [2][]uint32{make([]uint32, W*H), make([]uint32, W*H)}}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		j.p.pos = float64(i % 200)
		j.refresh(statusNow())
		s.patch(progress.Min.Y, progress.Max.Y, j.still)
	}
}

func BenchmarkLightsHear(b *testing.B) { // ten times a second while music plays
	l := &lights{wake: make(chan bool, 1), want: glow{true, true, ledGreen}}
	pcm := make([]byte, bytesPerSec/10)
	for range b.N {
		l.heard = l.heard[:0]
		l.hear(pcm, time.Second)
	}
}

func BenchmarkLightsStep(b *testing.B) { // twenty times a second
	l := &lights{wake: make(chan bool, 1), want: glow{true, true, ledGreen}}
	for i := range b.N {
		l.cur.all = float64(i%50) / 40
		l.step(time.Now())
	}
	l.dark()
}

func BenchmarkSwap(b *testing.B) {
	d, f := newDeck(), func() []uint32 { return make([]uint32, W*H) }
	<-d.ready
	s, page := &swap{from: f(), to: f(), still: f()}, f()
	b.ResetTimer()
	for i := range b.N {
		s.frame(page, d, float64(i%60)/60)
	}
}

func BenchmarkDeckLoad(b *testing.B) {
	for range b.N {
		<-newDeck().ready
	}
}

func BenchmarkShelfFrame(b *testing.B) {
	s := newBrowser(loadGames())
	s.change(1)
	for range 100 {
		if time.Sleep(50 * time.Millisecond); !s.art.loading() {
			break
		}
	}
	page := make([]uint32, W*H)
	b.ResetTimer()
	for i := range b.N {
		s.pos = float64(i%100) / 20
		s.draw(status{}, page, s.version)
	}
}

func BenchmarkEraFrame(b *testing.B) { // while flipping
	l := newTimeline(loadShelves(loadGames()))
	for e, name := range []string{"bw", "green", "colour", "lcd", "flat"} {
		l.era = e
		if l.empty() {
			continue
		}
		b.Run(name, func(b *testing.B) {
			l.sel[e] = min(6, len(l.games[e])-1)
			for l.askForCovers(); l.art[e].loading(); {
				time.Sleep(20 * time.Millisecond)
			}
			l.settle(status{pct: 50})
			page := make([]uint32, W*H)
			l.draw(page, 0)
			b.ResetTimer()
			for i := range b.N {
				l.pos = min(3+float64(i%100)/20, float64(len(l.games[e])-1))
				l.draw(page, l.version)
			}
		})
	}
}

func BenchmarkEraMake(b *testing.B) {
	for range b.N {
		newTV(colour)
	}
}

func BenchmarkEraWords(b *testing.B) {
	t := newTV(colour)
	b.ResetTimer()
	for range b.N {
		t.caption(footRect, &saying{colour, 1992, true, "Contra III: The Alien Wars", "Super Nintendo", 1977, 2012})
	}
}

func BenchmarkEraOff(b *testing.B) {
	t, page, on, off := newTV(colour), make([]uint32, W*H), make([]uint32, W*H), make([]uint32, W*H)
	b.ResetTimer()
	for i := range b.N {
		t.power(page, on, off, float64(i%50)/50)
	}
}

func BenchmarkEraDevelop(b *testing.B) {
	t, gs := newTV(green1), loadGames()
	b.ResetTimer()
	for i := range b.N {
		t.develop(gs[i%len(gs)])
	}
}

func BenchmarkEraBook(b *testing.B) { newTimeline(loadShelves(loadGames())) }
