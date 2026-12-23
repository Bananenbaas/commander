// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/layout"
)

const (
	gameDesktop = "name = \"Desktop\"\n[devices]\nkb7 = 0\n"
	gameSC      = "name = \"SC\"\nprogram = \"sc.exe\"\n[devices]\nkb7 = 1\n"
	gameElite   = "name = \"Elite\"\nprogram = \"elite.exe\"\n[devices]\nkb7 = 2\n"
	kb7Button   = "[[button]]\npage = 1\nposition = 0\ntitle = \"A\"\naction = [\"A\"]\n"
	padButton   = "[[button]]\nposition = 0\ntitle = \"A\"\naction = [\"A\"]\n"
)

func TestPlanOfARealFolder(t *testing.T) {
	files := realOldFiles(t, nil)
	c, log := planOf(t, folder(t, files))
	want := []string{
		"backgrounds/dusk.png -> media/backgrounds/dusk.png",
		"backgrounds/stars.png -> media/backgrounds/stars.png",
		"pictures/jy12.png -> media/pictures/jy12.png",
		"symbols/gear.png -> media/symbols/gear.png",
		"displaypad/icons/x.png -> media/pictures/icons/x.png",
		"displaypad/jy12.png -> media/pictures/jy12-2.png",
		"backup/games-desktop-20261201-101500.toml -> backup/changed/games-desktop-20261201-101500.toml",
		"backup/kb7-3-20261115-080000.toml -> backup/changed/kb7-3-20261115-080000.toml",
		"backup/kb7-profiles-testy-20261202-090000-2.toml -> backup/changed/kb7-profiles-testy-20261202-090000-2.toml",
		"backup/sc-20261116-070000.toml -> backup/changed/sc-20261116-070000.toml",
		"kept/elite/displaypad/elite.toml -> backup/deleted/elite/devices/displaypad/profiles/elite.toml",
		"kept/elite/kb7/profiles/elite.toml -> backup/deleted/elite/devices/kb7/profiles/elite.toml",
		"kept/elite/games/elite.toml -> backup/deleted/elite/profiles/elite.toml",
	}
	for _, dir := range []string{"defaults", "defaults/replaced-2026-11-29"} {
		set := []string{"names.bin"}
		for n := range 5 {
			for _, what := range []string{"buttons", "lights", "types"} {
				set = append(set, fmt.Sprintf("p%d-%s.bin", n, what))
			}
		}
		if _, ok := files[dir+"/screen.bin"]; ok {
			set = append(set, "screen.bin")
		}
		for _, name := range append(set, "defaults.toml") {
			want = append(want, dir+"/"+name+" -> devices/kb7/"+dir+"/"+name)
		}
	}
	want = append(want,
		"g703/defaults/directory.bin -> devices/g703/defaults/directory.bin",
		"g703/defaults/sector-0001.bin -> devices/g703/defaults/sector-0001.bin",
		"g703/defaults/defaults.toml -> devices/g703/defaults/defaults.toml",
		"displaypad/desktop.toml -> devices/displaypad/profiles/desktop.toml",
		"displaypad/settings.toml -> devices/displaypad/settings.toml",
		"displaypad/starcitizen.toml -> devices/displaypad/profiles/starcitizen.toml",
		"games/desktop.toml -> profiles/desktop.toml",
		"games/sc.toml -> profiles/sc.toml",
		"games/starcitizen.toml -> profiles/starcitizen.toml",
		"games/testy.toml -> profiles/testy.toml",
		"kb7/profiles/desktop.toml -> devices/kb7/profiles/desktop.toml",
		"kb7/profiles/sc.toml -> devices/kb7/profiles/sc.toml",
		"kb7/profiles/testy.toml -> devices/kb7/profiles/testy.toml",
		"kb7/settings.toml -> devices/kb7/settings.toml",
		"profiles/settings.toml -> settings.toml",
	)
	if got := planLines(c); !slices.Equal(got, want) {
		t.Errorf("plan:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if len(log) != 0 || len(c.roots) != 0 || len(c.links) != 0 || len(c.copies) != 0 || c.into != firstCopy {
		t.Errorf("log %q, roots %v, links %v, %d copies, into %s", log, c.roots, c.links, len(c.copies), c.into)
	}
	crlf := func(s string) string { return strings.ReplaceAll(s, "\n", "\r\n") }
	rewritten := map[string]string{
		"displaypad/starcitizen.toml": crlf("[[button]]\nposition = 3\npicture = \"media/pictures/icons/x.png\" # small\naction = [\"N\"]\n"),
		"displaypad/settings.toml":    crlf("# At night.\nbrightness = 60\nlock_picture = \"media/pictures/jy12-2.png\"\n"),
		"kb7/profiles/sc.toml": crlf("# Flying.\n[[button]]\npage = 1\nposition = 0\ntitle = 'Gear'\nsymbol = \"media/symbols/gear.png\"\naction = [\"N\"]\n\n" +
			"[[button]]\npage = 1\nposition = 1\npicture = \"media/pictures/jy12.png\"\naction = [\"B\"]\n"),
		"kept/elite/kb7/profiles/elite.toml": crlf("[[button]]\npage = 1\nposition = 0\nsymbol = \"media/symbols/gear.png\"\naction = [\"E\"]\n"),
		"kept/elite/displaypad/elite.toml":   crlf("[[button]]\nposition = 0\npicture = \"media/pictures/jy12-2.png\" # mine\naction = [\"E\"]\n"),
		"profiles/settings.toml":             crlf("# Which one.\ndefault = \"profiles/sc.toml\"\n"),
	}
	for _, m := range c.moves {
		if string(m.old) != files[m.from] {
			t.Errorf("%s: old is not what the file holds", m.from)
		}
		now, ok := rewritten[m.from]
		if !ok {
			now = files[m.from]
		}
		if string(m.new) != now {
			t.Errorf("%s: new = %q, want %q", m.from, m.new, now)
		}
		if m.at.IsZero() {
			t.Errorf("%s: no time", m.from)
		}
	}
}

func TestARealFolderLoadsAfterItsPlan(t *testing.T) {
	o := convertAll(t, realOldFiles(t, nil))
	cfg := loads(t, o.dir)
	if cfg.Desktop == nil || cfg.Desktop.Name != "SC" || len(cfg.Games) != 3 || len(cfg.Profiles) != 3 {
		t.Errorf("default %+v, games %+v, %d profiles", cfg.Desktop, cfg.Games, len(cfg.Profiles))
	}
	if kept := listKept(t, o.dir); len(kept) != 1 || kept[0].Name != "Elite" {
		t.Errorf("kept = %+v", kept)
	}
	if _, _, err := LoadKept(o.dir, "elite", false); err != nil {
		t.Error(err)
	}
	loads(t, o.dir)
}

func TestIsOldFolder(t *testing.T) {
	img := string([]byte{0x89, 'P', 'N', 'G'})
	for _, c := range []struct {
		name  string
		files map[string]string
		want  bool
	}{
		{"empty", nil, false},
		{"plugins only", map[string]string{"plugins/settings.toml": "[clock]\non = true\n", "plugins/clock/plugin.toml": "name = \"Clock\"\n"}, false},
		{"new", map[string]string{
			".kb7screen-state.json": "{}", "settings.toml": "default = \"profiles/sc.toml\"\n", "profiles/sc.toml": gameSC,
			"profiles/settings.toml": gameElite, "devices/kb7/settings.toml": "", "devices/kb7/profiles/sc.toml": kb7Button,
			"devices/kb7/defaults/defaults.toml": "x", "devices/displaypad/settings.toml": "", "media/pictures/x.png": img,
			"backup/changed/profiles-sc-20261201-101500.toml": gameSC, "backup/deleted/sc/profiles/sc.toml": gameSC,
		}, false},
		{"his own folders", map[string]string{
			"games/doom/doom.exe": "MZ", "games/readme.txt": "x", "games/list.toml": "[doom]\nyear = 1993\n", "games/empty.toml": "",
			"backup/letter.docx": "x", "backup/old.toml": "x = 1\n", "pictures/holiday.png": img, "fonts/a.ttf": "x",
			"kept/letters/a.txt": "x", "displaypad/manual.pdf": "x", "defaults/readme.txt": "x", "g703/notes.txt": "x", "kb7/manual.pdf": "x",
		}, false},
		{"root layouts only", map[string]string{"sc.toml": "profile = 1\n"}, false},
		{"root settings without a profile", map[string]string{"settings.toml": "name = \"SC\"\n"}, false},
		{"a game file", map[string]string{"games/sc.toml": gameSC}, true},
		{"a game file, other case", map[string]string{"Games/SC.TOML": gameSC}, true},
		{"the choice of the default", map[string]string{"profiles/settings.toml": "default = \"games/sc.toml\"\n"}, true},
		{"KB7 settings", map[string]string{"kb7/settings.toml": ""}, true},
		{"KB7 profile", map[string]string{"kb7/profiles/sc.toml": "broken ="}, true},
		{"a prepared rewrite", map[string]string{"kb7/.rewrite/ready": ""}, true},
		{"DisplayPad", map[string]string{"displaypad/sc.toml": padButton}, true},
		{"DisplayPad, something else", map[string]string{"displaypad/sc.toml": "x = 1\n"}, false},
		{"KB7 defaults", map[string]string{"defaults/defaults.toml": "x"}, true},
		{"rest", map[string]string{"defaults/rest": "asis\n"}, true},
		{"changed", map[string]string{"defaults/changed": ""}, true},
		{"owed", map[string]string{"defaults/owed": "save\n"}, true},
		{"G703 defaults", map[string]string{"g703/defaults/defaults.toml": "x"}, true},
		{"a deleted game profile", map[string]string{"kept/sc/games/sc.toml": gameSC}, true},
		{"a root layout called settings", map[string]string{"settings.toml": "profile = 2\n"}, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := folder(t, c.files)
			if got, err := IsOldFolder(dir, nil); err != nil || got != c.want {
				t.Errorf("IsOldFolder = %v, %v, want %v", got, err, c.want)
			}
			var seen []string
			all := func(rel string) bool { seen = append(seen, rel); return true }
			if got, err := IsOldFolder(dir, all); err != nil || got {
				t.Errorf("with every file skipped = %v, %v", got, err)
			}
			for _, rel := range seen {
				if _, ok := c.files[rel]; !ok {
					t.Errorf("skip was asked about %q", rel)
				}
			}
		})
	}
	if got, err := IsOldFolder(filepath.Join(t.TempDir(), "none"), nil); err != nil || got {
		t.Errorf("a folder that is not there: %v, %v", got, err)
	}
}

