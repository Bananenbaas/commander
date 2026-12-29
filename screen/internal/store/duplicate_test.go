// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/layout"
)

const (
	copiedKB7 = `[light]
fps = 25

[[light.layer]]
color = "#102030"
effect = "static"

[stored_light]
color = "#405060"

[[button]]
page = 1
position = 0
title = "Eject"
frame = false
hide_title = true
symbol_size = 85
title_color = "#FF9A3C"
action = ["plugin star-citizen eject"]
confirm = "hold 2s"
confirm_off = ["plugin star-citizen eject"]
`
	copiedPad = `[[button]]
position = 4
title = "Eject"
frame = false
hide_title = true
symbol_size = 85
title_color = "#FF9A3C"
action = ["plugin star-citizen eject"]
confirm_off = ["plugin star-citizen eject"]

[[button]]
position = 5
title_x = 0.3
title_y = 0.4
title_on_key = true
hide_title = true
plugin = "star-citizen"
plugin_value = "gear"
`
	starCitizen = "profiles/sc.toml"
	theCopy     = "profiles/star-citizen-copy.toml"
)

func wholeFolder(t *testing.T, extra map[string]string) string {
	files := map[string]string{
		"profiles/sc.toml":                    "name = \"Star Citizen\"\nshort_name = \"SC\"\nprogram = \"sc.exe\"\norder = 1\n[devices]\nkb7 = 1\n",
		"profiles/elite.toml":                 "name = \"Elite\"\nprogram = \"elite.exe\"\norder = 7\n",
		"devices/kb7/profiles/sc.toml":        copiedKB7,
		"devices/displaypad/profiles/sc.toml": copiedPad,
	}
	for k, v := range extra {
		files[k] = v
	}
	return profileFolder(t, files)
}

func duplicated(t *testing.T, dir, id string, noLayout bool) (string, Result) {
	t.Helper()
	file, res, err := DuplicateGame(dir, id, CopyOpts{NoLayout: noLayout})
	if err != nil {
		t.Fatal(err)
	}
	loads(t, dir)
	return file, res
}

func TestDuplicateCopiesTheWholeGameProfile(t *testing.T) {
	dir := wholeFolder(t, nil)
	before := snapshot(t, dir)
	file, res := duplicated(t, dir, starCitizen, false)
	if file != theCopy || res.Change != Apply || !res.Written || res.Version != fileVersion(t, dir, theCopy) {
		t.Fatalf("file = %q, result = %+v", file, res)
	}
	g := gameOf(t, dir, file)
	want := &layout.GameFile{Name: "Star Citizen copy", ShortName: "SC copy", Order: 8, Devices: map[string]any{"kb7": int64(2)}}
	if !reflect.DeepEqual(g, want) {
		t.Errorf("the copy = %+v, want %+v", g, want)
	}
	after := snapshot(t, dir)
	for rel, was := range map[string]string{"devices/kb7/profiles/": copiedKB7, "devices/displaypad/profiles/": copiedPad} {
		got := after[rel+"star-citizen-copy.toml"]
		if strings.Contains(got, "confirm_off") {
			t.Errorf("%s: the copy doesn't ask to hold again:\n%s", rel, got)
		}
		hold := "confirm_off = [\"plugin star-citizen eject\"]\n"
		if plain := strings.TrimPrefix(got, layout.Header); strings.Join(strings.Fields(plain), "") != strings.Join(strings.Fields(strings.Replace(was, hold, "", 1)), "") {
			t.Errorf("%s: the copy has\n%s\nwant\n%s", rel, got, was)
		}
	}
	for rel, was := range before {
		if after[rel] != was {
			t.Errorf("%s changed", rel)
		}
	}
	if len(after) != len(before)+3 {
		t.Errorf("the folder has %v, had %v", keys(after), keys(before))
	}
}

