package main

import (
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"image/draw"
	"io"
	"maps"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"rsc.io/qr"
)

// Adding shows from a phone: the Brick shows a QR code, and serves the page it opens. The page
// works only while the code is on the screen, and only with the secret in its address.

//go:embed addshow.html
var addPage []byte

// A few shows to start with. They also stand at the end of the podcast shelf.
//
//go:embed recommended.json
var recommendedList []byte

type tip struct {
	ID    string `json:"id"` // Apple's number, to find the cover
	Title string `json:"title"`
	By    string `json:"by"`
	Note  string `json:"note"`
	Feed  string `json:"feed"`
}

func (t *tip) dir() string {
	return filepath.Join(root, ".userdata/shared/pick/recommended", t.ID)
}

var recommended = func() (ts []*tip) {
	if err := json.Unmarshal(recommendedList, &ts); err != nil {
		panic(err)
	}
	return
}()

// dress fetches the covers of the recommended shows, the first time the shelf is looked at on Wi-Fi.
func (p *podcasts) dress() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.dressing || time.Since(p.dressed) < time.Minute {
		return
	}
	bare := map[string]*tip{}
	for _, t := range recommended {
		if !exists(filepath.Join(t.dir(), "cover.jpg")) {
			bare[t.ID] = t
		}
	}
	p.dressed = time.Now()
	if len(bare) == 0 {
		p.dressed = p.dressed.Add(24 * time.Hour)
		return
	}
	p.dressing = true
	go func() {
		if wifiNow() != "" {
			found, _ := askApple("lookup", url.Values{"id": {strings.Join(slices.Collect(maps.Keys(bare)), ",")}}, "")
			for _, f := range found {
				t := bare[f["id"]]
				if t == nil || fetchCover(strings.Replace(f["art"], "100x100", "600x600", 1), filepath.Join(t.dir(), "cover.jpg")) != nil {
					continue
				}
				p.mu.Lock()
				p.news++
				p.mu.Unlock()
			}
		}
		p.mu.Lock()
		p.dressing = false
		p.mu.Unlock()
	}()
}

type phonePage struct {
	address string
	server  *http.Server
}

func lanAddress() string {
	i, err := net.InterfaceByName("wlan0")
	if err != nil {
		return ""
	}
	as, _ := i.Addrs()
	for _, a := range as {
		if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil {
			return n.IP.String()
		}
	}
	return ""
}

func openPhonePage(ip string) *phonePage {
	if ip == "" {
		return nil
	}
	l, err := net.Listen("tcp4", net.JoinHostPort(ip, "0"))
	if err != nil {
		return nil
	}
	secret := make([]byte, 6)
	rand.Read(secret)
	at := "/" + hex.EncodeToString(secret) + "/"
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+at+"{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Write(addPage)
	})
	mux.HandleFunc("GET "+at+"shows", func(w http.ResponseWriter, r *http.Request) {
		out := []map[string]string{}
		pods.mu.Lock()
		for _, s := range pods.shows {
			out = append(out, map[string]string{"title": s.Title, "by": s.By, "feed": s.Feed})
		}
		pods.mu.Unlock()
		reply(w, out)
	})
	mux.HandleFunc("GET "+at+"search", func(w http.ResponseWriter, r *http.Request) {
		found, err := askApple("search", url.Values{"media": {"podcast"}, "limit": {"25"}, "term": {r.FormValue("q")}}, r.FormValue("country"))
		if err != nil {
			http.Error(w, "no answer", http.StatusBadGateway)
			return
		}
		reply(w, found)
	})
	mux.HandleFunc("GET "+at+"recommended", func(w http.ResponseWriter, r *http.Request) { reply(w, recommended) })
	mux.HandleFunc("GET "+at+"popular", func(w http.ResponseWriter, r *http.Request) { reply(w, popular(r.FormValue("country"))) })
	mux.HandleFunc("POST "+at+"add", func(w http.ResponseWriter, r *http.Request) {
		s := show{Title: strings.TrimSpace(r.FormValue("title")), By: r.FormValue("by"), Feed: strings.TrimSpace(r.FormValue("feed"))}
		if id := r.FormValue("id"); s.Feed == "" && id != "" { // the charts do not say where a show is
			found, err := askApple("lookup", url.Values{"id": {id}}, r.FormValue("country"))
			if err != nil || len(found) == 0 {
				http.Error(w, "no answer", http.StatusBadGateway)
				return
			}
			s.Feed = found[0]["feed"]
		}
		if u, err := url.Parse(s.Feed); err != nil || u.Scheme != "http" && u.Scheme != "https" || s.Title == "" {
			http.Error(w, "not a show", http.StatusBadRequest)
			return
		}
		pods.mu.Lock()
		pods.follow(s, true)
		pods.mu.Unlock()
		pods.check()
	})
	mux.HandleFunc("POST "+at+"remove", func(w http.ResponseWriter, r *http.Request) {
		pods.drop(r.FormValue("feed"))
		pods.save()
	})
	p := &phonePage{"http://" + l.Addr().String() + at, &http.Server{Handler: mux}}
	go p.server.Serve(l)
	return p
}

func (p *phonePage) close() {
	if p != nil {
		p.server.Close()
	}
}

func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