func TestNothingToMoveInANewFolder(t *testing.T) {
	for _, files := range []map[string]string{
		nil,
		{"plugins/settings.toml": "", "plugins/clock/plugin.toml": ""},
		{"settings.toml": "default = \"profiles/sc.toml\"\n", "profiles/sc.toml": gameSC, "devices/kb7/profiles/sc.toml": kb7Button, "media/pictures/x.png": "x"},
	} {
		if c, log := planOf(t, folder(t, files)); len(c.moves) != 0 || len(c.roots) != 0 || len(log) != 0 {
			t.Errorf("%v: moves %v, roots %v, log %q", keys(files), planLines(c), c.roots, log)
		}
	}
}

func TestUnknownFilesStay(t *testing.T) {
	own := map[string]string{
		"games/doom/doom.exe": "MZ", "games/readme.txt": "x", "backup/letter.docx": "x", "backup/old.toml": "x = 1\n",
		"pictures/notes.txt": "x", "pictures/2019/holiday.png": "x", "pictures/used/other.png": "x", "profiles/notes.txt": "x",
		"kept/loose.txt": "x", "previews/sc.png": "x", ".git/config": "x", "commander/log.txt": "x", "leftovers-1/games/sc.toml": gameElite,
	}
	files := changed(own, map[string]string{
		"games/desktop.toml":        gameDesktop,
		"kb7/profiles/desktop.toml": kb7Button + "[[button]]\npage = 1\nposition = 1\npicture = \"pictures/used/a.jpg\"\naction = [\"B\"]\n",
		"pictures/used/a.jpg":       "jpg",
	})
	o := convertAll(t, files)
	sameTree(t, "tree", o.tree, changed(own, map[string]string{
		"profiles/desktop.toml":             gameDesktop,
		"devices/kb7/profiles/desktop.toml": kb7Button + "[[button]]\npage = 1\nposition = 1\npicture = \"media/pictures/used/a.jpg\"\naction = [\"B\"]\n",
		"media/pictures/used/a.jpg":         "jpg",
	}))
	var want []string
	for _, rel := range []string{"games/doom", "games/readme.txt", "kept/loose.txt", "pictures/2019", "pictures/notes.txt", "pictures/used/other.png"} {
		want = append(want, "configuration folder: "+rel+" stays where it is, Commander does not know it")
	}
	if o.log != strings.Join(want, "\n") {
		t.Errorf("log:\n%s\nwant:\n%s", o.log, strings.Join(want, "\n"))
	}
}

