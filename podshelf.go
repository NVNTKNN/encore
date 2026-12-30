package main

import (
	"fmt"
	"image"
	"image/color"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"golang.org/x/image/draw"
)

// The two shelves of music mode, albums and podcasts, and how podcasts look. Y goes to the other one.

const (
	shelfMusic = iota
	shelfPods
)

type rack struct {
	albums []*album
	at     int
}

func (j *jukebox) flip(to int) {
	if to == j.shelf {
		return
	}
	j.racks[j.shelf] = rack{j.albums, j.at}
	j.shelf, j.albums, j.at = to, j.racks[to].albums, j.racks[to].at
	j.pos, j.song, j.pageOf, j.seen = float64(j.at), 0, -1, ""
}

// restock brings the podcast shelf up to date with what was found and downloaded.
func (j *jukebox) restock() {
	v := pods.version()
	if v == j.news {
		return
	}
	j.news = v
	old := j.racks[shelfPods]
	if j.shelf == shelfPods {
		old = rack{j.albums, j.at}
	}
	var on *album
	var under *episode // what the bar in the list is on
	if old.at < len(old.albums) {
		on = old.albums[old.at]
		if j.shelf == shelfPods && j.song < len(on.tracks) {
			under = on.tracks[j.song].ep
		}
	}
	now := rack{albums: j.shows(old.albums), at: min(old.at, max(len(old.albums)-1, 0))}
	kept := false
	for i, a := range now.albums {
		if a == on || on != nil && on.tip != nil && a.show != nil && a.show.Feed == on.tip.Feed { // it was just added
			now.at, kept = i, true
		}
	}
	now.at = max(0, min(now.at, len(now.albums)-1))
	if j.shelf != shelfPods {
		j.racks[shelfPods] = now
		return
	}
	j.albums, j.at, j.pos = now.albums, now.at, j.pos+float64(now.at-old.at)
	if !kept || now.albums[now.at] != on {
		j.pageOf = -1
		if j.view == viewSongs {
			j.view = viewAlbums
		}
		return
	}
	j.song = max(0, min(j.song, len(on.tracks)-1))
	for i, t := range on.tracks {
		if t.ep == under {
			j.song = i
		}
	}
}

// shows makes an album of every show, the same one as before if it had one. Shows to try come last.
func (j *jukebox) shows(old []*album) (out []*album) {
	pods.mu.Lock()
	var blank []*album
	for _, s := range pods.shows {
		var a *album
		for _, o := range old {
			if o.show == s {
				a = o
			}
		}
		if a == nil {
			a = &album{show: s}
		}
		a.title, a.artist, a.dir = s.Title, s.By, s.dir()
		if a.pic == nil || a.year != s.Cover { // a show has no year, but it may get another cover
			a.year, blank = s.Cover, append(blank, a)
		}
		ts := make([]track, len(s.Episodes))
		for i, e := range s.Episodes {
			ts[i] = track{title: e.Title, secs: e.Secs, album: a, ep: e}
			if e.File != "" {
				ts[i].path = a.dir + "/" + e.File
			}
		}
		a.tracks = ts
		out = append(out, a)
	}
	for _, t := range recommended {
		if slices.ContainsFunc(pods.shows, func(s *show) bool { return s.Feed == t.Feed || safeName(s.Title) == safeName(t.Title) }) {
			continue
		}
		var a *album
		for _, o := range old {
			if o.tip == t {
				a = o
			}
		}
		if a == nil {
			a = &album{tip: t, title: t.Title, artist: t.By, dir: t.dir()}
		}
		if here := exists(filepath.Join(a.dir, "cover.jpg")); a.pic == nil || here && a.year == "" {
			if here {
				a.year = "covered"
			}
			blank = append(blank, a)
		}
		out = append(out, a)
	}
	pods.mu.Unlock()
	for _, a := range blank {
		a.pic = a.picture()
		a.art = columns(a.pic)
		j.pageOf = -1
	}
	return
}

// playable are the songs of an album, or the episodes that are here.
func (a *album) playable() (out []track) {
	if a.show == nil {
		return a.tracks
	}
	for _, t := range a.tracks {
		if t.path != "" {
			out = append(out, t)
		}
	}
	return
}