func TestDuplicateNames(t *testing.T) {
	long := "0123456789012345"
	for name, tt := range map[string]struct {
		id, name, short string
		times           int
		wantName        string
		wantShort       string
	}{
		"once":                       {starCitizen, "Star Citizen", "SC", 1, "Star Citizen copy", "SC copy"},
		"twice":                      {starCitizen, "Star Citizen", "SC", 2, "Star Citizen copy 2", "SC copy 2"},
		"without a short name":       {starCitizen, "Star Citizen", "", 1, "Star Citizen copy", ""},
		"a short name without room":  {starCitizen, "Star Citizen", long, 1, "Star Citizen copy", ""},
		"a name in letters it lacks": {starCitizen, "Übung", "", 1, "Übung copy", ""},
	} {
		t.Run(name, func(t *testing.T) {
			file := "name = \"" + tt.name + "\"\nshort_name = \"" + tt.short + "\"\nprogram = \"sc.exe\"\n"
			dir := wholeFolder(t, map[string]string{starCitizen: file})
			var last string
			for range tt.times {
				last, _ = duplicated(t, dir, tt.id, false)
			}
			if g := gameOf(t, dir, last); g.Name != tt.wantName || g.ShortName != tt.wantShort {
				t.Errorf("the copy is %q, %q; want %q, %q", g.Name, g.ShortName, tt.wantName, tt.wantShort)
			}
		})
	}
}

func TestDuplicateTheDefaultProfile(t *testing.T) {
	for name, extra := range map[string]map[string]string{
		"Desktop":              {"devices/displaypad/profiles/desktop.toml": copiedPad},
		"another game profile": {"settings.toml": "default = \"profiles/sc.toml\"\n"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := wholeFolder(t, extra)
			was := mustLoad(t, dir).Desktop
			file, _ := duplicated(t, dir, desktopID, false)
			cfg := mustLoad(t, dir)
			if cfg.Desktop.File != was.File || *cfg.Desktop.KB7 != *was.KB7 {
				t.Errorf("the default profile is %+v, was %+v", cfg.Desktop, was)
			}
			g := gameNamed(t, cfg, was.Name+" copy")
			if slotOf(g) != 2 || g.Program != "" || !fileThere(dir, layout.KB7FileOf(g)) || !fileThere(dir, layout.PadProfilesFolder+"/"+layout.PadFileOf(g)) {
				t.Errorf("%s = %+v", file, g)
			}
		})
	}
}

func TestDuplicateDesktopWithoutAFile(t *testing.T) {
	dir := folder(t, map[string]string{"devices/kb7/profiles/desktop.toml": ejectButton})
	duplicated(t, dir, desktopID, false)
	cfg := mustLoad(t, dir)
	if cfg.Desktop == nil || slotOf(gameNamed(t, cfg, "Desktop copy")) != 1 {
		t.Errorf("the default profile is %+v, games %+v", cfg.Desktop, cfg.Games)
	}
}

func TestDuplicateWithoutAPlaceOnTheKB7(t *testing.T) {
	full := map[string]string{}
	for _, n := range []string{"2", "3", "4"} {
		full["profiles/p"+n+".toml"] = "name = \"P" + n + "\"\n[devices]\nkb7 = " + n + "\n"
		full["devices/kb7/profiles/p"+n+".toml"] = ""
	}
	off := map[string]string{starCitizen: "name = \"Star Citizen\"\nprogram = \"sc.exe\"\n"}
	for name, tt := range map[string]struct {
		extra    map[string]string
		noLayout bool
	}{
		"every place in use":                {full, false},
		"a game profile that is off it":     {off, false},
		"the KB7 is switched off":           {nil, true},
		"switched off and every place used": {full, true},
	} {
		t.Run(name, func(t *testing.T) {
			dir := wholeFolder(t, tt.extra)
			on := len(mustLoad(t, dir).Profiles)
			file, res := duplicated(t, dir, starCitizen, tt.noLayout)
			if res.Change != Reload {
				t.Errorf("Change = %v, want a reload", res.Change)
			}
			if got := len(mustLoad(t, dir).Profiles); got != on {
				t.Errorf("%d KB7 profiles, had %d", got, on)
			}
			kept := textOf(t, dir, "devices/kb7/profiles/star-citizen-copy.toml")
			if !strings.Contains(kept, "stored_light") || !strings.Contains(kept, "Eject") {
				t.Errorf("its settings for the KB7 are not kept:\n%s", kept)
			}
			if tt.extra != nil {
				return
			}
			if _, _, err := SaveGame(dir, file, res.Version, GameEdit{Name: "Star Citizen copy", KB7: kb7(3)}); err != nil {
				t.Fatal(err)
			}
			if got := textOf(t, dir, "devices/kb7/profiles/star-citizen-copy.toml"); got != kept {
				t.Errorf("put on the KB7 it has\n%s\nkept was\n%s", got, kept)
			}
		})
	}
}