func TestNewPlace(t *testing.T) {
	for _, c := range []struct{ rel, data, want string }{
		{"games/sc.toml", "", "profiles/sc.toml"},
		{"Games/SC.toml", "", "profiles/SC.toml"},
		{"games/sc.txt", "", ""},
		{"games/a/sc.toml", "", ""},
		{"profiles/settings.toml", "default = \"games/sc.toml\"\n", "settings.toml"},
		{"profiles/settings.toml", gameSC, ""},
		{"profiles/sc.toml", gameSC, ""},
		{"KB7/Profiles/sc.toml", "", "devices/kb7/profiles/sc.toml"},
		{"kb7/.rewrite/games/sc.toml", "", "devices/kb7/.rewrite/games/sc.toml"},
		{"defaults/rest", "", "devices/kb7/defaults/rest"},
		{"defaults/replaced-2026-11-29/names.bin", "", "devices/kb7/defaults/replaced-2026-11-29/names.bin"},
		{"g703/Defaults/directory.bin", "", "devices/g703/defaults/directory.bin"},
		{"displaypad/settings.toml", "", "devices/displaypad/settings.toml"},
		{"displaypad/sc.toml", "", "devices/displaypad/profiles/sc.toml"},
		{"displaypad/a/b.JPG", "", "media/pictures/a/b.JPG"},
		{"displaypad/notes.txt", "", "devices/displaypad/notes.txt"},
		{"displaypad/a/sc.toml", "", "devices/displaypad/a/sc.toml"},
		{"displaypad/profiles/sc.toml", "", ""},
		{"pictures/x.png", "", "media/pictures/x.png"},
		{"pictures/x.jpg", "", ""},
		{"pictures/a/x.png", "", ""},
		{"Symbols/x.png", "", "media/symbols/x.png"},
		{"backgrounds/x.jpeg", "", "media/backgrounds/x.jpeg"},
		{"fonts/x.otf", "", "media/fonts/x.otf"},
		{"fonts/x.png", "", ""},
		{"backup/sc-20261201-101500.toml", "", "backup/changed/sc-20261201-101500.toml"},
		{"backup/sc-20261201-101500-12.toml", "", "backup/changed/sc-20261201-101500-12.toml"},
		{"backup/sc.toml", "", ""},
		{"backup/changed/sc-20261201-101500.toml", "", ""},
		{"kept/sc/games/sc.toml", "", "backup/deleted/sc/profiles/sc.toml"},
		{"kept/sc/kb7/profiles/sc.toml", "", "backup/deleted/sc/devices/kb7/profiles/sc.toml"},
		{"kept/sc/displaypad/sc.toml", "", "backup/deleted/sc/devices/displaypad/profiles/sc.toml"},
		{"kept/sc/notes.txt", "", "backup/deleted/sc/notes.txt"},
		{"kept/notes.txt", "", ""},
		{"settings.toml", "profile = 2\n", "kb7-settings.toml"},
		{"settings.toml", "default = \"profiles/sc.toml\"\n", ""},
		{"sc.toml", "profile = 1\n", ""},
		{"devices/kb7/settings.toml", "", ""},
		{"plugins/settings.toml", "", ""},
	} {
		to, ok := newPlace(c.rel, []byte(c.data))
		if ok != (c.want != "") || ok && to != c.want {
			t.Errorf("newPlace(%q) = %q, %v, want %q", c.rel, to, ok, c.want)
		}
	}
}

