// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"bytes"
	"fmt"
	"image/color"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/defaults"
	"github.com/Bananenbaas/commander/screen/internal/g703"
	"github.com/Bananenbaas/commander/screen/internal/mouse"
)

const removed = "\x00removed"

func oldDefaults(t *testing.T) map[string]string {
	t.Helper()
	dir := t.TempDir()
	taken := time.Date(2026, 11, 29, 17, 11, 5, 0, time.UTC)
	s := defaults.Builtin()
	if err := defaults.Save(dir, s, defaults.Info{Taken: taken, Version: "0.2.0", Kind: defaults.KindFound}); err != nil {
		t.Fatal(err)
	}
	if _, err := defaults.Replace(dir, s, defaults.Info{Taken: taken, Version: "0.3.0", Kind: defaults.KindFactory}); err != nil {
		t.Fatal(err)
	}
	m := mouse.Snapshot{
		Directory: bytes.Repeat([]byte{3}, g703.SectorSize),
		Sectors:   map[uint16][]byte{1: bytes.Repeat([]byte{7}, g703.SectorSize)},
	}
	if err := mouse.SaveDefaults(dir, m, mouse.Info{Taken: taken, Version: "0.3.0", Source: mouse.SourceMouse}); err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for rel, data := range snapshot(t, dir) {
		rel = strings.TrimPrefix(strings.TrimPrefix(rel, "devices/"), "kb7/")
		out[rel] = data
	}
	return out
}

func realOldFiles(t *testing.T, change map[string]string) map[string]string {
	t.Helper()
	img := func(r, g, b uint8) string { return string(pngBytes(t, color.NRGBA{R: r, G: g, B: b, A: 0xFF})) }
	files := oldDefaults(t)
	for rel, text := range map[string]string{
		"backup/games-desktop-20261201-101500.toml":        "name = \"Desktop\"\n[devices]\nkb7 = 0\n",
		"backup/kb7-3-20261115-080000.toml":                "profile = 3\n",
		"backup/kb7-profiles-testy-20261202-090000-2.toml": "[[button]]\npage = 1\nposition = 0\nsymbol = \"symbols/gear.png\"\naction = [\"A\"]\n",
		"backup/sc-20261116-070000.toml":                   "profile = 1\nname = \"SC\"\n",
		"displaypad/desktop.toml":                          "# The desk.\n[[button]]\nposition = 0\ntitle = \"Mail\"\naction = [\"M\"]\n",
		"displaypad/starcitizen.toml":                      "[[button]]\nposition = 3\npicture = 'displaypad\\icons\\x.png' # small\naction = [\"N\"]\n",
		"displaypad/settings.toml":                         "# At night.\nbrightness = 60\nlock_picture = \"displaypad/jy12.png\"\n",
		"games/desktop.toml":                               "# The default.\nname = \"Desktop\"\n\n[devices]\nkb7 = 0\n",
		"games/sc.toml":                                    "name = 'SC'   # short\nprogram = \"StarCitizen.exe\"\norder = 1\n\n[devices]\nkb7 = 1\n",
		"games/starcitizen.toml":                           "name = \"Star Citizen\"\nprogram = \"RSI Launcher.exe\"\norder = 2\n[devices]\nkb7 = 2\n",
		"games/testy.toml":                                 "name = \"Testy\"\nprogram = \"testy.exe\"\norder = 3\n[devices]\nkb7 = 3\n",
		"kb7/profiles/desktop.toml":                        "[[button]]\npage = 1\nposition = 0\ntitle = \"Mail\"\naction = [\"M\"]\n",
		"kb7/profiles/sc.toml": "# Flying.\n[[button]]\npage = 1\nposition = 0\ntitle = 'Gear'\nsymbol = 'symbols\\gear.png'\naction = [\"N\"]\n\n" +
			"[[button]]\npage = 1\nposition = 1\npicture = \"pictures/jy12.png\"\naction = [\"B\"]\n",
		"kb7/profiles/testy.toml":            "",
		"kb7/settings.toml":                  "[screen]\noff_after = 10\n",
		"kept/elite/games/elite.toml":        "name = \"Elite\"\nprogram = \"elite.exe\"\n[devices]\nkb7 = 4\n",
		"kept/elite/kb7/profiles/elite.toml": "[[button]]\npage = 1\nposition = 0\nsymbol = \"symbols/gear.png\"\naction = [\"E\"]\n",
		"kept/elite/displaypad/elite.toml":   "[[button]]\nposition = 0\npicture = \"displaypad/jy12.png\" # mine\naction = [\"E\"]\n",
		"plugins/settings.toml":              "[clock]\non = true\n",
		"plugins/clock/plugin.toml":          "name = \"Clock\"\n",
		"profiles/settings.toml":             "# Which one.\ndefault = \"games/sc.toml\"\n",
	} {
		files[rel] = strings.ReplaceAll(text, "\n", "\r\n")
	}
	files[".kb7screen-state.json"] = "{\"state\": \"managed\"}\n"
	files["backgrounds/dusk.png"] = img(10, 20, 30)
	files["backgrounds/stars.png"] = img(1, 2, 3)
	files["displaypad/jy12.png"] = img(200, 0, 0)
	files["displaypad/icons/x.png"] = img(0, 200, 0)
	files["pictures/jy12.png"] = img(0, 0, 200)
	files["symbols/gear.png"] = img(9, 9, 9)
	return changed(files, change)
}

