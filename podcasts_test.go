package main

import (
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// newsstand is a web server with two shows on it, and a card without any.
func newsstand(t *testing.T) (at string, sound []byte, hold chan bool) {
	strangerCard(t)
	pods = &podcasts{}
	tips := recommended
	recommended = nil
	t.Cleanup(func() { pods, recommended = &podcasts{}, tips })
	beep := filepath.Join(t.TempDir(), "beep.mp3")
	if err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "sine=duration=20", beep).Run(); err != nil {
		t.Skip("no ffmpeg")
	}
	sound, _ = os.ReadFile(beep)
	hold = make(chan bool)
	mux := http.NewServeMux()
	list := func(kind string, bad int) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprintf(w, `<?xml version="1.0" encoding="UTF-8"?><rss xmlns:itunes="http://www.itunes.com/dtds/podcast-1.0.dtd"><channel>
<title>x</title><itunes:author>Someone &amp; Co</itunes:author><itunes:type>%s</itunes:type><itunes:image href="http://%s/cover.png"/>`, kind, r.Host)
			for i := 6; i >= 1; i-- {
				file := "sound.mp3"
				if i == bad {
					file = "sorry.mp3"
				}
				fmt.Fprintf(w, `<item><title>Part %d: what/why? &amp;amp; how</title><guid><![CDATA[%s-%d]]></guid><pubDate>Wed, %02d Dec 2026 01:48:39 +0000</pubDate>
<itunes:duration>00:01:05</itunes:duration><enclosure url="http://%s/%s?x=1" type="audio/mpeg"/></item>`, i, kind, i, i, r.Host, file)
			}
			fmt.Fprint(w, `<item><title>only text</title></item></channel></rss>`)
		}
	}
	mux.HandleFunc("/daily", list("episodic", 5))
	mux.HandleFunc("/story", list("serial", 0))
	mux.HandleFunc("/slow", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `<rss><channel><item><title>Slow</title><guid>slow</guid><enclosure url="http://%s/slow.mp3" type="audio/mpeg"/></item></channel></rss>`, r.Host)
	})
	mux.HandleFunc("/slow.mp3", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", fmt.Sprint(len(sound)+600<<10))
		w.Write(make([]byte, 600<<10))
		w.(http.Flusher).Flush()
		hold <- true
		<-hold
		w.Write(sound)
	})
	mux.HandleFunc("/cover.png", func(w http.ResponseWriter, r *http.Request) { png.Encode(w, image.NewRGBA(image.Rect(0, 0, 900, 900))) })
	mux.HandleFunc("/sound.mp3", func(w http.ResponseWriter, r *http.Request) { w.Write(sound) })
	mux.HandleFunc("/sorry.mp3", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "<html>sorry</html>") })
	s := httptest.NewServer(mux)
	t.Cleanup(s.Close)
	return s.URL, sound, hold
}