func TestConversionClashes(t *testing.T) {
	padWith := func(picture string) string {
		return "[[button]]\nposition = 0\npicture = \"" + picture + "\"\naction = [\"A\"]\n"
	}
	wasThere := func(from, to string) string {
		return "configuration folder: " + from + " is not used, " + to + " was there already"
	}
	for _, c := range []struct {
		name  string
		files map[string]string
		want  map[string]string
		log   string
	}{
		{"a picture with the same bytes",
			map[string]string{"games/desktop.toml": gameDesktop, "pictures/a.png": "1", "media/pictures/a.png": "1"},
			map[string]string{"profiles/desktop.toml": gameDesktop, "media/pictures/a.png": "1"}, ""},
		{"pictures with one name",
			map[string]string{"displaypad/desktop.toml": padWith("displaypad/a.png"), "displaypad/a.png": "3", "pictures/a.png": "2", "pictures/a-2.png": "4", "media/pictures/a.png": "1"},
			map[string]string{"devices/displaypad/profiles/desktop.toml": padWith("media/pictures/a-4.png"), "media/pictures/a.png": "1", "media/pictures/a-2.png": "4", "media/pictures/a-3.png": "2", "media/pictures/a-4.png": "3"}, ""},
		{"a folder in the place of a picture",
			map[string]string{"games/desktop.toml": gameDesktop, "pictures/a.png": "1", "media/pictures/a.png/b.png": "2"},
			map[string]string{"profiles/desktop.toml": gameDesktop, "media/pictures/a-2.png": "1", "media/pictures/a.png/b.png": "2"}, ""},
		{"backups with one name",
			map[string]string{"games/desktop.toml": gameDesktop, "backup/sc-20261201-101500.toml": "old", "backup/changed/sc-20261201-101500.toml": "new"},
			map[string]string{"profiles/desktop.toml": gameDesktop, "backup/changed/sc-20261201-101500.toml": "new", "backup/changed/sc-20261201-101500-2.toml": "old"}, ""},
		{"deleted game profiles with one name",
			map[string]string{"kept/sc/games/sc.toml": gameSC, "kept/sc/kb7/profiles/sc.toml": kb7Button, "backup/deleted/sc/profiles/sc.toml": gameElite},
			map[string]string{"backup/deleted/sc/profiles/sc.toml": gameElite, "backup/deleted/sc-2/profiles/sc.toml": gameSC, "backup/deleted/sc-2/devices/kb7/profiles/sc.toml": kb7Button}, ""},
		{"a deleted game profile that is there in part",
			map[string]string{"kept/sc/games/sc.toml": gameSC, "kept/sc/kb7/profiles/sc.toml": kb7Button, "backup/deleted/sc/devices/kb7/profiles/sc.toml": kb7Button},
			map[string]string{"backup/deleted/sc/profiles/sc.toml": gameSC, "backup/deleted/sc/devices/kb7/profiles/sc.toml": kb7Button}, ""},
		{"other defaults",
			map[string]string{"defaults/defaults.toml": "old", "defaults/names.bin": "old", "defaults/screen.bin": "old", "defaults/rest": "asis\n",
				"devices/kb7/defaults/defaults.toml": "new", "devices/kb7/defaults/names.bin": "new"},
			map[string]string{"devices/kb7/defaults/defaults.toml": "new", "devices/kb7/defaults/names.bin": "new", "devices/kb7/defaults/rest": "asis\n"},
			wasThere("defaults/defaults.toml", "devices/kb7/defaults/defaults.toml") + "\n" +
				wasThere("defaults/names.bin", "devices/kb7/defaults/names.bin") + "\n" + wasThere("defaults/screen.bin", "devices/kb7/defaults/screen.bin")},
		{"unfinished defaults",
			map[string]string{"g703/defaults/defaults.toml": "old", "g703/defaults/directory.bin": "old",
				"devices/g703/defaults/directory.bin": "new", "devices/g703/defaults/sector-0001.bin": "new"},
			map[string]string{"devices/g703/defaults/defaults.toml": "old", "devices/g703/defaults/directory.bin": "old"}, ""},
		{"another file",
			map[string]string{"kb7/settings.toml": "[screen]\noff_after = 5\n", "devices/kb7/settings.toml": "[screen]\noff_after = 9\n"},
			map[string]string{"devices/kb7/settings.toml": "[screen]\noff_after = 9\n"},
			wasThere("kb7/settings.toml", "devices/kb7/settings.toml")},
		{"a picture named from the KB7's folder",
			map[string]string{"kb7/a.png": "1", "kb7/profiles/desktop.toml": "[[button]]\npage = 1\nposition = 0\nsymbol = \"kb7/a.png\"\naction = [\"A\"]\n"},
			map[string]string{"devices/kb7/a.png": "1", "devices/kb7/profiles/desktop.toml": "[[button]]\npage = 1\nposition = 0\nsymbol = \"devices/kb7/a.png\"\naction = [\"A\"]\n"}, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			o := convertAll(t, c.files)
			sameTree(t, "tree", o.tree, c.want)
			if o.log != c.log {
				t.Errorf("log:\n%s\nwant:\n%s", o.log, c.log)
			}
		})
	}
}

