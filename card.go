package main

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

var trackEnd = regexp.MustCompile(`\s*\(Track \d+\)$`)

// cardFiles lists what can be played, as paths under Roms. A game in a folder with a .m3u or .cue
// of the same name is that one file, as in NextUI, and the parts a .cue belongs to are left out.
func cardFiles() (out []string) {
	roms := filepath.Join(root, "Roms")
	filepath.WalkDir(roms, func(p string, d os.DirEntry, err error) error {
		if err != nil || p == roms {
			return nil
		}
		rel, _ := filepath.Rel(roms, p)
		if d.IsDir() {
			if strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			for _, ext := range []string{".m3u", ".cue"} {
				if one := filepath.Join(rel, d.Name()+ext); strings.Contains(rel, "/") && exists(filepath.Join(roms, one)) {
					out = append(out, one)
					return filepath.SkipDir
				}
			}
			return nil
		}
		ext := strings.ToLower(filepath.Ext(p))
		stem := strings.TrimSuffix(p, filepath.Ext(p))
		switch {
		case strings.HasPrefix(d.Name(), "."), !strings.Contains(rel, "/"), d.Name() == "neogeo.zip":
		case slices.Contains([]string{".txt", ".sav", ".srm", ".sub", ".ccd", ".xml", ".disabled"}, ext):
		case (ext == ".bin" || ext == ".img") && (exists(stem+".cue") || exists(trackEnd.ReplaceAllString(stem, "")+".cue")):
		default:
			out = append(out, rel)
		}
		return nil
	})
	return
}

// wholeCard suggests every game on the card. L2/R2 go through the systems. The games that
// games.txt knows keep their name and line of text, whatever their files are called.
func wholeCard() (gs []game) {
	key := func(folder, title string) string { return tag(folder) + "|" + strings.ToLower(title) }
	known := map[string]game{}
	for _, l := range strings.Split(gamesTxt, "\n") {
		if p := strings.Split(l, "|"); len(p) == 4 && !strings.HasPrefix(l, "#") {
			g := game{p[0], p[1], p[2], p[3]}
			known[key(g.folder(), g.title)] = g
			known[key(g.folder(), cleanTitle(filepath.Base(g.path)))] = g
		}
	}
	seen := map[string]bool{}
	for _, rel := range cardFiles() {
		g := game{path: rel, title: cleanTitle(filepath.Base(rel))}
		if k, ok := known[key(g.folder(), g.title)]; ok {
			g.title, g.hook = k.title, k.hook
		}
		k := key(g.folder(), g.title)
		if seen[k] || !strings.Contains(g.folder(), " (") || !exists(emulator(g.folder())) {
			continue
		}
		seen[k] = true
		g.genre = g.system()
		gs = append(gs, g)
	}
	return
}