// askApple searches the public directory, or looks up a number from the charts.
func askApple(what string, v url.Values, country string) (out []map[string]string, err error) {
	if isCountry(country) {
		v.Set("country", country)
	}
	body, _, end, err := fetch("https://itunes.apple.com/" + what + "?" + v.Encode())
	if err != nil {
		return nil, err
	}
	defer end()
	var a struct {
		Results []struct {
			CollectionID                                       int
			CollectionName, ArtistName, FeedURL, ArtworkURL100 string
		}
	}
	if err := json.NewDecoder(io.LimitReader(body, 4<<20)).Decode(&a); err != nil {
		return nil, err
	}
	out = []map[string]string{}
	for _, r := range a.Results {
		if r.FeedURL != "" {
			out = append(out, map[string]string{"title": r.CollectionName, "by": r.ArtistName, "feed": r.FeedURL, "art": r.ArtworkURL100, "id": strconv.Itoa(r.CollectionID)})
		}
	}
	return out, nil
}

func isCountry(s string) bool {
	return len(s) == 2 && strings.Trim(strings.ToLower(s), "abcdefghijklmnopqrstuvwxyz") == ""
}

// The charts: everything, then business, news, society, education, technology, history and science.
var charts = []string{"", "1321", "1489", "1324", "1304", "1318", "1487", "1533"}

var known = struct {
	sync.Mutex
	in map[string][]map[string]string
}{in: map[string][]map[string]string{}}

// popular are the shows in the charts of a country. The page suggests them while someone types,
// because Apple's search does not forgive a wrong letter.
func popular(country string) []map[string]string {
	if !isCountry(country) {
		country = "us"
	}
	country = strings.ToLower(country)
	known.Lock()
	defer known.Unlock()
	if out := known.in[country]; out != nil {
		return out
	}
	lists := make([][]map[string]string, len(charts))
	var wg sync.WaitGroup
	for i, genre := range charts {
		wg.Add(1)
		go func() {
			defer wg.Done()
			lists[i] = chart(country, genre)
		}()
	}
	wg.Wait()
	out, seen, missing := []map[string]string{}, map[string]bool{}, false
	for _, l := range lists {
		missing = missing || l == nil
		for _, s := range l {
			if !seen[s["id"]] {
				seen[s["id"]] = true
				out = append(out, s)
			}
		}
	}
	if !missing {
		known.in[country] = out
	}
	return out
}

func chart(country, genre string) (out []map[string]string) {
	at := "https://itunes.apple.com/" + country + "/rss/toppodcasts/limit=200/"
	if genre != "" {
		at += "genre=" + genre + "/"
	}
	body, _, end, err := fetch(at + "json")
	if err != nil {
		fmt.Fprintln(os.Stderr, "podcasts: chart", err)
		return nil
	}
	defer end()
	type label struct{ Label string }
	var a struct {
		Feed struct {
			Entry []struct {
				Name  label   `json:"im:name"`
				By    label   `json:"im:artist"`
				Image []label `json:"im:image"`
				ID    struct {
					Attributes struct {
						ID string `json:"im:id"`
					}
				}
			}
		}
	}
	if json.NewDecoder(io.LimitReader(body, 8<<20)).Decode(&a) != nil {
		return nil
	}
	out = []map[string]string{}
	for _, e := range a.Feed.Entry {
		s := map[string]string{"id": e.ID.Attributes.ID, "title": e.Name.Label, "by": e.By.Label}
		if n := len(e.Image); n > 0 {
			s["art"] = e.Image[n-1].Label
		}
		out = append(out, s)
	}
	return
}

// drawPhone shows the code, or what is missing for it.
func (j *jukebox) drawPhone() *image.RGBA {
	img := image.NewRGBA(j.sky.Rect)
	copy(img.Pix, j.sky.Pix)
	defer aquaHints(img, [][2]string{{"B", "back"}})
	if j.phone == nil {
		centred(img, aquaTitle, ink, W/2, 350, "Wi-Fi is off or not connected")
		centred(img, aquaBody, inkSoft, W/2, 410, "Press the TrimUI button, then Settings, then Wi-Fi")
		return img
	}
	code, err := qr.Encode(j.phone.address, qr.M)
	if err != nil {
		return img
	}
	n := 400 / (code.Size + 8) // with the quiet edge that readers need
	side := n * (code.Size + 8)
	panel := image.Rect(W/2-side/2, 124, W/2-side/2+side, 124+side)
	rounded(img, panel.Inset(-9), 24, tinted(80, 125, 165, 130), tinted(80, 125, 165, 130))
	rounded(img, panel.Inset(-8), 23, white, white)
	for y := range code.Size {
		for x := range code.Size {
			if code.Black(x, y) {
				at := panel.Min.Add(image.Pt((x+4)*n, (y+4)*n))
				draw.Draw(img, image.Rectangle{at, at.Add(image.Pt(n, n))}, image.Black, image.Point{}, draw.Src)
			}
		}
	}
	centred(img, 30, ink, W/2, 590, "Scan this with your phone to add shows")
	centred(img, aquaSmall, inkSoft, W/2, 630, "The phone must be on the same Wi-Fi: "+wifiShown(wifiNow()))
	shows := 0
	pods.mu.Lock()
	shows = len(pods.shows)
	pods.mu.Unlock()
	centred(img, aquaSmall, inkSoft, W/2, 664, fmt.Sprint(shows, " on the Brick"))
	return img
}

func wifiShown(name string) string { return clip(aquaSmall, name, 380) }