func settingsFolder() map[string]string {
	return map[string]string{
		"settings.toml":            "# The third.\nprofile = 2\nname = \"Two\"\n",
		"sc.toml":                  "profile = 1\n" + kb7Button,
		"games/desktop.toml":       gameDesktop,
		"games/settings.toml":      "name = \"Settings\"\nprogram = \"settings.exe\"\n",
		"profiles/settings.toml":   "default = \"games/desktop.toml\"\n",
		"displaypad/settings.toml": "brightness = 40\nlock_picture = \"displaypad/a.png\"\n" + padButton,
		"displaypad/a.png":         "1",
		"pictures/a.png":           "2",
	}
}

func TestAGameCalledSettings(t *testing.T) {
	o := convertAll(t, settingsFolder())
	brightness := int64(40)
	settings, err := (&layout.PadSettings{Brightness: &brightness, LockPicture: "media/pictures/a-2.png"}).Encode()
	if err != nil {
		t.Fatal(err)
	}
	buttons, err := (&layout.PadFile{Buttons: []layout.PadButton{{Position: 0, Title: "A", Action: []string{"A"}}}}).Encode()
	if err != nil {
		t.Fatal(err)
	}
	sameTree(t, "tree", o.tree, map[string]string{
		"settings.toml":                             "default = \"profiles/desktop.toml\"\n",
		"kb7-settings.toml":                         "# The third.\nprofile = 2\nname = \"Two\"\n",
		"sc.toml":                                   "profile = 1\n" + kb7Button,
		"profiles/desktop.toml":                     gameDesktop,
		"profiles/settings.toml":                    "name = \"Settings\"\nprogram = \"settings.exe\"\n",
		"devices/displaypad/settings.toml":          string(settings),
		"devices/displaypad/profiles/settings.toml": string(buttons),
		"media/pictures/a.png":                      "2",
		"media/pictures/a-2.png":                    "1",
	})
	sameTree(t, "copy", o.copied, settingsFolder())
	cfg := loads(t, o.dir)
	if !cfg.Legacy || len(cfg.Profiles) != 2 || len(cfg.Games) != 1 {
		t.Errorf("legacy %v, %d profiles, games %+v", cfg.Legacy, len(cfg.Profiles), cfg.Games)
	}
	c, _ := planOf(t, folder(t, settingsFolder()))
	lines := planLines(c)
	if want := []string{
		"settings.toml -> kb7-settings.toml (stays)",
		"profiles/settings.toml -> settings.toml (stays)",
		"games/settings.toml -> profiles/settings.toml",
	}; !slices.Equal(lines[len(lines)-3:], want) {
		t.Errorf("plan:\n%s", strings.Join(lines, "\n"))
	}
}

func TestRootSettings(t *testing.T) {
	old := "profile = 2\n"
	o := convertAll(t, map[string]string{"settings.toml": old})
	sameTree(t, "only a layout", o.tree, map[string]string{"kb7-settings.toml": old})
	o = convertAll(t, map[string]string{"settings.toml": "default = \"profiles/sc.toml\"\n", "games/sc.toml": gameSC, "profiles/settings.toml": "default = \"games/desktop.toml\"\n"})
	sameTree(t, "the new settings", o.tree, map[string]string{"settings.toml": "default = \"profiles/sc.toml\"\n", "profiles/sc.toml": gameSC})
	if !strings.Contains(o.log, "profiles/settings.toml is not used, settings.toml was there already") {
		t.Errorf("log: %s", o.log)
	}
}

