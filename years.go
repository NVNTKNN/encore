package main

import (
	_ "embed"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Which year a game came out. eras/years.txt is from libretro-database, eras/more.txt was written
// by hand for games that it lacks. For the rest it is the middle of their console's life.

//go:embed eras/years.txt
var yearsTxt string

//go:embed eras/more.txt
var moreTxt string

var midLife = map[string]int{"A2600": 1982, "A5200": 1983, "A7800": 1988, "COLECO": 1983, "LYNX": 1991, "FC": 1989, "FDS": 1987,
	"SFC": 1994, "SUPA": 1994, "GB": 1994, "SGB": 1995, "GBC": 2000, "GBA": 2003, "MGBA": 2003, "N64": 1998, "NDS": 2007, "VB": 1995,
	"SG1000": 1984, "SMS": 1988, "MD": 1992, "SEGACD": 1993, "32X": 1995, "GG": 1992, "SS": 1996, "DC": 2000, "PCE": 1990, "PCECD": 1991,
	"NGP": 1999, "NGPC": 1999, "WS": 2001, "WSC": 2001, "PS": 1998, "PSP": 2007, "MSX": 1986, "C64": 1986, "FBN": 1993, "MAME": 1990, "P8": 2016}

var notGames = map[string]bool{"PORTS": true}

type yearBook struct {
	of  map[string]int // "<system>|<name>"
	any map[string]int // the first year of that name on any system
}

var years = sync.OnceValue(func() yearBook {
	b := yearBook{map[string]int{}, map[string]int{}}
	for i, txt := range []string{yearsTxt, moreTxt} {
		system := ""
		for _, l := range strings.Split(txt, "\n") {
			if strings.HasPrefix(l, "#") {
				system = l[1:]
				continue
			}
			f := strings.Fields(l)
			if len(f) < 2 {
				continue
			}
			y, _ := strconv.Atoi(f[0])
			for _, k := range f[1:] {
				b.of[system+"|"+k] = y
				if was := b.any[k]; i == 0 && (was == 0 || y < was) {
					b.any[k] = y
				}
			}
		}
	}
	return b
})

var (
	keyNumber  = regexp.MustCompile(`^(\d{3} |\d+\) )`)
	keyTail    = regexp.MustCompile(`\s*[(\[].*`)
	keyArticle = regexp.MustCompile(`^(.*), (the|a|an)\b`)
	keyFirst   = regexp.MustCompile(`^(the|a|an) `)
)

// yearKey is a name without everything that differs from list to list, the same as in eras/years.py.
func yearKey(name string) string {
	var b strings.Builder
	for _, r := range norm.NFKD.String(name) {
		if r < 128 {
			b.WriteRune(unicode.ToLower(r))
		}
	}
	s, _, _ := strings.Cut(keyTail.ReplaceAllString(keyNumber.ReplaceAllString(b.String(), ""), ""), " ~ ")
	s = keyArticle.ReplaceAllString(strings.TrimPrefix(s, "rpg "), "$1")
	s = strings.ReplaceAll(keyFirst.ReplaceAllString(s, ""), "&", "and")
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, s)
}

// year also says whether it is sure.
func (g game) year() (int, bool) {
	b, system, file := years(), tag(g.folder()), filepath.Base(g.path)
	keys := []string{yearKey(strings.TrimSuffix(file, filepath.Ext(file))), yearKey(g.title)}
	for _, k := range keys {
		if y := b.of[system+"|"+k]; y > 0 {
			return y, true
		}
	}
	mid := midLife[system]
	for _, k := range keys { // perhaps this one came out at about the same time
		if y := b.any[k]; y > 0 && len(k) > 3 && (mid == 0 || y >= mid-5 && y <= mid+5) {
			return y, false
		}
	}
	if mid == 0 {
		mid = 1995
	}
	return mid, false
}
