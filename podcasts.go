package main

import (
	"cmp"
	"context"
	"crypto/tls"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"hash/crc32"
	"html"
	"image"
	"image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"net/mail"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	_ "golang.org/x/crypto/x509roots/fallback" // the Brick has no list of whom to trust
	"golang.org/x/image/draw"
	"golang.org/x/text/encoding/htmlindex"
)

// Podcasts: downloaded over Wi-Fi to Podcasts/<show>/, to hear anywhere.

const (
	keepNew  = 3             // episodes of each show that are fetched by themselves
	keepFree = 1 << 30       // bytes of the card that stay free
	checkAll = 3 * time.Hour // between looks for new episodes
	stalled  = 30 * time.Second
)

type episode struct {
	ID, Title, URL string
	Date           int64 // unix time
	Secs           float64
	File           string  // its name in the show's folder, once it is here
	Pos            float64 // where to go on
	Done           bool
	At             int64 // when Pos or Done last changed

	getting bool
	pct     int
	failed  bool
}

type show struct {
	Title, By, Feed, Cover string
	Serial                 bool // to be heard from the first on
	Episodes               []*episode
}

func (s *show) dir() string { return filepath.Join(podDir(), safeName(s.Title)) }

type podcasts struct {
	mu       sync.Mutex // for everything here and in the episodes
	shows    []*show
	checked  time.Time
	checking bool
	again    bool // asked for while checking
	wanted   []*episode
	working  bool
	news     int    // goes up when there is something else to show
	trouble  string // what went wrong last
	dirty    bool
	on       func() *episode // the one in the player
	saving   sync.Mutex
	removed  []string // feeds that were taken off here, so that the computer does not bring them back
	dressing bool
	dressed  time.Time
}

var pods = &podcasts{}

func podDir() string { return filepath.Join(root, "Podcasts") }

func podFile() string { return filepath.Join(root, ".userdata/shared/pick/podcasts.json") }

func removedFile() string {
	return filepath.Join(root, ".userdata/shared/pick/podcasts-removed.json")
}

func (p *podcasts) load() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.shows, p.removed = nil, nil
	if b, err := os.ReadFile(removedFile()); err == nil {
		json.Unmarshal(b, &p.removed)
	}
	if b, err := os.ReadFile(podFile()); err == nil {
		json.Unmarshal(b, &p.shows)
	}
	for _, s := range p.shows {
		for _, e := range s.Episodes {
			if e.File != "" && !exists(filepath.Join(s.dir(), e.File)) {
				e.File = ""
			}
		}
	}
	p.news++
}

func (p *podcasts) save() {
	p.saving.Lock()
	defer p.saving.Unlock()
	p.mu.Lock()
	if !p.dirty {
		p.mu.Unlock()
		return
	}
	p.dirty = false
	b, _ := json.Marshal(p.shows)
	gone, _ := json.Marshal(p.removed)
	p.mu.Unlock()
	os.MkdirAll(filepath.Dir(podFile()), 0o755)
	put(podFile(), b)
	put(removedFile(), gone)
}

// put writes a file so that there is always a whole one.
func put(name string, b []byte) error {
	if err := os.WriteFile(name+".new", b, 0o644); err != nil {
		return err
	}
	return os.Rename(name+".new", name)
}

// changed is for use with the lock held.
func (p *podcasts) changed() { p.news++; p.dirty = true }

func (p *podcasts) busy() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.checking || p.working
}

func (p *podcasts) version() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.news
}

// watch looks for new episodes now and then, and for a new list from the computer.
func (p *podcasts) watch(mark func()) {
	var seen time.Time
	for i := 0; ; i++ {
		if st, err := os.Stat(appleFile()); err == nil && st.ModTime() != seen {
			seen = st.ModTime()
			if more := p.takeOver(); more && wifiNow() != "" {
				p.check()
			}
		}
		p.mu.Lock()
		due := len(p.shows) > 0 && time.Since(p.checked) > checkAll && !p.checking
		p.mu.Unlock()
		if i%6 == 0 && due && !resting.Load() && wifiNow() != "" {
			p.check()
		}
		if i%6 == 5 {
			mark()
			p.save()
		}
		time.Sleep(10 * time.Second)
	}
}