func TestConversionIgnoresTheCaseOfFolders(t *testing.T) {
	o := convertAll(t, map[string]string{
		"Games/Desktop.toml": gameDesktop, "Symbols/Gear.png": "1", "KB7/Profiles/desktop.toml": "[[button]]\npage = 1\nposition = 0\nsymbol = \"symbols/Gear.png\"\naction = [\"A\"]\n",
	})
	sameTree(t, "tree", o.tree, map[string]string{
		"profiles/Desktop.toml": gameDesktop, "media/symbols/Gear.png": "1",
		"devices/kb7/profiles/desktop.toml": "[[button]]\npage = 1\nposition = 0\nsymbol = \"media/symbols/Gear.png\"\naction = [\"A\"]\n",
	})
	loads(t, o.dir)
}

func TestARewriteStoppedHalfWayIsConverted(t *testing.T) {
	prepared := map[string]string{
		"settings.toml": "profile = 0\n" + kb7Button, "sc.toml": "profile = 1\n" + kb7Button,
		"games/desktop.toml": gameDesktop, "games/sc.toml": gameSC,
		"kb7/.rewrite/games/desktop.toml": gameDesktop, "kb7/.rewrite/games/sc.toml": gameSC,
		"kb7/.rewrite/root-layouts.txt": "sc.toml\nsettings.toml\n", "kb7/.rewrite/ready": "",
	}
	for name, more := range map[string]map[string]string{
		"prepared": {"kb7/.rewrite/profiles/desktop.toml": kb7Button, "kb7/.rewrite/profiles/sc.toml": kb7Button},
		"in place": {"kb7/profiles/desktop.toml": kb7Button, "kb7/profiles/sc.toml": kb7Button},
	} {
		t.Run(name, func(t *testing.T) {
			o := convertAll(t, changed(prepared, more))
			if got := o.tree["devices/kb7/.rewrite/root-layouts.txt"]; got != "sc.toml\nkb7-settings.toml\n" {
				t.Errorf("root-layouts.txt = %q", got)
			}
			loads(t, o.dir)
			rewriteNow(t, o.dir, 0)
			cfg := loads(t, o.dir)
			if cfg.Legacy || len(cfg.Profiles) != 2 {
				t.Errorf("legacy %v, %d profiles", cfg.Legacy, len(cfg.Profiles))
			}
			for rel := range snapshot(t, o.dir) {
				if strings.HasPrefix(rel, "devices/kb7/.rewrite/") || rel == "sc.toml" || rel == "kb7-settings.toml" {
					t.Errorf("%s is still there", rel)
				}
			}
		})
	}
}

func TestBrokenFilesMoveUnchanged(t *testing.T) {
	broken := "symbol = \"symbols/a.png\"\nname ="
	o := convertAll(t, map[string]string{
		"games/desktop.toml": gameDesktop, "games/sc.toml": broken, "kb7/profiles/sc.toml": broken, "displaypad/settings.toml": broken,
	})
	sameTree(t, "tree", o.tree, map[string]string{
		"profiles/desktop.toml": gameDesktop, "profiles/sc.toml": broken,
		"devices/kb7/profiles/sc.toml": broken, "devices/displaypad/settings.toml": broken,
	})
}

func mixedFolder(change map[string]string) map[string]string {
	return changed(map[string]string{
		"profiles/desktop.toml":                    gameDesktop,
		"profiles/sc.toml":                         gameSC,
		"devices/kb7/profiles/sc.toml":             kb7Button,
		"devices/displaypad/profiles/desktop.toml": padButton,
		"games/elite.toml":                         gameElite,
		"kb7/profiles/elite.toml":                  "[[button]]\npage = 1\nposition = 0\npicture = \"pictures/a.png\"\naction = [\"A\"]\n",
		"displaypad/elite.toml":                    padButton,
		"pictures/a.png":                           "1",
	}, change)
}