func changed(files, change map[string]string) map[string]string {
	out := maps.Clone(files)
	for rel, data := range change {
		if data == removed {
			delete(out, rel)
		} else {
			out[rel] = data
		}
	}
	return out
}

func realOldFolder(t *testing.T, change map[string]string) string {
	t.Helper()
	return folder(t, realOldFiles(t, change))
}

func planOf(t *testing.T, dir string) (*conversion, []string) {
	t.Helper()
	before := snapshot(t, dir)
	var log []string
	c := &conversion{w: newWriter(dir), logf: func(format string, a ...any) { log = append(log, fmt.Sprintf(format, a...)) }}
	if err := c.plan(); err != nil {
		t.Fatal(err)
	}
	sameTree(t, "after the plan", snapshot(t, dir), before)
	return c, log
}

func planLines(c *conversion) []string {
	var out []string
	for _, m := range c.moves {
		line := m.from + " -> " + m.to
		if !m.put {
			line += " (nothing to put)"
		}
		if m.keep {
			line += " (stays)"
		}
		out = append(out, line)
	}
	return out
}

func sameTree(t *testing.T, what string, got, want map[string]string) {
	t.Helper()
	for rel, data := range want {
		if have, ok := got[rel]; !ok {
			t.Errorf("%s: %s is not there", what, rel)
		} else if have != data {
			t.Errorf("%s: %s = %.200q, want %.200q", what, rel, have, data)
		}
	}
	for rel := range got {
		if _, ok := want[rel]; !ok {
			t.Errorf("%s: %s is there", what, rel)
		}
	}
}

func carryOut(t *testing.T, c *conversion, stop int) (finished bool) {
	t.Helper()
	write := func(rel string, data []byte) {
		p := c.w.abs(rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		mustWrite(t, p, data)
	}
	next := func() bool {
		stop--
		return stop != -1
	}
	stop = max(stop, -1)
	if stop == -1 {
		stop = 1 << 30
	}
	copied := map[string]bool{}
	for rel := range c.copies {
		copied[rel] = true
	}
	old := append([]Write{}, c.roots...)
	for _, m := range c.moves {
		old = append(old, Write{Rel: m.from, Data: m.old})
	}
	for _, w := range old {
		if copied[w.Rel] {
			continue
		}
		copied[w.Rel] = true
		if !next() {
			return false
		}
		write(c.into+"/"+w.Rel, w.Data)
	}
	for _, m := range c.moves {
		if m.put {
			if !next() {
				return false
			}
			write(m.to, m.new)
		}
	}
	gone := map[string]bool{}
	for _, m := range c.moves {
		if m.keep || gone[m.from] {
			continue
		}
		gone[m.from] = true
		if !next() {
			return false
		}
		if err := os.Remove(c.w.abs(m.from)); err != nil {
			t.Fatal(err)
		}
	}
	for _, link := range c.links {
		if !next() {
			return false
		}
		if err := os.Remove(c.w.abs(link)); err != nil {
			t.Fatal(err)
		}
	}
	return true
}

type outcome struct {
	dir    string
	tree   map[string]string
	copied map[string]string
	log    string
}

const firstCopy = "backup/changed/before-conversion"

func outcomeOf(t *testing.T, dir string, log []string) outcome {
	t.Helper()
	if old, err := IsOldFolder(dir, nil); err != nil || old {
		t.Errorf("IsOldFolder after the conversion = %v, %v", old, err)
	}
	o := outcome{dir: dir, tree: map[string]string{}, copied: map[string]string{}, log: strings.Join(log, "\n")}
	for rel, data := range snapshot(t, dir) {
		if in, ok := strings.CutPrefix(rel, firstCopy+"/"); ok {
			o.copied[in] = data
		} else {
			o.tree[rel] = data
		}
	}
	return o
}

func convertAll(t *testing.T, files map[string]string) outcome {
	t.Helper()
	dir := folder(t, files)
	if old, err := IsOldFolder(dir, nil); err != nil || !old {
		t.Fatalf("IsOldFolder = %v, %v", old, err)
	}
	c, log := planOf(t, dir)
	for _, step := range []func() error{c.copyOld, c.putNew, c.removeOld} {
		if err := step(); err != nil {
			t.Fatal(err)
		}
	}
	o := outcomeOf(t, dir, log)
	for rel, data := range o.copied {
		if files[rel] != data {
			t.Errorf("the copy of %s differs", rel)
		}
	}
	for rel, data := range files {
		if o.tree[rel] != data && o.copied[rel] != data {
			t.Errorf("%s is neither in its place nor in the copy", rel)
		}
	}
	return o
}