// takeOver uses the computer's list without asking the shows. It says whether there are new ones.
func (p *podcasts) takeOver() bool {
	a, wifi := readApple(), wifiNow() != ""
	p.mu.Lock()
	defer p.mu.Unlock()
	before := len(p.shows)
	for _, s := range a.Shows {
		p.follow(s, false)
	}
	for _, s := range p.shows {
		if a.apply(s.Episodes) {
			p.changed()
			for _, e := range s.newest() {
				if wifi {
					p.want(e, false)
				}
			}
		}
	}
	return len(p.shows) > before
}

// check reads the computer's list, asks every show for its episodes and fetches the newest.
func (p *podcasts) check() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.checking {
		p.again = true
		return
	}
	p.checking, p.trouble = true, ""
	p.news++
	go func() {
		for more := true; more; {
			p.checkOnce()
			p.save()
			p.mu.Lock()
			more = p.again
			p.again, p.checking = false, more
			p.news++
			p.mu.Unlock()
		}
	}()
}

func (p *podcasts) checkOnce() {
	apple := readApple()
	p.mu.Lock()
	for _, a := range apple.Shows {
		p.follow(a, false)
	}
	shows := slices.Clone(p.shows)
	for _, s := range shows {
		apple.apply(s.Episodes)
	}
	p.changed()
	p.mu.Unlock()
	var wg sync.WaitGroup
	failed := make([]error, len(shows))
	for i, s := range shows {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if failed[i] = p.refresh(s, apple); failed[i] != nil {
				time.Sleep(2 * time.Second)
				failed[i] = p.refresh(s, apple)
			}
		}()
	}
	wg.Wait()
	bad, name := 0, ""
	for i, err := range failed {
		if err != nil {
			fmt.Fprintln(os.Stderr, "podcasts:", shows[i].Title, err)
			bad, name = bad+1, shows[i].Title
		}
	}
	noWifi := bad > 0 && wifiNow() == ""
	p.mu.Lock()
	switch {
	case bad == 0:
	case noWifi:
		p.trouble = "No Wi-Fi. TrimUI button, then Settings"
	case bad == len(shows):
		p.trouble = "The shows did not answer. Try again with X"
	default:
		p.trouble = "No answer from " + name
	}
	if bad < len(shows) {
		p.checked = time.Now()
	}
	p.mu.Unlock()
	if noWifi {
		return
	}
	for _, s := range shows {
		p.tidy(s)
		p.mu.Lock()
		for _, e := range s.newest() {
			p.want(e, false)
		}
		p.mu.Unlock()
	}
}

// follow adds a show, unless it is there, or was taken off and nobody asks for it here.
// For use with the lock held.
func (p *podcasts) follow(s show, asked bool) {
	if asked {
		p.removed = slices.DeleteFunc(p.removed, func(f string) bool { return f == s.Feed })
	} else if slices.Contains(p.removed, s.Feed) {
		return
	}
	if s.Title == "" || s.Feed == "" || slices.ContainsFunc(p.shows, func(o *show) bool {
		return o.Feed == s.Feed || safeName(o.Title) == safeName(s.Title)
	}) {
		return
	}
	p.shows = append(p.shows, &show{Title: s.Title, By: s.By, Feed: s.Feed})
	slices.SortStableFunc(p.shows, func(a, b *show) int { return cmp.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title)) })
	p.changed()
}

// drop forgets a show and deletes what was downloaded of it.
func (p *podcasts) drop(feed string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for i, s := range p.shows {
		if s.Feed != feed {
			continue
		}
		p.shows = slices.Delete(slices.Clone(p.shows), i, i+1)
		p.wanted = slices.DeleteFunc(p.wanted, func(e *episode) bool { return slices.Contains(s.Episodes, e) })
		for _, e := range s.Episodes {
			if e.File != "" {
				os.Remove(filepath.Join(s.dir(), e.File))
			}
		}
		os.Remove(filepath.Join(s.dir(), "cover.jpg"))
		os.Remove(s.dir()) // stays if there is something else in it
		p.removed = append(p.removed, feed)
		p.changed()
		return
	}
}

// newest are the few to fetch: the latest that were not heard, or what follows the last one heard
// in a show with an order. For use with the lock held.
func (s *show) newest() (out []*episode) {
	from := 0
	if s.Serial {
		for i, e := range s.Episodes {
			if e.At > s.Episodes[from].At {
				from = i
			}
		}
	}
	for _, e := range s.Episodes[from:] {
		if !e.Done && len(out) < keepNew {
			out = append(out, e)
		}
	}
	return
}

