// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"maps"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/supervisor"
)

const (
	desktopGame = "name = \"Desktop\"\n[devices]\nkb7 = 0\n"
	scGame      = "name = \"SC\"\nprogram = \"StarCitizen.exe\"\norder = 1\n[devices]\nkb7 = 1\n"
	eliteGame   = "name = \"Elite\"\nprogram = \"elite.exe\"\norder = 1\n[devices]\nkb7 = 4\n"
	gearButton  = "[[button]]\npage = 1\nposition = 0\ntitle = \"Gear\"\naction = [\"N\"]\n"
	padButton   = "[[button]]\nposition = 0\ntitle = \"Mail\"\naction = [\"M\"]\n"
	oldDefault  = "default = \"games/sc.toml\"\n"
	newDefault  = "default = \"profiles/sc.toml\"\n"
)

var (
	oldForm = map[string]string{
		"games/desktop.toml":      desktopGame,
		"games/sc.toml":           scGame,
		"kb7/profiles/sc.toml":    gearButton,
		"displaypad/desktop.toml": padButton,
		"profiles/settings.toml":  oldDefault,
	}
	newForm = map[string]string{
		"profiles/desktop.toml":                    desktopGame,
		"profiles/sc.toml":                         scGame,
		"devices/kb7/profiles/sc.toml":             gearButton,
		"devices/displaypad/profiles/desktop.toml": padButton,
		"settings.toml":                            newDefault,
	}
	currentForm = map[string]string{
		"profiles/desktop.toml": desktopGame,
		"profiles/elite.toml":   eliteGame,
	}
)

func without(files map[string]string, rels ...string) map[string]string {
	out := maps.Clone(files)
	for _, rel := range rels {
		delete(out, rel)
	}
	return out
}