func TestDuplicateCopiesNoMoreThanThereIs(t *testing.T) {
	dir := wholeFolder(t, nil)
	before := snapshot(t, dir)
	duplicated(t, dir, "profiles/elite.toml", false)
	after := snapshot(t, dir)
	if len(after) != len(before)+1 || after["profiles/elite-copy.toml"] == "" {
		t.Errorf("the folder has %v, had %v", keys(after), keys(before))
	}
}

func TestDuplicateInAFolderWithLayoutsInItsRoot(t *testing.T) {
	dir := legacyFolder(t, nil)
	_, res := duplicated(t, dir, starCitizen, false)
	cfg := mustLoad(t, dir)
	g := gameNamed(t, cfg, "Star Citizen copy")
	if cfg.Legacy || slotOf(g) != 2 || res.Change != Apply {
		t.Fatalf("the copy = %+v, result %+v", g, res)
	}
	if p := profileOf(cfg, 2); p == nil || len(p.Buttons) != 1 || p.Buttons[0].Title != "Gear" {
		t.Errorf("on the KB7: %+v", p)
	}

	dir = legacyFolder(t, nil)
	before := snapshot(t, dir)
	duplicated(t, dir, "profiles/off.toml", true)
	after := snapshot(t, dir)
	delete(after, "profiles/off-copy.toml")
	if !reflect.DeepEqual(after, before) {
		t.Errorf("with nothing for the KB7 to copy the folder has %v, had %v", keys(after), keys(before))
	}
}

func TestDuplicateLayoutsInTheRootWithTheKB7Off(t *testing.T) {
	for name, c := range map[string]struct {
		id, title string
		times     int
	}{
		"a game profile":                  {starCitizen, "Gear", 1},
		"one that shares its place":       {"profiles/elite.toml", "Gear", 1},
		"the default profile":             {desktopID, "Mail", 1},
		"a copy of the copy made earlier": {starCitizen, "Gear", 2},
	} {
		t.Run(name, func(t *testing.T) {
			dir := legacyFolder(t, nil)
			before := snapshot(t, dir)
			file, res := c.id, Result{}
			for range c.times {
				if file, res = duplicated(t, dir, file, true); res.Change != Reload || len(res.Backups) != 0 {
					t.Errorf("result = %+v", res)
				}
			}
			after := snapshot(t, dir)
			for rel, was := range before {
				if after[rel] != was {
					t.Errorf("%s changed while the KB7 is off", rel)
				}
			}
			g := gameOf(t, dir, file)
			if g.Devices["kb7"] != nil {
				t.Errorf("the copy is on the KB7: %+v", g)
			}
			if _, _, err := SaveGame(dir, file, res.Version, GameEdit{Name: g.Name, KB7: kb7(2)}); err != nil {
				t.Fatal(err)
			}
			if p := profileOf(mustLoad(t, dir), 2); p == nil || len(p.Buttons) != 1 || p.Buttons[0].Title != c.title {
				t.Errorf("%s put on the KB7 has %+v, want %q", file, p, c.title)
			}
			if fileThere(dir, layout.CopiesFolder) || strings.Contains(strings.Join(keys(snapshot(t, dir)), " "), layout.CopiesFolder) {
				t.Errorf("%s stayed", layout.CopiesFolder)
			}
		})
	}
}

func TestDeleteACopyMadeWithTheKB7Off(t *testing.T) {
	dir := legacyFolder(t, nil)
	file, res := duplicated(t, dir, starCitizen, true)
	if _, err := DeleteGame(dir, file, res.Version, DeleteOpts{NoLayout: true}); err != nil {
		t.Fatal(err)
	}
	if again, _ := duplicated(t, dir, "profiles/off.toml", false); again != "profiles/off-copy.toml" {
		t.Errorf("the other copy is %q", again)
	}
	back, _, err := LoadKept(dir, "star-citizen-copy", false)
	if err != nil {
		t.Fatal(err)
	}
	if kept := textOf(t, dir, "devices/kb7/profiles/star-citizen-copy.toml"); back != file || !strings.Contains(kept, "Gear") {
		t.Errorf("%s came back with\n%s", back, kept)
	}
}