// tidy deletes the files of episodes that were heard to the end, but not of the show that is on.
func (p *podcasts) tidy(s *show) {
	p.mu.Lock()
	on := p.on
	p.mu.Unlock()
	var now *episode
	if on != nil {
		now = on()
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if slices.Contains(s.Episodes, now) {
		return
	}
	for _, e := range s.Episodes {
		if e.Done && e.File != "" {
			os.Remove(filepath.Join(s.dir(), e.File))
			e.File = ""
			p.changed()
		}
	}
}

// ---- what the computer knows from Apple Podcasts: tools/apple-podcasts.py writes it ----

type apple struct {
	Shows    []show
	Episodes map[string]heard
}

type heard struct {
	Pos  float64
	Done bool
	At   int64
}

func appleFile() string { return filepath.Join(podDir(), "apple.json") }

func readApple() (a apple) {
	if b, err := os.ReadFile(appleFile()); err == nil {
		json.Unmarshal(b, &a)
	}
	return
}

// apply takes over what was heard elsewhere, where that is newer.
func (a apple) apply(es []*episode) (news bool) {
	for _, e := range es {
		if h, ok := a.Episodes[e.ID]; ok && h.At > e.At {
			e.Pos, e.Done, e.At, news = h.Pos, h.Done, h.At, true
		}
	}
	return
}

// ---- the web ----

// Every request has its own connection: one that is kept may have died while the Wi-Fi was away.
var web = &http.Client{Transport: &http.Transport{Proxy: http.ProxyFromEnvironment, ResponseHeaderTimeout: stalled,
	TLSHandshakeTimeout: stalled, DisableKeepAlives: true,
	TLSNextProto: map[string]func(string, *tls.Conn) http.RoundTripper{}}} // no HTTP/2, which shares them

type lively struct { // ends the transfer when nothing has come for a while
	io.Reader
	timer *time.Timer
}

func (l lively) Read(b []byte) (int, error) {
	n, err := l.Reader.Read(b)
	l.timer.Reset(stalled)
	return n, err
}

// fetch opens an address. Call end when done with it.
func fetch(address string) (body io.Reader, size int64, end func(), err error) {
	ctx, stop := context.WithCancel(context.Background())
	timer := time.AfterFunc(2*stalled, stop)
	req, err := http.NewRequestWithContext(ctx, "GET", address, nil)
	if err != nil {
		stop()
		return nil, 0, nil, err
	}
	req.Header.Set("User-Agent", "Encore (podcast player)")
	res, err := web.Do(req)
	if err != nil {
		stop()
		return nil, 0, nil, err
	}
	end = func() { timer.Stop(); stop(); res.Body.Close() }
	if res.StatusCode != http.StatusOK {
		end()
		return nil, 0, nil, errors.New(res.Status)
	}
	return lively{res.Body, timer}, res.ContentLength, end, nil
}

type feed struct {
	By     string `xml:"channel>author"`
	Type   string `xml:"channel>type"`
	Images []struct {
		Href string `xml:"href,attr"`
		URL  string `xml:"url"`
	} `xml:"channel>image"`
	Items []struct {
		Title    string `xml:"title"`
		GUID     string `xml:"guid"`
		Date     string `xml:"pubDate"`
		Duration string `xml:"duration"`
		Sound    struct {
			URL  string `xml:"url,attr"`
			Type string `xml:"type,attr"`
		} `xml:"enclosure"`
	} `xml:"channel>item"`
}

func readFeed(r io.Reader) (f feed, err error) {
	d := xml.NewDecoder(r)
	d.Strict, d.Entity = false, xml.HTMLEntity
	d.CharsetReader = func(name string, r io.Reader) (io.Reader, error) {
		if e, err := htmlindex.Get(name); err == nil {
			return e.NewDecoder().Reader(r), nil
		}
		return r, nil
	}
	err = d.Decode(&f)
	return
}

// episodes turns a feed into a list in the order to hear them.
func (f feed) episodes() (out []*episode) {
	seen := map[string]bool{}
	for _, it := range f.Items {
		if it.Sound.URL == "" || strings.HasPrefix(it.Sound.Type, "video") {
			continue
		}
		e := &episode{ID: cmp.Or(strings.TrimSpace(it.GUID), strings.TrimSpace(it.Sound.URL)), Title: strings.Join(strings.Fields(html.UnescapeString(it.Title)), " "),
			URL: strings.TrimSpace(it.Sound.URL), Secs: seconds(it.Duration)}
		if seen[e.ID] {
			continue
		}
		seen[e.ID] = true
		if t, err := mail.ParseDate(strings.TrimSpace(it.Date)); err == nil {
			e.Date = t.Unix()
		}
		out = append(out, e)
	}
	slices.SortStableFunc(out, func(a, b *episode) int { return cmp.Compare(b.Date, a.Date) })
	if f.serial() {
		slices.Reverse(out)
	}
	return
}

func (f feed) serial() bool { return strings.EqualFold(strings.TrimSpace(f.Type), "serial") }

// seconds reads 1:02:03, 62:03 or 3723.
func seconds(s string) (n float64) {
	for _, p := range strings.Split(strings.TrimSpace(s), ":") {
		v, _ := strconv.ParseFloat(p, 64)
		n = n*60 + v
	}
	return
}

// refresh brings one show up to date.
func (p *podcasts) refresh(s *show, a apple) error {
	body, _, end, err := fetch(s.Feed)
	if err != nil {
		return err
	}
	f, err := readFeed(io.LimitReader(body, 64<<20))
	end()
	if err != nil {
		return err
	}
	found := f.episodes()
	picture := ""
	for _, i := range f.Images {
		picture = cmp.Or(i.Href, i.URL, picture)
	}
	p.mu.Lock()
	known := map[string]*episode{}
	for _, e := range s.Episodes {
		known[e.ID] = e
	}
	for i, e := range found {
		if o := known[e.ID]; o != nil { // the same one, so that the player keeps it
			o.Title, o.URL, o.Date = e.Title, e.URL, e.Date
			if o.File == "" {
				o.Secs = e.Secs
			}
			found[i] = o
			delete(known, e.ID)
		}
	}
	for _, e := range s.Episodes { // gone from the feed but still on the card
		if known[e.ID] != nil && e.File != "" {
			found = append(found, e)
		}
	}
	a.apply(found)
	s.Episodes, s.Serial, s.By = found, f.serial(), cmp.Or(strings.TrimSpace(f.By), s.By)
	p.changed()
	cover := filepath.Join(s.dir(), "cover.jpg")
	old := s.Cover == picture && exists(cover)
	p.mu.Unlock()
	if picture == "" || old {
		return nil
	}
	if err := fetchCover(picture, cover); err != nil {
		fmt.Fprintln(os.Stderr, "podcasts: cover of", s.Title, err)
		return nil
	}
	p.mu.Lock()
	s.Cover = picture
	p.changed()
	p.mu.Unlock()
	return nil
}

var oneCover sync.Mutex // they are big: 3000 x 3000 takes 35 MB while it is made smaller

func fetchCover(address, to string) error {
	oneCover.Lock()
	defer oneCover.Unlock()
	body, _, end, err := fetch(address)
	if err != nil {
		return err
	}
	defer end()
	img, _, err := image.Decode(io.LimitReader(body, 32<<20))
	if err != nil {
		return err
	}
	small := image.NewRGBA(image.Rect(0, 0, 680, 680))
	draw.ApproxBiLinear.Scale(small, small.Rect, img, img.Bounds(), draw.Src, nil)
	os.MkdirAll(filepath.Dir(to), 0o755)
	f, err := os.Create(to + ".new")
	if err != nil {
		return err
	}
	err = jpeg.Encode(f, small, &jpeg.Options{Quality: 90})
	if cerr := f.Close(); err != nil || cerr != nil {
		os.Remove(to + ".new")
		return cmp.Or(err, cerr)
	}
	return os.Rename(to+".new", to)
}

// ---- downloads, one after another ----

// want puts an episode in the line, right behind the one that is coming if someone asked for it.
// For use with the lock held.
func (p *podcasts) want(e *episode, asked bool) {
	if e.File != "" || e.getting {
		return
	}
	e.getting, e.failed, e.pct = true, false, 0
	at := len(p.wanted)
	if asked {
		at = min(at, 1)
	}
	p.wanted = slices.Insert(p.wanted, at, e)
	p.news++
	if !p.working {
		p.working = true
		go p.work()
	}
}

func (p *podcasts) work() {
	for {
		p.mu.Lock()
		if len(p.wanted) == 0 {
			p.working = false
			p.news++
			p.mu.Unlock()
			return
		}
		e := p.wanted[0]
		var s *show
		for _, o := range p.shows {
			if slices.Contains(o.Episodes, e) {
				s = o
			}
		}
		p.mu.Unlock()
		var err error
		if s != nil {
			for try := range 3 {
				if err = p.get(s, e); err == nil || errors.Is(err, errFull) || errors.Is(err, errOther) {
					break
				}
				p.mu.Lock()
				dropped := !slices.Contains(p.wanted, e)
				p.mu.Unlock()
				if dropped { // its show was taken off
					err = nil
					break
				}
				fmt.Fprintln(os.Stderr, "podcasts:", e.Title, err)
				time.Sleep(time.Duration(try+1) * 2 * time.Second)
			}
		}
		p.mu.Lock()
		p.wanted = slices.DeleteFunc(p.wanted, func(o *episode) bool { return o == e })
		e.getting, e.failed = false, err != nil
		if errors.Is(err, errFull) {
			p.trouble = "The card is almost full"
		} else if err != nil {
			p.trouble = "A download did not finish"
		}
		p.changed()
		p.mu.Unlock()
		p.save()
	}
}

var (
	errFull  = errors.New("the card is almost full")
	errOther = errors.New("this is not a recording")
)

func roomFor(dir string, size int64) bool {
	var st syscall.Statfs_t
	return syscall.Statfs(dir, &st) != nil || int64(st.Bavail)*int64(st.Bsize)-size > keepFree
}

func (p *podcasts) get(s *show, e *episode) error {
	p.mu.Lock()
	name, dir, address := e.fileName(), s.dir(), e.URL
	p.mu.Unlock()
	body, size, end, err := fetch(address)
	if err != nil {
		return err
	}
	defer end()
	os.MkdirAll(dir, 0o755)
	if !roomFor(dir, max(size, 0)) {
		return errFull
	}
	part := filepath.Join(dir, name+".part")
	defer os.Remove(part)
	f, err := os.Create(part)
	if err != nil {
		return err
	}
	defer f.Close()
	buf, have := make([]byte, 256<<10), int64(0)
	for {
		n, err := io.ReadFull(body, buf)
		if _, werr := f.Write(buf[:n]); werr != nil {
			return werr
		}
		have += int64(n)
		p.mu.Lock()
		dropped := !slices.Contains(p.wanted, e)
		if pct := int(have * 100 / max(size, have, 1)); size > 0 && pct != e.pct {
			e.pct = pct
			p.news++
		}
		p.mu.Unlock()
		if dropped { // its show was taken off
			f.Close()
			os.Remove(part)
			os.Remove(dir)
			return nil
		}
		if err == io.EOF || err == io.ErrUnexpectedEOF && (size < 0 || have == size) {
			break
		} else if err != nil {
			return err
		}
		if size < 0 && !roomFor(dir, 0) {
			return errFull
		}
	}
	if err := f.Sync(); err != nil {
		return err
	}
	f.Close()
	t := track{path: part}
	t.read()
	if t.secs == 0 { // a page that says sorry, for example
		return errOther
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if !slices.Contains(p.wanted, e) {
		return nil
	}
	if err := os.Rename(part, filepath.Join(dir, name)); err != nil {
		return err
	}
	e.File, e.Secs = name, t.secs
	return nil
}

func (e *episode) fileName() string {
	ext := ".mp3"
	if u, err := url.Parse(e.URL); err == nil {
		if x := strings.ToLower(path.Ext(u.Path)); slices.Contains([]string{".m4a", ".aac", ".ogg", ".opus", ".mp4"}, x) {
			ext = x
		}
	}
	// the number keeps two with the same title apart
	return fmt.Sprintf("%s %s %08x%s", time.Unix(e.Date, 0).UTC().Format("2006-01-02"), safeName(e.Title), crc32.ChecksumIEEE([]byte(e.ID)), ext)
}

// safeName makes a name that any card can hold.
func safeName(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`/\:*?"<>|`, r) {
			return ' '
		}
		return r
	}, s)
	r := []rune(strings.Join(strings.Fields(s), " "))
	return cmp.Or(strings.Trim(string(r[:min(len(r), 60)]), ". "), "Podcast")
}