// upNext is the first episode that was not heard yet, of those that are here if there is one.
func upNext(ts []track) int {
	pods.mu.Lock()
	defer pods.mu.Unlock()
	next := func(t track) bool { return t.ep != nil && !t.ep.Done }
	at := slices.IndexFunc(ts, func(t track) bool { return next(t) && t.path != "" })
	if at < 0 {
		at = slices.IndexFunc(ts, next)
	}
	return max(at, 0)
}

// find puts back what was on when Encore closed.
func (j *jukebox) find(path string, pos float64, all bool) {
	if path == "" {
		return
	}
	for shelf, r := range [...]rack{{j.albums, 0}, j.racks[shelfPods]} {
		for i, a := range r.albums {
			q := a.playable()
			at := indexOf(q, path)
			if at < 0 {
				continue
			}
			if all && shelf == shelfMusic {
				q = everySong(r.albums)
				at = indexOf(q, path)
			}
			j.flip(shelf)
			j.at, j.pos = i, float64(i)
			j.p.load(q, at, pos)
			return
		}
	}
}

func (j *jukebox) callPhone() {
	j.view, j.called = viewPhone, time.Now()
	if wifiNow() != "" { // the address stays for a while after it is gone
		j.phone = openPhonePage(lanAddress())
	}
}

func (j *jukebox) hangUp() {
	if j.view == viewPhone {
		j.phone.close()
		j.phone, j.view = nil, viewAlbums
	}
}

func (j *jukebox) emptyPods(img *image.RGBA) {
	centred(img, aquaTitle, ink, W/2, 350, "No podcasts yet")
	centred(img, aquaBody, inkSoft, W/2, 410, "Press L2 and scan the code with your phone")
	if s := podNews(); s != "" {
		centred(img, aquaBody, ink, W/2, 520, clip(aquaBody, s, W-120))
	}
	aquaHints(img, [][2]string{{"L2", "add shows"}, {"X", "check again"}, {"Y", "music"}})
}

// podNews is what is going on, or what went wrong.
func podNews() string {
	pods.mu.Lock()
	defer pods.mu.Unlock()
	switch {
	case len(pods.wanted) > 0:
		e, more := pods.wanted[0], ""
		if n := len(pods.wanted) - 1; n > 0 {
			more = fmt.Sprintf(", %d more", n)
		}
		title := e.Title
		if r := []rune(title); len(r) > 32 {
			title = strings.TrimSpace(string(r[:30])) + "..."
		}
		return fmt.Sprintf("Downloading %s  %d%%%s", title, e.pct, more)
	case pods.checking:
		return "Looking for new episodes"
	}
	return pods.trouble
}

func (j *jukebox) drawShow() *image.RGBA {
	img := image.NewRGBA(j.sky.Rect)
	copy(img.Pix, j.sky.Pix)
	a := j.albums[j.at]
	centred(img, aquaTitle, ink, W/2, 606, clip(aquaTitle, a.title, W-120))
	if a.tip != nil {
		centred(img, aquaBody, inkSoft, W/2, 648, clip(aquaBody, "Recommended:  "+a.tip.Note, W-80))
		aquaHints(img, [][2]string{{"A", "add this show"}, {"Y", "music"}, {"L2", "search on your phone"}})
		return img
	}
	line := podNews()
	if line == "" {
		here, open := 0, 0
		pods.mu.Lock()
		for _, e := range a.show.Episodes {
			if e.File != "" && !e.Done {
				here++
			}
			if !e.Done {
				open++
			}
		}
		pods.mu.Unlock()
		line = fmt.Sprintf("%d ready to play  ·  %d not heard", here, open)
	}
	centred(img, aquaBody, inkSoft, W/2, 648, clip(aquaBody, line, W-120))
	hs := [][2]string{{"A", "episodes"}, {"X", "check"}, {"Y", "music"}, {"L2", "add shows"}}
	if _, _, playing, loaded := j.p.now(); loaded {
		hs = append(hs, startHint(playing))
	}
	aquaHints(img, hs)
	return img
}

