package main

import (
	"context"
	"encoding/hex"
	"image"
	"image/color"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Settings inside music mode: Bluetooth and Wi-Fi, with the same commands NextUI uses.

func run(limit time.Duration, name string, args ...string) (string, error) {
	ctx, stop := context.WithTimeout(context.Background(), limit)
	defer stop()
	c := exec.CommandContext(ctx, name, args...)
	c.WaitDelay = time.Second // a daemon it started may hold the pipe
	b, err := c.Output()
	return string(b), err
}

// remember keeps a choice in NextUI's settings file, so it still holds after a restart.
func remember(key string, on bool) {
	f := filepath.Join(root, ".userdata/shared/minuisettings.txt")
	b, err := os.ReadFile(f)
	if err != nil {
		return
	}
	v := "0"
	if on {
		v = "1"
	}
	out := regexp.MustCompile(`(?m)^`+key+`=\d+`).ReplaceAll(b, []byte(key+"="+v))
	if os.WriteFile(f+".new", out, 0o644) == nil {
		os.Rename(f+".new", f)
	}
}

func daemon(name string) bool { _, err := run(2*time.Second, "pidof", name); return err == nil }

// ---- Bluetooth ----

const btScript = "/etc/bluetooth/bt_init.sh"

type btDevice struct {
	addr, name        string
	paired, connected bool
	bonded            bool // the key is kept for next time
}

func btctl(limit time.Duration, args ...string) string {
	out, _ := run(limit, "bluetoothctl", args...)
	return out
}

var btClass = regexp.MustCompile(`Class: 0x([0-9a-fA-F]+)`)

// parseDevice reads "bluetoothctl info". It says no to things that cannot play music.
func parseDevice(addr, info string) (d btDevice, ok bool) {
	d.addr = addr
	audio := strings.Contains(info, "Icon: audio")
	if m := btClass.FindStringSubmatch(info); m != nil {
		n, _ := strconv.ParseUint(m[1], 16, 32)
		audio = audio || n>>8&31 == 4
	}
	for _, l := range strings.Split(info, "\n") {
		switch k, v, _ := strings.Cut(strings.TrimSpace(l), ": "); k {
		case "Alias":
			d.name = strings.TrimSuffix(v, " - Find My")
		case "Paired":
			d.paired = v == "yes"
		case "Bonded":
			d.bonded = v == "yes"
		case "Connected":
			d.connected = v == "yes"
		}
	}
	return d, audio && d.name != "" && d.name != strings.ReplaceAll(addr, ":", "-")
}

// notAudio holds gadgets that have said what they are, so they are asked only once.
var notAudio sync.Map

func btDevices() (ds []btDevice) {
	for _, l := range strings.Split(btctl(4*time.Second, "devices"), "\n") {
		f := strings.SplitN(strings.TrimSpace(l), " ", 3)
		if len(f) < 3 || f[0] != "Device" || f[2] == strings.ReplaceAll(f[1], ":", "-") {
			continue // no name yet
		}
		if _, skip := notAudio.Load(f[1]); skip {
			continue
		}
		info := btctl(4*time.Second, "info", f[1])
		if d, ok := parseDevice(f[1], info); ok {
			ds = append(ds, d)
		} else if strings.Contains(info, "Class: ") || strings.Contains(info, "Icon: ") {
			notAudio.Store(f[1], true)
		}
	}
	rank := func(d btDevice) int {
		switch {
		case d.connected:
			return 0
		case d.paired:
			return 1
		}
		return 2
	}
	sort.SliceStable(ds, func(i, j int) bool { return rank(ds[i]) < rank(ds[j]) })
	return
}

// ---- Wi-Fi ----

type network struct {
	name          string // as wpa_cli prints it
	signal        int
	locked, saved bool
}

func wpa(args ...string) string {
	out, _ := run(6*time.Second, "wpa_cli", append([]string{"-p", "/etc/wifi/sockets", "-i", "wlan0"}, args...)...)
	return strings.TrimSpace(out)
}

func parseNetworks(scan, saved string) (ns []network) {
	known := map[string]bool{}
	for _, l := range strings.Split(saved, "\n")[1:] {
		if f := strings.Split(l, "\t"); len(f) > 1 {
			known[f[1]] = true
		}
	}
	at := map[string]int{}
	for _, l := range strings.Split(scan, "\n")[1:] {
		f := strings.SplitN(l, "\t", 5)
		if len(f) < 5 || strings.TrimSpace(f[4]) == "" || strings.Contains(f[3], "EAP") {
			continue
		}
		n := network{name: f[4], locked: strings.Contains(f[3], "WPA") || strings.Contains(f[3], "WEP"), saved: known[f[4]]}
		n.signal, _ = strconv.Atoi(f[2])
		if i, dup := at[n.name]; dup {
			ns[i].signal = max(ns[i].signal, n.signal)
			continue
		}
		at[n.name] = len(ns)
		ns = append(ns, n)
	}
	sort.SliceStable(ns, func(i, j int) bool { return ns[i].signal > ns[j].signal })
	return
}

func wifiNow() string { // the network in use, or ""
	st := "\n" + wpa("status")
	if !strings.Contains(st, "\nwpa_state=COMPLETED") {
		return ""
	}
	_, s, _ := strings.Cut(st, "\nssid=")
	s, _, _ = strings.Cut(s, "\n")
	return s
}

// ssidHex undoes wpa_cli's escapes, because a name given in hex can hold any character.
func ssidHex(printed string) string {
	s, err := strconv.Unquote(`"` + printed + `"`)
	if err != nil {
		s = printed
	}
	return hex.EncodeToString([]byte(s))
}

func savedID(name string) string {
	for _, l := range strings.Split(wpa("list_networks"), "\n") {
		if f := strings.Split(l, "\t"); len(f) > 1 && f[1] == name {
			return f[0]
		}
	}
	return ""
}

func join(n network, password string) string {
	id, added := savedID(n.name), false
	if id == "" {
		id, added = wpa("add_network"), true
		if _, err := strconv.Atoi(id); err != nil {
			return "Wi-Fi did not answer. Try again."
		}
		wpa("set_network", id, "ssid", ssidHex(n.name))
		if n.locked {
			wpa("set_network", id, "psk", `"`+password+`"`)
		} else {
			wpa("set_network", id, "key_mgmt", "NONE")
		}
	}
	wpa("select_network", id)
	ok := false
	for i := 0; i < 24 && !ok; i++ {
		time.Sleep(500 * time.Millisecond)
		ok = wifiNow() == n.name
	}
	if !ok && added {
		wpa("remove_network", id)
	}
	wpa("enable_network", "all") // select_network had switched the others off
	wpa("save_config")
	if !ok {
		if added && n.locked {
			return "Could not connect. Check the password."
		}
		return "Could not connect."
	}
	run(3*time.Second, "killall", "-USR2", "udhcpc") // drop the old address, ask for a new one
	run(3*time.Second, "killall", "-USR1", "udhcpc")
	return "Connected."
}

// ---- the screens ----

type row struct {
	name, note string
	do, del    func()
}

type setup struct {
	back *image.RGBA
	more func() // NextUI's own settings

	mu       sync.Mutex
	page     string // "", "Bluetooth" or "Wi-Fi"
	at       int
	busy     string
	note     string
	changed  bool
	btOn     bool
	devices  []btDevice
	looking  *exec.Cmd
	wifiOn   bool
	wifiName string
	networks []network
	typing   *keyboard
	round    int // goes up on every page change, to end that page's background work
}

func (s *setup) update(do func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	do()
	s.changed = true
}

// work runs one slow job beside the screen. Call it with the lock held.
func (s *setup) work(label string, job func() string) {
	if s.busy != "" {
		return
	}
	s.busy, s.note = label, ""
	go func() {
		msg := job()
		s.refresh()
		s.update(func() { s.busy, s.note = "", msg })
	}()
}

func (s *setup) refresh() {
	bt, wifi := daemon("bluetoothd"), daemon("wpa_supplicant")
	var ds []btDevice
	var ns []network
	name := ""
	if bt {
		ds = btDevices()
	}
	if wifi {
		name = wifiNow()
		ns = parseNetworks(wpa("scan_results"), wpa("list_networks"))
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.btOn != bt || s.wifiOn != wifi || s.wifiName != name || !slices.Equal(s.devices, ds) || !slices.Equal(s.networks, ns) {
		s.changed = true
	}
	s.btOn, s.devices, s.wifiOn, s.wifiName, s.networks = bt, ds, wifi, name, ns
}

// watch keeps the open page up to date. Call it with the lock held.
func (s *setup) watch() {
	s.round++
	round, page := s.round, s.page
	go func() {
		for i := 0; ; i++ {
			s.mu.Lock()
			over := s.round != round
			s.mu.Unlock()
			if over {
				return
			}
			if resting.Load() { // nobody is looking
				time.Sleep(time.Second)
				continue
			}
			if page == "Wi-Fi" && i%4 == 0 && daemon("wpa_supplicant") {
				wpa("scan")
			}
			s.refresh()
			time.Sleep(2500 * time.Millisecond)
		}
	}()
}

// look searches for new headphones for 30 seconds. Call it with the lock held.
func (s *setup) look() {
	if s.looking != nil || !s.btOn {
		return
	}
	c := exec.Command("bluetoothctl", "--timeout", "30", "scan", "on")
	if c.Start() != nil {
		return
	}
	s.looking = c
	go func() {
		c.Wait()
		s.update(func() { s.looking = nil })
	}()
}

// lookIfNew searches by itself only when no headphones are saved yet: saved ones cannot be
// reached during a search.
func (s *setup) lookIfNew() {
	if !slices.ContainsFunc(s.devices, func(d btDevice) bool { return d.paired }) {
		s.look()
	}
}

func (s *setup) stopLooking() {
	if s.looking != nil {
		s.looking.Process.Kill()
	}
}

func (s *setup) open(page string) {
	s.page, s.at, s.note = page, 0, ""
	s.watch()
	if page == "Bluetooth" {
		s.lookIfNew()
	}
}

func onOff(on bool) string {
	if on {
		return "On"
	}
	return "Off"
}

func (s *setup) flip(name, script string, on bool) func() {
	return func() {
		word, arg := "Turning on...", "start"
		if on {
			word, arg = "Turning off...", "stop"
			s.stopLooking()
			if name == "bluetooth" {
				forgetPhones()
			}
		}
		s.work(word, func() string {
			run(25*time.Second, script, arg)
			remember(name, !on)
			if name == "bluetooth" && !on {
				s.refresh()
				s.update(s.lookIfNew)
			}
			return ""
		})
	}
}

func (s *setup) rows() (rs []row) {
	switch s.page {
	case "":
		bt, wifi := onOff(s.btOn), onOff(s.wifiOn)
		for _, d := range s.devices {
			if d.connected {
				bt = d.name
			}
		}
		if s.wifiName != "" {
			wifi = s.wifiName
		}
		return []row{
			{"Bluetooth", bt, func() { s.open("Bluetooth") }, nil},
			{"Wi-Fi", wifi, func() { s.open("Wi-Fi") }, nil},
			{"More settings", "stops the music", s.more, nil},
		}
	case "Bluetooth":
		rs = append(rs, row{"Bluetooth", onOff(s.btOn), s.flip("bluetooth", btScript, s.btOn), nil})
		if !s.btOn {
			return
		}
		for _, d := range s.devices {
			r := row{name: d.name}
			switch {
			case d.connected:
				r.note = "Connected"
				r.do = func() {
					s.work("Disconnecting...", func() string { forgetPhones(); btctl(10*time.Second, "disconnect", d.addr); return "" })
				}
			case d.paired:
				r.note = "Saved"
				r.do = func() { s.stopLooking(); s.work("Connecting...", func() string { return btConnect(d) }) }
			default:
				r.note = "New"
				r.do = func() { s.stopLooking(); s.work("Pairing...", func() string { return btConnect(d) }) }
			}
			if d.paired {
				r.del = func() {
					s.work("Forgetting...", func() string { forgetPhones(); btctl(10*time.Second, "remove", d.addr); return "Forgotten." })
				}
			}
			rs = append(rs, r)
		}
		if s.looking == nil {
			rs = append(rs, row{"Find headphones", "", s.look, nil})
		}
	case "Wi-Fi":
		rs = append(rs, row{"Wi-Fi", onOff(s.wifiOn), s.flip("wifi", "/etc/wifi/wifi_init.sh", s.wifiOn), nil})
		if !s.wifiOn {
			return
		}
		for _, n := range s.networks {
			r := row{name: n.name}
			switch {
			case n.name == s.wifiName:
				r.note = "Connected"
			case n.saved:
				r.note = "Saved"
			case n.locked:
				r.note = "Password"
			default:
				r.note = "Open"
			}
			if n.name != s.wifiName {
				r.do = func() { s.work("Connecting...", func() string { return join(n, "") }) }
				if n.locked && !n.saved {
					r.do = func() { s.typing = &keyboard{net: n} }
				}
			}
			if n.saved {
				r.del = func() {
					s.work("Forgetting...", func() string {
						wpa("remove_network", savedID(n.name))
						wpa("save_config")
						return "Forgotten."
					})
				}
			}
			rs = append(rs, r)
		}
	}
	return
}

// endSearch stops every running search for Bluetooth devices, whoever started it.
func endSearch() {
	all, _ := filepath.Glob("/proc/[0-9]*/cmdline")
	for _, f := range all {
		if b, _ := os.ReadFile(f); isSearch(string(b)) {
			pid, _ := strconv.Atoi(filepath.Base(filepath.Dir(f)))
			syscall.Kill(pid, syscall.SIGTERM)
		}
	}
}

func isSearch(cmdline string) bool {
	args := strings.Split(strings.TrimRight(cmdline, "\x00"), "\x00")
	n := len(args)
	return n >= 3 && filepath.Base(args[0]) == "bluetoothctl" && args[n-2] == "scan" && args[n-1] == "on"
}

// btConnect connects headphones, pairing first if they are new.
func btConnect(d btDevice) string {
	state := func() btDevice {
		now, _ := parseDevice(d.addr, btctl(4*time.Second, "info", d.addr))
		return now
	}
	// The radio cannot search and call at once. NextUI's Settings leaves a search of a minute
	// behind when it closes, so end that one too.
	endSearch()
	for i := 0; i < 10 && strings.Contains(btctl(3*time.Second, "show"), "Discovering: yes"); i++ {
		time.Sleep(300 * time.Millisecond)
	}
	if !daemon("bluealsa") { // the sound service; without it headphones have nothing to connect to
		run(25*time.Second, btScript, "start")
	}
	// Headphones that are busy with a computer take about 5 seconds to answer, which is just when
	// the Brick gives up. Wait 10 (in steps of 0.625 ms).
	run(3*time.Second, "hciconfig", "hci0", "pageto", "16384")
	if !d.paired {
		// NextUI leaves this off, and then the key is thrown away when the headphones disconnect.
		btctl(4*time.Second, "pairable", "on")
		btctl(5*time.Second, "trust", d.addr)
		btctl(25*time.Second, "pair", d.addr)
		if now := state(); !now.paired {
			return "No luck. Is it in pairing mode?"
		} else if !now.bonded {
			btctl(10*time.Second, "remove", d.addr)
			return "Not saved. Start pairing mode again."
		}
	}
	btctl(20*time.Second, "connect", d.addr)
	if !state().connected { // a second try costs little and often works
		btctl(20*time.Second, "connect", d.addr)
	}
	if !state().connected {
		return "Could not connect. Is it switched on?"
	}
	// NextUI moves the sound on the connect signal, but on a first pairing it comes too early to
	// know that these are headphones. Connecting again gives it a second look.
	if !soundMoved() {
		btctl(10*time.Second, "disconnect", d.addr)
		time.Sleep(2 * time.Second)
		btctl(20*time.Second, "connect", d.addr)
		if !soundMoved() {
			return "Connected, but the sound did not move."
		}
	}
	return "Connected."
}

func soundMoved() bool {
	for range 6 {
		if address.MatchString(sink()) { // not a cable
			return true
		}
		time.Sleep(500 * time.Millisecond)
	}
	return false
}

// ---- drawing ----

const paneRow, paneRows = 76, 6

func pane(img *image.RGBA, title string, rows []row, at int, notesRight bool) {
	text(img, soft(aquaTitle), ink, 40, 61, title)
	show := min(len(rows), paneRows)
	panel := image.Rect(112, 120, 912, 120+paneRow*show+24)
	edge := tinted(80, 125, 165, 130)
	rounded(img, panel, 35, edge, edge) // the bar inside has 20, 15 further in
	rounded(img, panel.Inset(1), 34, color.RGBA{250, 253, 255, 255}, color.RGBA{232, 243, 250, 255})
	top := max(0, min(at-paneRows/2, len(rows)-paneRows))
	for i := top; i < top+show; i++ {
		r := image.Rect(124, 132+(i-top)*paneRow, 900, 132+(i-top+1)*paneRow)
		name, note := ink, inkSoft
		if i == at {
			gel(img, r.Inset(3), 20)
			name, note = white, white
		}
		y := r.Min.Y + 48
		if notesRight {
			long := clip(aquaBody, rows[i].note, 400)
			w := softWidth(aquaBody, long)
			text(img, soft(aquaBody), note, 872-w, y, long)
			text(img, soft(30), name, 154, y+1, clip(30, rows[i].name, 690-w))
		} else {
			text(img, soft(aquaTitle), name, 154, y+3, rows[i].name)
			text(img, soft(aquaBody), note, 460, y, rows[i].note)
		}
	}
	if len(rows) > paneRows {
		scrollMark(img, image.Rect(903, panel.Min.Y+38, 907, panel.Max.Y-38), top, show, len(rows))
	}
}

func (s *setup) draw() *image.RGBA {
	img := image.NewRGBA(s.back.Rect)
	copy(img.Pix, s.back.Pix)
	if s.typing != nil {
		s.typing.draw(img)
		return img
	}
	title := s.page
	if title == "" {
		title = "Settings"
	}
	rows := s.rows()
	pane(img, title, rows, s.at, true)
	softStatus(img, statusNow(), inkSoft)
	line := s.note
	if s.busy != "" {
		line = s.busy
	} else if line == "" && s.looking != nil && s.page == "Bluetooth" {
		line = "Looking for headphones. Put yours in pairing mode."
	} else if line == "" && s.page == "" {
		line = "Brightness: hold TrimUI, press volume"
	}
	centred(img, aquaBody, ink, W/2, 656, line)
	hs := [][2]string{{"A", "choose"}, {"B", "back"}}
	if s.at < len(rows) && rows[s.at].del != nil {
		hs = append(hs, [2]string{"X", "forget"})
	}
	aquaHints(img, hs)
	return img
}

// run shows the settings until the user leaves; it returns the key that ended it.
func (s *setup) run(in *input, scr *screen) int {
	in.repeat = true
	s.mu.Lock()
	s.open("")
	s.mu.Unlock()
	defer func() {
		in.repeat = false
		s.mu.Lock()
		s.round++
		s.stopLooking()
		s.typing = nil
		s.mu.Unlock()
	}()
	var shown status
	for first := true; ; first = false {
		st := statusNow()
		s.mu.Lock()
		s.at = max(0, min(s.at, len(s.rows())-1))
		if s.changed || first || st != shown {
			s.changed, shown = false, st
			scr.show(s.draw())
		}
		s.mu.Unlock()
		k := in.next(200 * time.Millisecond)
		if k == 0 {
			continue
		}
		if k == keyMenu || k == keyMode || k == keyPowerOff {
			return k
		}
		s.mu.Lock()
		if k == keySelect && s.typing == nil {
			s.mu.Unlock()
			return k
		}
		s.changed = true
		rows := s.rows()
		switch {
		case s.typing != nil:
			if done, ok := s.typing.press(k); done {
				t := s.typing
				s.typing = nil
				if ok {
					s.work("Connecting...", func() string { return join(t.net, t.text) })
				}
			}
		case k == keyUp:
			s.at--
		case k == keyDown:
			s.at++
		case k == keyA && s.at < len(rows) && rows[s.at].do != nil && s.busy == "":
			rows[s.at].do()
		case k == keyX && s.at < len(rows) && rows[s.at].del != nil && s.busy == "":
			rows[s.at].del()
		case k == keyB && s.page != "":
			s.stopLooking()
			s.open("")
		case k == keyB:
			s.mu.Unlock()
			return k
		}
		s.mu.Unlock()
	}
}

// ---- typing a password ----

var keyPages = [][4]string{
	{"1234567890", "qwertyuiop", "asdfghjkl-", "zxcvbnm_.@"},
	{"1234567890", "QWERTYUIOP", "ASDFGHJKL-", "ZXCVBNM_.@"},
	{"!\"#$%&'()*", "+,-./:;<=>", "?@[\\]^_`{|", "}~!?#$%&*+"},
}

type keyboard struct {
	net        network
	text       string
	page, x, y int
}

// press handles one key. done means the keyboard is finished with, ok that the text is wanted.
func (k *keyboard) press(key int) (done, ok bool) {
	switch key {
	case keyLeft:
		k.x = (k.x + 9) % 10
	case keyRight:
		k.x = (k.x + 1) % 10
	case keyUp:
		k.y = (k.y + 3) % 4
	case keyDown:
		k.y = (k.y + 1) % 4
	case keyA:
		if len(k.text) < 63 {
			k.text += keyPages[k.page][k.y][k.x : k.x+1]
		}
	case keyY:
		k.text += " "
	case keyX:
		k.page = (k.page + 1) % len(keyPages)
	case keyB:
		if k.text == "" {
			return true, false
		}
		k.text = k.text[:len(k.text)-1]
	case keyStart:
		if len(k.text) >= 8 { // the shortest Wi-Fi password there is
			return true, true
		}
	}
	return false, false
}

func (k *keyboard) draw(img *image.RGBA) {
	text(img, soft(aquaTitle), ink, 40, 61, clip(aquaTitle, k.net.name, 900))
	edge := tinted(80, 125, 165, 130)
	field := image.Rect(116, 120, 908, 196) // in line with the keys
	rounded(img, field, 16, edge, edge)
	rounded(img, field.Inset(2), 14, lcdTop, lcdLow)
	if k.text == "" {
		text(img, soft(aquaBody), lcdSoft, 140, 167, "Password, 8 letters or more")
	} else {
		s := k.text
		for softWidth(30, s) > 720 {
			s = s[1:]
		}
		x := text(img, soft(30), lcdInk, 140, 169, s)
		rounded(img, image.Rect(x+3, 142, x+6, 176), 1, lcdInk, lcdInk)
	}
	for y, line := range keyPages[k.page] {
		for x := range line {
			r := image.Rect(112+x*80, 226+y*100, 112+(x+1)*80, 226+(y+1)*100).Inset(4)
			c := ink
			if x == k.x && y == k.y {
				gel(img, r, 16)
				c = white
			} else {
				rounded(img, r, 16, edge, edge)
				rounded(img, r.Inset(1), 15, color.RGBA{252, 254, 255, 255}, color.RGBA{222, 236, 246, 255})
			}
			centred(img, aquaTitle, c, (r.Min.X+r.Max.X)/2, r.Min.Y+59, line[x:x+1])
		}
	}
	next := []string{"ABC", "symbols", "abc"}[k.page]
	aquaHints(img, [][2]string{{"A", "type"}, {"B", "delete"}, {"X", next}, {"Y", "space"}, {"Start", "connect"}})
}