func TestACopyWaitsThroughASaveThatDoesNotRewrite(t *testing.T) {
	dir := legacyFolder(t, map[string]string{"profiles/desktop.toml": ""})
	file, res := duplicated(t, dir, starCitizen, true)
	if err := os.Remove(filepath.Join(dir, "profiles", "desktop.toml")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := SaveGame(dir, "", "", GameEdit{Name: "Other", Program: "other.exe", NoLayout: true}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := SaveGame(dir, file, res.Version, GameEdit{Name: "Star Citizen copy", KB7: kb7(2)}); err != nil {
		t.Fatal(err)
	}
	if got := textOf(t, dir, "devices/kb7/profiles/star-citizen-copy.toml"); !strings.Contains(got, "Gear") {
		t.Errorf("put on the KB7 it has\n%s", got)
	}
}

func TestDuplicateWithoutItsKB7File(t *testing.T) {
	bare := map[string]string{"profiles/bare.toml": "name = \"Bare\"\nprogram = \"bare.exe\"\n[devices]\nkb7 = 2\n", "devices/kb7/profiles/desktop.toml": ejectButton}
	dir := wholeFolder(t, bare)
	file, _ := duplicated(t, dir, "profiles/bare.toml", false)
	if _, _, err := SaveGame(dir, "profiles/bare.toml", fileVersion(t, dir, "profiles/bare.toml"), GameEdit{Name: "Bare", Program: "bare.exe", KB7: kb7(2)}); err != nil {
		t.Fatal(err)
	}
	filled, copied := textOf(t, dir, "devices/kb7/profiles/bare.toml"), textOf(t, dir, "devices/kb7/profiles/bare-copy.toml")
	if file != "profiles/bare-copy.toml" || copied != filled || !strings.Contains(copied, "Eject") {
		t.Errorf("the copy has\n%s\na save of the game profile itself gives it\n%s", copied, filled)
	}
}

func TestDuplicateOfAGameProfileThatIsGone(t *testing.T) {
	dir := wholeFolder(t, nil)
	before := snapshot(t, dir)
	for _, id := range []string{"profiles/gone.toml", "layout:gone.exe", ""} {
		if _, _, err := DuplicateGame(dir, id, CopyOpts{}); !errors.Is(err, ErrChanged) {
			t.Errorf("%q: %v, want ErrChanged", id, err)
		}
	}
	if after := snapshot(t, dir); !reflect.DeepEqual(after, before) {
		t.Error("a refused copy changed the folder")
	}
}

func TestDuplicateThatStopsLeavesNothingBehind(t *testing.T) {
	for name, folder := range map[string]func(*testing.T) string{
		"three files": func(t *testing.T) string { return wholeFolder(t, nil) },
		"with the first save": func(t *testing.T) string {
			return legacyFolder(t, map[string]string{"devices/displaypad/profiles/sc.toml": copiedPad})
		},
		"with the KB7 off": func(t *testing.T) string {
			return legacyFolder(t, map[string]string{"devices/displaypad/profiles/sc.toml": copiedPad})
		},
		"a game profile alone": func(t *testing.T) string {
			return wholeFolder(t, map[string]string{starCitizen: "name = \"Star Citizen\"\n"})
		},
	} {
		t.Run(name, func(t *testing.T) {
			for stop := 1; ; stop++ {
				dir := folder(t)
				failed := failWrites(t, stop)
				_, res, err := DuplicateGame(dir, starCitizen, CopyOpts{NoLayout: name == "with the KB7 off"})
				stopped := failed()
				if stopped != errors.Is(err, errStopped) || !stopped && err != nil {
					t.Fatalf("stop %d: err = %v", stop, err)
				}
				if !stopped {
					if stop < 6 {
						t.Fatalf("only %d writes", stop-1)
					}
					return
				}
				loads(t, dir)
				for rel := range snapshot(t, dir) {
					if strings.Contains(rel, "copy") || strings.Contains(rel, ".tmp-") {
						t.Errorf("stop %d: %s stayed", stop, rel)
					}
				}
				if name == "three files" && res.Written {
					t.Errorf("stop %d: Written, but nothing is", stop)
				}
			}
		})
	}
}

func TestDuplicateTwiceAtOnce(t *testing.T) {
	dir := wholeFolder(t, nil)
	var both sync.WaitGroup
	files := make([]string, 2)
	for i := range files {
		both.Add(1)
		go func() {
			defer both.Done()
			files[i], _, _ = DuplicateGame(dir, starCitizen, CopyOpts{})
		}()
	}
	both.Wait()
	cfg := loads(t, dir)
	first, second := gameNamed(t, cfg, "Star Citizen copy"), gameNamed(t, cfg, "Star Citizen copy 2")
	if files[0] == files[1] || slotOf(first)+slotOf(second) != 5 || len(cfg.Profiles) != 4 {
		t.Errorf("files %v, places %d and %d", files, slotOf(first), slotOf(second))
	}
}