func leaveBehind(t *testing.T, f *changeFake, dir string, files map[string]string) {
	t.Helper()
	writeTree(t, dir, files)
	sums := map[string]string{}
	for rel := range files {
		sum, err := fileSum(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		sums[rel] = sum
	}
	f.left = map[string]map[string]string{dir: sums}
}

func afterTheStart(t *testing.T, dir string) *layout.Config {
	t.Helper()
	if err := supervisor.Convert(dir, t.Logf); err != nil {
		t.Fatal(err)
	}
	cfg, err := layout.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func TestHasSettings(t *testing.T) {
	both := maps.Clone(oldForm)
	maps.Copy(both, newForm)
	for name, tc := range map[string]struct {
		files map[string]string
		want  bool
	}{
		"old":                         {oldForm, true},
		"new":                         {newForm, true},
		"both":                        {both, true},
		"old without Desktop":         {without(oldForm, "games/desktop.toml"), true},
		"old, only the default":       {map[string]string{"profiles/settings.toml": oldDefault}, true},
		"new without Desktop":         {without(newForm, "profiles/desktop.toml"), true},
		"an old KB7 layout":           {map[string]string{"settings.toml": "profile = 3\n"}, true},
		"files of the user":           {map[string]string{"notes.txt": "x", "games/run.exe": "x", "backup/letter.docx": "x", "pictures/a.png": "x"}, false},
		"settings without a default":  {map[string]string{"settings.toml": ""}, false},
		"settings of another program": {map[string]string{"settings.toml": "theme = \"dark\"\n"}, false},
		"settings that do not decode": {map[string]string{"settings.toml": "x"}, false},
		"a folder named settings":     {map[string]string{"settings.toml/x": "x"}, false},
		"a file named backup":         {map[string]string{"backup": "x"}, false},
		"other backups":               {map[string]string{"backup/changed/games-sc-20261122-221530.toml": scGame}, false},
		"a file named as the copy":    {map[string]string{"backup/changed/before-conversion": "x"}, false},
		"only the KB7's settings":     {map[string]string{"devices/kb7/settings.toml": "x"}, true},
		"only DisplayPad settings":    {map[string]string{"devices/displaypad/settings.toml": "x"}, true},
		"only Everest settings":       {map[string]string{"devices/everest/settings.toml": "x"}, true},
		"only motherboard settings":   {map[string]string{"devices/motherboard/settings.toml": "x"}, true},
		"a folder in their place":     {map[string]string{"devices/motherboard/settings.toml/x": "x"}, false},
		"other files of a device":     {map[string]string{"devices/motherboard/notes.txt": "x"}, false},
	} {
		dir := t.TempDir()
		writeTree(t, dir, tc.files)
		if has, err := hasSettings(dir); err != nil || has != tc.want {
			t.Errorf("%s: hasSettings = %v, %v; want %v", name, has, err, tc.want)
		}
	}
}

func TestChangeFolderToSettingsOfEitherLayout(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"old":                 oldForm,
		"old without Desktop": without(oldForm, "games/desktop.toml", "displaypad/desktop.toml"),
		"new":                 newForm,
		"new without Desktop": without(newForm, "profiles/desktop.toml", "devices/displaypad/profiles/desktop.toml"),
	} {
		cur, to := t.TempDir(), t.TempDir()
		writeTree(t, cur, currentForm)
		writeTree(t, to, files)
		before := readTree(t, to)
		f := &changeFake{}
		if has, err := targetHasSettings(cur, f.leftovers())(to); err != nil || !has {
			t.Errorf("%s: targetHasSettings = %v, %v", name, has, err)
		}
		undo, err := f.change(cur, false).prepare(to)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := readTree(t, to); !reflect.DeepEqual(got, before) {
			t.Errorf("%s: the folder holds %v, want %v", name, got, before)
		}
		cfg := afterTheStart(t, to)
		var numbers []int
		for _, p := range cfg.Profiles {
			numbers = append(numbers, int(p.Number))
		}
		want := 0
		if files["games/desktop.toml"] != "" || files["profiles/desktop.toml"] != "" {
			want = 1
		}
		if len(cfg.Games) != want || !slices.Contains(numbers, 1) {
			t.Errorf("%s: %d games beside the default profile and the KB7 profiles %v, want %d and SC's profile 1", name, len(cfg.Games), numbers, want)
		}
		converted := readTree(t, to)
		for rel, data := range files {
			if now, ok := converted[rel]; !ok || now != data {
				if converted["backup/changed/before-conversion/"+rel] != data {
					t.Errorf("%s: %s is lost", name, rel)
				}
			}
		}
		if converted["settings.toml"] != newDefault || converted["profiles/sc.toml"] != scGame || converted["devices/kb7/profiles/sc.toml"] != gearButton {
			t.Errorf("%s: after the start the folder holds %v", name, converted)
		}
		if err := undo(); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := readTree(t, to); !reflect.DeepEqual(got, converted) {
			t.Errorf("%s: the undo left %v, want %v", name, got, converted)
		}
		if !reflect.DeepEqual(f.saved, []string{to, cur}) {
			t.Errorf("%s: saved %v", name, f.saved)
		}
		if has, err := targetHasSettings(cur, f.leftovers())(to); err != nil || !has {
			t.Errorf("%s: targetHasSettings after the undo = %v, %v", name, has, err)
		}
	}
}

func TestChangeFolderMovesLeftoversOfEitherLayoutAside(t *testing.T) {
	for name, tc := range map[string]struct {
		left  map[string]string
		stay  []string
		games int
	}{
		"old":                   {oldForm, nil, 1},
		"new":                   {newForm, []string{"profiles/sc.toml", "devices/kb7/profiles/sc.toml", "devices/displaypad/profiles/desktop.toml"}, 2},
		"one old game profile":  {map[string]string{"games/sc.toml": scGame}, nil, 1},
		"an old deleted one":    {map[string]string{"kept/sc/games/sc.toml": scGame}, nil, 1},
		"an old KB7 layout":     {map[string]string{"settings.toml": "profile = 3\n"}, nil, 1},
		"the new default alone": {map[string]string{"settings.toml": newDefault}, nil, 1},
	} {
		cur, to := t.TempDir(), t.TempDir()
		writeTree(t, cur, currentForm)
		f := &changeFake{}
		leaveBehind(t, f, to, tc.left)
		before := readTree(t, to)
		if has, err := targetHasSettings(cur, f.leftovers())(to); err != nil || has {
			t.Errorf("%s: leftovers count as settings: %v, %v", name, has, err)
		}
		undo, err := f.change(cur, false).prepare(to)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		want := maps.Clone(currentForm)
		for rel, data := range tc.left {
			want["leftovers-1/"+rel] = data
		}
		for _, rel := range tc.stay {
			delete(want, "leftovers-1/"+rel)
			want[rel] = tc.left[rel]
		}
		got := readTree(t, to)
		maps.DeleteFunc(got, func(rel, _ string) bool { return rel[len(rel)-1] == '/' })
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: the folder holds %v, want %v", name, got, want)
		}
		copied := readTree(t, to)
		if n := len(afterTheStart(t, to).Games); n != tc.games {
			t.Errorf("%s: %d games, want %d", name, n, tc.games)
		}
		if got := readTree(t, to); !reflect.DeepEqual(got, copied) {
			t.Errorf("%s: the start changed the copy: %v", name, got)
		}
		if err := undo(); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := readTree(t, to); !reflect.DeepEqual(got, before) {
			t.Errorf("%s: the undo left %v, want %v", name, got, before)
		}
	}
}