func settle(t *testing.T) {
	t.Helper()
	for range 600 {
		if !pods.busy() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("still busy")
}

func follow(title, feed string) {
	pods.mu.Lock()
	pods.follow(show{Title: title, Feed: feed}, true)
	pods.mu.Unlock()
	pods.check()
}

func here(s *show) (out string) {
	for _, e := range s.Episodes {
		if e.File != "" {
			out += e.ID[len(e.ID)-1:]
		}
	}
	return
}

func TestPodcasts(t *testing.T) {
	at, _, _ := newsstand(t)
	b, _ := json.Marshal(apple{Shows: []show{{Title: "Story: one", Feed: at + "/story"}},
		Episodes: map[string]heard{"serial-1": {Done: true, At: 50}, "serial-2": {Pos: 7, At: 90}, "serial-4": {Done: true, At: 60}}})
	os.MkdirAll(podDir(), 0o755)
	os.WriteFile(appleFile(), b, 0o644)
	follow("Daily", at+"/daily")
	settle(t)
	daily, story := pods.shows[0], pods.shows[1]
	if len(daily.Episodes) != 6 || daily.By != "Someone & Co" || daily.Episodes[0].Title != "Part 6: what/why? & how" {
		t.Fatal(len(daily.Episodes), daily.By, daily.Episodes[0])
	}
	if got := here(daily); got != "64" { // 5 is not a recording
		t.Error("daily has", got)
	}
	if e := daily.Episodes[1]; !e.failed || e.getting || pods.trouble == "" {
		t.Error("the bad one:", e.failed, e.getting, pods.trouble)
	}
	if got := here(story); got != "235" { // after the one heard last, with its rest, but not 4
		t.Error("story has", got)
	}
	if e := story.Episodes[1]; e.Pos != 7 || e.Secs < 19 || e.Secs > 21 {
		t.Error("where it was left:", e.Pos, "of", e.Secs)
	}
	if left, _ := filepath.Glob(podDir() + "/*/*.part"); len(left) > 0 {
		t.Error("left over:", left)
	}

	// heard here later than on the phone: stays; the file goes at the next look
	story.Episodes[1].Done, story.Episodes[1].At = true, 200
	pods.check()
	settle(t)
	if got := here(story); got != "356" {
		t.Error("then story has", got)
	}
	pods.dirty = true
	pods.save()
	pods.load()
	if len(pods.shows) != 2 || here(pods.shows[1]) != "356" || !pods.shows[1].Episodes[1].Done {
		t.Error("not the same after a restart")
	}

	j := newJukebox(&player{})
	j.flip(shelfPods)
	page := make([]uint32, W*H)
	for _, j.view = range []int{viewAlbums, viewSongs} {
		j.refresh(status{})
		j.draw(page)
	}
	if ts := j.albums[1].tracks; upNext(ts) != 2 { // the second is heard, the third is here
		t.Error("next is", upNext(ts))
	}
	pods.drop(at + "/daily")
	j.restock()
	if len(j.albums) != 1 || exists(daily.dir()) || !exists(story.dir()) {
		t.Error("the wrong things are gone")
	}
}

func TestDropWhileDownloading(t *testing.T) {
	at, _, hold := newsstand(t)
	follow("Slow", at+"/slow")
	<-hold
	pods.drop(at + "/slow")
	hold <- true
	settle(t)
	if fs, _ := filepath.Glob(podDir() + "/*"); len(fs) > 0 || len(pods.shows) > 0 {
		t.Error("something stayed:", fs)
	}
}

// The show goes at the moment its file is to be made.
func TestDropBeforeTheFile(t *testing.T) {
	newsstand(t)
	e := &episode{ID: "x", URL: "http://127.0.0.1:1/x.mp3"}
	pods.mu.Lock()
	pods.shows = []*show{{Title: "Gone", Feed: "f", Episodes: []*episode{e}}}
	pods.want(e, true)
	pods.mu.Unlock()
	pods.drop("f")
	settle(t)
	if pods.trouble != "" || e.failed {
		t.Error("trouble about a show that was taken off:", pods.trouble)
	}
}

func TestRecommended(t *testing.T) {
	at, _, _ := newsstand(t)
	recommended = []*tip{{ID: "1", Title: "Daily", Note: "n", Feed: at + "/daily"}, {ID: "2", Title: "Story", Feed: at + "/story"}}
	j := &jukebox{shelf: shelfPods}
	j.news = -1
	j.restock()
	if len(j.albums) != 2 || j.albums[0].tip == nil || len(j.albums[0].playable()) != 0 {
		t.Fatal(len(j.albums))
	}
	j.at = 1
	follow("Story", at+"/story")
	settle(t)
	j.restock()
	if a := j.albums[j.at]; len(j.albums) != 2 || a.show == nil || a.title != "Story" || j.albums[1].tip == nil {
		t.Error("the added show should be the one in front, and no longer be recommended")
	}
	pods.drop(at + "/story")
	pods.mu.Lock()
	pods.follow(show{Title: "Story", Feed: at + "/story"}, false) // the computer's list still has it
	pods.mu.Unlock()
	pods.save()
	pods = &podcasts{}
	pods.load()
	pods.mu.Lock()
	pods.follow(show{Title: "Story", Feed: at + "/story"}, false)
	pods.mu.Unlock()
	if len(pods.shows) != 0 {
		t.Error("a show that was taken off came back")
	}
}

func TestHeardElsewhere(t *testing.T) {
	strangerCard(t)
	pods = &podcasts{}
	e := &episode{ID: "e", Pos: 10}
	a := &album{show: &show{}}
	a.tracks = []track{{path: "e", secs: 100, album: a, ep: e}}
	p := &player{}
	p.load(a.tracks, 0, 0)
	e.Pos, e.At = 50, time.Now().Unix()
	p.note()
	if e.Pos != 50 {
		t.Error("the paused player wrote its old place over the new one")
	}
	p.catchUp() // as play does
	if p.pos != 50 {
		t.Error("goes on at", p.pos)
	}
}

func TestAskedForFirst(t *testing.T) {
	p, es := &podcasts{working: true}, []*episode{{ID: "a"}, {ID: "b"}, {ID: "c"}, {ID: "d"}}
	for i, e := range es {
		p.want(e, i > 1)
	}
	p.want(es[0], true) // on its way already
	got := ""
	for _, e := range p.wanted {
		got += e.ID
	}
	if got != "adcb" {
		t.Error(got)
	}
}

func TestNoAnswer(t *testing.T) {
	newsstand(t)
	follow("Gone", "http://127.0.0.1:1/feed")
	settle(t)
	if pods.trouble == "" || len(pods.shows) != 1 {
		t.Error(pods.trouble, len(pods.shows))
	}
}

func TestEpisodePlaces(t *testing.T) {
	strangerCard(t)
	pods = &podcasts{}
	a := &album{show: &show{}}
	for i := range 4 {
		a.tracks = append(a.tracks, track{path: fmt.Sprint(i), secs: 100, album: a, ep: &episode{ID: fmt.Sprint(i)}})
	}
	a.tracks[1].ep.Pos, a.tracks[2].ep.Done = 40, true
	p := &player{shuffle: true, loop: loopAll}
	p.load(a.tracks, 0, 99) // it knows better
	if p.pos != 0 || p.at != 0 || &p.queue[0] != &a.tracks[0] {
		t.Fatal(p.pos, p.at)
	}
	p.seek(30)
	p.step(1)
	if p.at != 1 || p.pos != 40 || a.tracks[0].ep.Pos != 30 {
		t.Fatal(p.at, p.pos, a.tracks[0].ep.Pos)
	}
	if !p.over(true) || p.at != 3 || !a.tracks[1].ep.Done { // over the one that was heard
		t.Fatal("went to", p.at)
	}
	if p.over(true) || !a.tracks[3].ep.Done { // no round again
		t.Fatal("should have stopped")
	}
	p.note()
	if !a.tracks[3].ep.Done {
		t.Error("forgot that it was heard")
	}
	p.step(-3)
	if p.pos != 30 {
		t.Error("back to", p.pos)
	}
	if p.over(false); a.tracks[0].ep.Done {
		t.Error("a file that cannot be read was not heard")
	}
}

func TestFeedOddities(t *testing.T) {
	f, err := readFeed(strings.NewReader("<?xml version=\"1.0\" encoding=\"ISO-8859-1\"?><rss><channel><item><title>Caf\xe9 &nbsp; \n one</title><enclosure url=\" http://x/a.m4a \"/></item>" +
		"<item><title>film</title><enclosure url=\"http://x/b.mp4\" type=\"video/mp4\"/></item></channel></rss>"))
	es := f.episodes()
	if err != nil || len(es) != 1 || es[0].Title != "Café one" || es[0].ID != "http://x/a.m4a" || !strings.HasSuffix(es[0].fileName(), ".m4a") {
		t.Fatal(err, len(es), es)
	}
	for s, want := range map[string]float64{"01:56:46": 7006, "31:58": 1918, "1245": 1245, "": 0} {
		if seconds(s) != want {
			t.Error(s, seconds(s))
		}
	}
	for s, want := range map[string]string{`a/b: "c"?`: "a b c", "...": "Podcast", strings.Repeat("é", 90): strings.Repeat("é", 60)} {
		if safeName(s) != want {
			t.Error(s, safeName(s))
		}
	}
}

func TestPhonePage(t *testing.T) {
	at, _, _ := newsstand(t)
	p := openPhonePage("127.0.0.1")
	defer p.close()
	get := func(u string) int {
		r, err := http.Get(u)
		if err != nil {
			return 0
		}
		r.Body.Close()
		return r.StatusCode
	}
	if get(p.address) != 200 || get(p.address+"shows") != 200 {
		t.Error("no page")
	}
	u, _ := url.Parse(p.address)
	if get("http://"+u.Host+"/") != 404 || get("http://"+u.Host+"/shows") != 404 {
		t.Error("open to everyone")
	}
	for feed, want := range map[string]int{at + "/daily": 200, "file:///etc/passwd": 400} {
		if r, err := http.PostForm(p.address+"add", url.Values{"title": {"Daily"}, "feed": {feed}}); err != nil || r.StatusCode != want {
			t.Error(feed, err, r)
		}
	}
	settle(t)
	if len(pods.shows) != 1 || here(pods.shows[0]) != "64" {
		t.Error("the show did not come")
	}
	http.PostForm(p.address+"remove", url.Values{"feed": {at + "/daily"}})
	if len(pods.shows) != 0 {
		t.Error("the show did not go")
	}
	p.close()
	if get(p.address) != 0 {
		t.Error("still open")
	}
}