func TestMixedFolder(t *testing.T) {
	own := map[string]string{
		"profiles/desktop.toml": gameDesktop, "profiles/sc.toml": gameSC, "devices/kb7/profiles/sc.toml": kb7Button,
		"devices/displaypad/profiles/desktop.toml": padButton, "media/pictures/a.png": "1",
	}
	elite := map[string]string{
		"devices/kb7/profiles/elite.toml":        "[[button]]\npage = 1\nposition = 0\npicture = \"media/pictures/a.png\"\naction = [\"A\"]\n",
		"devices/displaypad/profiles/elite.toml": padButton,
	}
	onSC := strings.Replace(gameElite, "kb7 = 2", "kb7 = 1", 1)
	named := strings.Replace(gameElite, "Elite", "sc", 1)
	choice := "default = \"games/elite.toml\"\n"
	for _, c := range []struct {
		name   string
		change map[string]string
		want   map[string]string
		log    []string
	}{
		{"it fits", nil, changed(elite, map[string]string{"profiles/elite.toml": gameElite}), nil},
		{"it fits and is the default", map[string]string{"profiles/settings.toml": choice},
			changed(elite, map[string]string{"profiles/elite.toml": gameElite, "settings.toml": "default = \"profiles/elite.toml\"\n"}), nil},
		{"the same KB7 profile", map[string]string{"games/elite.toml": onSC}, nil, []string{"games/elite.toml", "kb7/profiles/elite.toml", "displaypad/elite.toml"}},
		{"the same name", map[string]string{"games/elite.toml": named}, nil, []string{"games/elite.toml", "kb7/profiles/elite.toml", "displaypad/elite.toml"}},
		{"the default does not fit", map[string]string{"games/elite.toml": onSC, "profiles/settings.toml": choice}, nil,
			[]string{"games/elite.toml", "kb7/profiles/elite.toml", "displaypad/elite.toml", "profiles/settings.toml"}},
		{"another Desktop", map[string]string{"games/desktop.toml": strings.Replace(gameDesktop, "kb7 = 0", "kb7 = 3", 1), "kb7/profiles/desktop.toml": kb7Button},
			changed(elite, map[string]string{"profiles/elite.toml": gameElite}), []string{"kb7/profiles/desktop.toml"}},
		{"a broken game file", map[string]string{"games/bad.toml": "name ="}, changed(elite, map[string]string{"profiles/elite.toml": gameElite}), []string{"games/bad.toml"}},
		{"a root layout called settings", map[string]string{"settings.toml": "profile = 4\n"}, changed(elite, map[string]string{"profiles/elite.toml": gameElite}), []string{"settings.toml"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			o := convertAll(t, mixedFolder(c.change))
			sameTree(t, "tree", o.tree, changed(own, c.want))
			loads(t, o.dir)
			if got := strings.Count(o.log, "does not fit beside the game profiles that are there: "); got != len(c.log) {
				t.Errorf("%d lines about files that do not fit, want %d:\n%s", got, len(c.log), o.log)
			}
			for _, rel := range c.log {
				if !strings.Contains(o.log, "configuration folder: "+rel+" is not used, it does not fit") {
					t.Errorf("nothing about %s in the log:\n%s", rel, o.log)
				}
			}
		})
	}
}

func TestAFirstConversionStoppedHalfWayPutsEverything(t *testing.T) {
	o := convertAll(t, map[string]string{
		"games/desktop.toml": gameDesktop, "profiles/desktop.toml": gameDesktop,
		"games/bad.toml": "name =", "games/one.toml": gameSC, "games/two.toml": strings.Replace(gameSC, "SC", "Two", 1),
	})
	sameTree(t, "tree", o.tree, map[string]string{
		"profiles/desktop.toml": gameDesktop, "profiles/bad.toml": "name =", "profiles/one.toml": gameSC, "profiles/two.toml": strings.Replace(gameSC, "SC", "Two", 1),
	})
	if o.log != "" {
		t.Errorf("log: %s", o.log)
	}
}

func TestStoppedConversionGivesTheSameFolder(t *testing.T) {
	small := map[string]string{
		"games/desktop.toml": gameDesktop, "games/bad.toml": "name =", "displaypad/bad.toml": "x =",
		"displaypad/desktop.toml": "[[button]]\nposition = 0\npicture = \"displaypad/a.png\"\naction = [\"A\"]\n",
		"displaypad/a.png":        "1", "pictures/a.png": "2", "pictures/a-2.png": "3",
		"kept/sc/games/sc.toml": gameSC, "kept/sc/kb7/profiles/sc.toml": kb7Button,
		"defaults/defaults.toml": "old", "defaults/names.bin": "old", "defaults/rest": "asis\n",
		"devices/kb7/defaults/screen.bin": "unfinished", "devices/kb7/defaults/names.bin": "unfinished",
	}
	for _, v := range []struct {
		name   string
		files  map[string]string
		stride int
	}{
		{"small", small, 1},
		{"settings", settingsFolder(), 5},
		{"mixed", mixedFolder(map[string]string{"games/other.toml": gameSC, "displaypad/other.toml": padButton, "profiles/settings.toml": "default = \"games/elite.toml\"\n"}), 5},
		{"only a marker is evidence", map[string]string{"defaults/rest": "asis\n", "games/bad.toml": "name =", "displaypad/bad.toml": "x ="}, 1},
		{"real", realOldFiles(t, nil), 23},
	} {
		t.Run(v.name, func(t *testing.T) {
			t.Parallel()
			want := convertAll(t, v.files)
			calls, _ := reference(t, v.files)
			for stop := 1; stop <= len(calls); stop += v.stride {
				dir := folder(t, v.files)
				if _, crashed, err := (&faulty{at: stop, kind: "after", crash: true}).convert(dir); !crashed {
					t.Fatalf("it did not stop after %d: %v", stop, err)
				}
				_, err := os.Stat(filepath.Join(dir, filepath.FromSlash(conversionStarted)))
				if old, oldErr := IsOldFolder(dir, nil); oldErr != nil || !old && err != nil && stop != len(calls) {
					t.Fatalf("stopped after %d: IsOldFolder = %v, %v, the record: %v", stop, old, oldErr, err)
				}
				log, _, err := (&faulty{}).convert(dir)
				if err != nil {
					t.Fatal(err)
				}
				o := outcomeOf(t, dir, log)
				sameTree(t, fmt.Sprintf("stopped after %d", stop), o.tree, want.tree)
				sameTree(t, fmt.Sprintf("stopped after %d, the copy", stop), o.copied, want.copied)
				if t.Failed() {
					return
				}
			}
		})
	}
}