func TestChangeFolderOldLeftoverChangedByTheUserCounts(t *testing.T) {
	for _, files := range []map[string]string{oldForm, newForm} {
		cur, to := t.TempDir(), t.TempDir()
		writeTree(t, cur, currentForm)
		f := &changeFake{}
		leaveBehind(t, f, to, files)
		for rel := range files {
			if filepath.Base(rel) == "settings.toml" {
				writeTree(t, to, map[string]string{rel: "# mine\n" + files[rel]})
			}
		}
		before := readTree(t, to)
		if has, err := targetHasSettings(cur, f.leftovers())(to); err != nil || !has {
			t.Errorf("settings of the user do not count: %v, %v", has, err)
		}
		if _, err := f.change(cur, false).prepare(to); err != nil {
			t.Fatal(err)
		}
		if got := readTree(t, to); !reflect.DeepEqual(got, before) {
			t.Errorf("the folder of the user changed: %v", got)
		}
	}
}

func TestAConvertedFolderKeepsCountingAsSettings(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"a game profile only": {"games/sc.toml": scGame},
		"KB7 settings only":   {"kb7/profiles/sc.toml": gearButton},
		"buttons only":        {"displaypad/desktop.toml": padButton},
		"a deleted one only":  {"kept/sc/games/sc.toml": scGame},
	} {
		cur, to := t.TempDir(), t.TempDir()
		writeTree(t, cur, currentForm)
		writeTree(t, to, files)
		f := &changeFake{}
		undo, err := f.change(cur, false).prepare(to)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if err := supervisor.Convert(to, t.Logf); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		converted := readTree(t, to)
		if err := undo(); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if has, err := targetHasSettings(cur, f.leftovers())(to); err != nil || !has {
			t.Errorf("%s: targetHasSettings = %v, %v", name, has, err)
		}
		if _, err := f.change(cur, false).prepare(to); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if got := readTree(t, to); !reflect.DeepEqual(got, converted) {
			t.Errorf("%s: the folder holds %v, want %v", name, got, converted)
		}
	}
}

func TestAFolderWithOnlyADevicesSettingsAndBack(t *testing.T) {
	for _, rel := range []string{"devices/kb7/settings.toml", "devices/displaypad/settings.toml", "devices/everest/settings.toml", "devices/motherboard/settings.toml"} {
		a, b := t.TempDir(), t.TempDir()
		writeTree(t, a, map[string]string{rel: "a = 1\n"})
		f := &changeFake{}
		if _, err := f.change(a, false).prepare(b); err != nil {
			t.Fatalf("%s: %v", rel, err)
		}
		writeTree(t, b, map[string]string{rel: "a = 2\n"})
		if has, err := targetHasSettings(b, f.leftovers())(a); err != nil || !has {
			t.Errorf("%s: targetHasSettings = %v, %v", rel, has, err)
		}
		if _, err := f.change(b, false).prepare(a); err != nil {
			t.Errorf("%s: back to the first folder: %v", rel, err)
		}
		if got := readTree(t, a)[rel]; got != "a = 1\n" {
			t.Errorf("%s: the first folder holds %q", rel, got)
		}
	}
}

func TestADevicesSettingsLeftByAnEarlierChange(t *testing.T) {
	const rel = "devices/motherboard/settings.toml"
	cur, to := t.TempDir(), t.TempDir()
	writeTree(t, cur, currentForm)
	f := &changeFake{}
	leaveBehind(t, f, to, map[string]string{rel: "a = 1\n"})
	if has, err := targetHasSettings(cur, f.leftovers())(to); err != nil || has {
		t.Errorf("a leftover counts as settings: %v, %v", has, err)
	}
	if _, err := f.change(cur, false).prepare(to); err != nil {
		t.Fatal(err)
	}
	got := readTree(t, to)
	if _, still := got[rel]; still || got["leftovers-1/"+rel] != "a = 1\n" || got["profiles/elite.toml"] != eliteGame {
		t.Errorf("the folder holds %v", got)
	}
}

func TestCopyOfAConversionLeftByAnEarlierChange(t *testing.T) {
	const copied = "backup/changed/before-conversion-2/games/sc.toml"
	cur, to := t.TempDir(), t.TempDir()
	writeTree(t, cur, currentForm)
	f := &changeFake{}
	leaveBehind(t, f, to, map[string]string{copied: scGame})
	if has, err := targetHasSettings(cur, f.leftovers())(to); err != nil || has {
		t.Errorf("a leftover counts as settings: %v, %v", has, err)
	}
	if _, err := f.change(cur, false).prepare(to); err != nil {
		t.Fatal(err)
	}
	got := readTree(t, to)
	if got["profiles/elite.toml"] != eliteGame || got[copied] != scGame {
		t.Errorf("the folder holds %v", got)
	}
}