// drawEpisodes is the list of one show. What is bright is on the Brick.
func (j *jukebox) drawEpisodes() *image.RGBA {
	a := j.albums[j.at]
	if j.pageOf != j.at {
		j.pageOf = j.at
		j.page = image.NewRGBA(j.sky.Rect)
		copy(j.page.Pix, j.sky.Pix)
		at := image.Rect(40, 128, 340, 428)
		rounded(j.page, at.Inset(-3).Add(image.Pt(0, 4)), 3, tinted(20, 50, 90, 60), tinted(20, 50, 90, 80))
		draw.ApproxBiLinear.Scale(j.page, at, a.pic, a.pic.Rect, draw.Src, nil)
		listPanel(j.page)
	}
	img := image.NewRGBA(j.sky.Rect)
	copy(img.Pix, j.page.Pix)
	on, _, playing, loaded := j.p.now()
	action := "play"
	top := max(0, min(j.song-listRows/2, len(a.tracks)-listRows))
	for i := top; i < min(top+listRows, len(a.tracks)); i++ {
		t := a.tracks[i]
		pods.mu.Lock()
		e := *t.ep
		pods.mu.Unlock()
		here := t.path != ""
		r := image.Rect(372, 120+(i-top)*rowH, 988, 120+(i-top+1)*rowH)
		name, side := ink, inkSoft
		if !here {
			name = color.RGBA{116, 146, 174, 255}
			side = name
		}
		if i == j.song {
			gel(img, r.Inset(2), 14)
			name, side = white, white
			if !here {
				action = "download"
			}
			j.aboutEpisode(img, e)
		}
		y := r.Min.Y + 38
		switch {
		case loaded && on.ep == t.ep:
			playIcon(img, image.Rect(392, y-18, 408, y), side, !playing)
		case e.Done:
			strokes(img, 400, y-9, side, []stroke{{{8, 10}, {12, 14}, {20, 5}}}, nil)
		case here:
			c := aquaLow
			if i == j.song {
				c = white
			}
			rounded(img, image.Rect(394, y-15, 406, y-3), 6, c, c)
		}
		long := ""
		switch {
		case e.getting && e.pct > 0:
			long = fmt.Sprint(e.pct, "%")
		case e.getting:
			long = "waiting"
		case e.failed:
			long = "failed"
		case t.secs > 0:
			long = clock(t.secs)
		}
		w := softWidth(aquaSmall, long)
		text(img, soft(aquaSmall), side, 968-w, y, long)
		text(img, soft(aquaBody), name, 430, y, clip(aquaBody, t.title, 968-w-20-430))
	}
	if len(a.tracks) > listRows {
		scrollMark(img, image.Rect(989, 112+28, 993, 112+listRows*rowH+16-28), top, listRows, len(a.tracks))
	}
	if line := podNews(); line != "" {
		centred(img, aquaSmall, inkSoft, W/2, 682, clip(aquaSmall, line, W-120))
	}
	aquaHints(img, [][2]string{{"A", action}, {"B", "shows"}, {"X", "check"}, {"Y", "music"}, startHint(playing)})
	return img
}

// aboutEpisode writes the whole title under the cover, and how much is left.
func (j *jukebox) aboutEpisode(img *image.RGBA, e episode) {
	y := 470
	for i, l := range wrap(soft(aquaBody), e.Title, 304) {
		if i == 4 {
			break
		}
		text(img, soft(aquaBody), ink, 40, y, clip(aquaBody, l, 310))
		y += 33
	}
	about := ""
	if e.Date > 0 {
		about = time.Unix(e.Date, 0).Format("2 January 2006")
	}
	text(img, soft(aquaSmall), inkSoft, 40, y+6, about)
	left := ""
	switch {
	case e.Done:
		left = "Heard"
	case e.Pos > 0 && e.Secs > e.Pos:
		left = fmt.Sprintf("%d min left", int((e.Secs-e.Pos)/60)+1)
	case e.File == "":
		left = "Not on the Brick"
	}
	text(img, soft(aquaSmall), inkSoft, 40, y+36, left)
}

func listPanel(img *image.RGBA) {
	panel := image.Rect(364, 112, 996, 112+listRows*rowH+16)
	rounded(img, panel, 24, tinted(80, 125, 165, 130), tinted(80, 125, 165, 130))
	rounded(img, panel.Inset(1), 23, color.RGBA{250, 253, 255, 255}, color.RGBA{232, 243, 250, 255})
}