func TestWhichCopyIsUsed(t *testing.T) {
	files := map[string]string{"games/desktop.toml": gameDesktop, "games/sc.toml": gameSC, "spare.toml": "profile = 3\n"}
	at := func(n string, rels ...string) map[string]string {
		out := map[string]string{}
		for _, rel := range rels {
			out[firstCopy+n+"/"+rel] = files[rel]
		}
		return out
	}
	for _, c := range []struct {
		name   string
		more   map[string]string
		into   string
		copies int
		roots  int
	}{
		{"none yet", nil, firstCopy, 0, 1},
		{"stopped while copying", at("", "spare.toml", "games/desktop.toml"), firstCopy, 2, 1},
		{"only a temporary file", map[string]string{firstCopy + "/games/.sc.toml.tmp-123": "x"}, firstCopy, 0, 1},
		{"stopped while putting", changed(at("", "spare.toml", "games/desktop.toml", "games/sc.toml"), map[string]string{"profiles/desktop.toml": gameDesktop}), firstCopy, 3, 0},
		{"stopped while removing", changed(at("", "spare.toml", "games/desktop.toml", "games/sc.toml"),
			map[string]string{"profiles/desktop.toml": gameDesktop, "profiles/sc.toml": gameSC, "games/desktop.toml": removed}), firstCopy, 3, 0},
		{"a file changed in between", changed(at("", "spare.toml", "games/desktop.toml", "games/sc.toml"), map[string]string{"games/sc.toml": gameElite}), firstCopy + "-2", 0, 1},
		{"a root layout changed in between", changed(at("", "spare.toml", "games/desktop.toml", "games/sc.toml"), map[string]string{"spare.toml": "profile = 4\n"}), firstCopy + "-2", 0, 1},
		{"a later conversion", map[string]string{firstCopy + "/games/elite.toml": gameElite, "profiles/elite.toml": gameElite}, firstCopy + "-2", 0, 1},
		{"the third conversion", changed(at("-2", "games/sc.toml"), map[string]string{firstCopy + "/games/elite.toml": gameElite, firstCopy + "-2/games/old.toml": gameElite}), firstCopy + "-3", 0, 1},
		{"the newest one is used again", changed(at("-2", "games/sc.toml"), map[string]string{firstCopy + "/games/elite.toml": gameElite}), firstCopy + "-2", 1, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, _ := planOf(t, folder(t, changed(files, c.more)))
			if got.into != c.into || len(got.copies) != c.copies || len(got.roots) != c.roots {
				t.Errorf("into %s with %d copies and %d roots, want %s with %d and %d", got.into, len(got.copies), len(got.roots), c.into, c.copies, c.roots)
			}
		})
	}
}

func linkFolder(t *testing.T, target, link string) {
	t.Helper()
	err := os.Symlink(target, link)
	if err != nil && runtime.GOOS == "windows" {
		err = exec.Command("cmd", "/c", "mklink", "/J", link, target).Run()
	}
	if err != nil {
		t.Skipf("no links here: %v", err)
	}
}

func TestPlanReadsThroughLinks(t *testing.T) {
	away := folder(t, map[string]string{"games/desktop.toml": gameDesktop, "deep/a.png": "1", "deep/b.png": "2", "own/x.toml": gameSC, "backup/sc-20261201-101500.toml": "old"})
	dir := folder(t, map[string]string{
		"kb7/profiles/desktop.toml": "[[button]]\npage = 1\nposition = 0\npicture = \"pictures/deep/a.png\"\naction = [\"A\"]\n", "pictures/c.png": "3",
	})
	linkFolder(t, filepath.Join(away, "games"), filepath.Join(dir, "games"))
	linkFolder(t, filepath.Join(away, "deep"), filepath.Join(dir, "pictures", "deep"))
	linkFolder(t, filepath.Join(away, "backup"), filepath.Join(dir, "backup"))
	linkFolder(t, filepath.Join(away, "own"), filepath.Join(away, "games", "inner"))
	var log []string
	c := newConversion(newWriter(dir), func(format string, a ...any) { log = append(log, fmt.Sprintf(format, a...)) })
	if err := c.plan(); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"pictures/c.png -> media/pictures/c.png",
		"pictures/deep/a.png -> media/pictures/deep/a.png (stays)",
		"backup/sc-20261201-101500.toml -> backup/changed/sc-20261201-101500.toml",
		"games/desktop.toml -> profiles/desktop.toml (stays)",
		"kb7/profiles/desktop.toml -> devices/kb7/profiles/desktop.toml",
	}
	if got := planLines(c); !slices.Equal(got, want) {
		t.Errorf("plan:\n%s", strings.Join(got, "\n"))
	}
	if !slices.Equal(c.links, []string{"pictures/deep", "games"}) {
		t.Errorf("links = %v", c.links)
	}
	if got := strings.Join(log, "\n"); !strings.Contains(got, "games/inner stays") || !strings.Contains(got, "pictures/deep/b.png stays") {
		t.Errorf("log:\n%s", got)
	}
}
