// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/appdata"
	"github.com/Bananenbaas/commander/screen/internal/layout"
)

func movingFolder(t *testing.T, extra map[string]string) string {
	t.Helper()
	return scFolder(t, together(map[string]string{
		"profiles/elite.toml":             "name = \"Elite\"\nprogram = \"Elite.exe\"\norder = 2\n[devices]\nkb7 = 2\n",
		"devices/kb7/profiles/elite.toml": deskKB7File,
		"profiles/music.toml":             "name = \"Music\"\nprogram = \"Music.exe\"\norder = 3\n[devices]\n",
		"devices/kb7/profiles/music.toml": deskKB7File,
	}, extra))
}

func placesOf(t *testing.T, dir string) string {
	t.Helper()
	cfg := loads(t, dir)
	at := map[byte]string{}
	for _, g := range append([]layout.Game{*cfg.Desktop}, cfg.Games...) {
		if g.KB7 != nil {
			at[*g.KB7] = g.Name
		}
	}
	var out []string
	for _, n := range slices.Sorted(maps.Keys(at)) {
		out = append(out, fmt.Sprintf("%d %s", n, at[n]))
	}
	return strings.Join(out, ", ")
}

func placesVersion(t *testing.T, dir string) string {
	t.Helper()
	return PlacesVersion(loads(t, dir))
}

func crashAfter(stop int, do func()) (crashed bool) {
	calls := 0
	count := func() {
		if calls++; calls == stop {
			panic(stopped{})
		}
	}
	newSaveWriter = func(dir string) *writer {
		w := newWriter(dir)
		write, rename, remove := w.writeFile, w.rename, w.remove
		w.writeFile = func(path string, data []byte) error { count(); return write(path, data) }
		w.rename = func(from, to string) error { count(); return rename(from, to) }
		w.remove = func(path string) error { count(); return remove(path) }
		return w
	}
	defer func() {
		newSaveWriter = newWriter
		if r := recover(); r != nil {
			if _, ok := r.(stopped); !ok {
				panic(r)
			}
			crashed = true
		}
	}()
	do()
	return false
}

func TestMoveProfiles(t *testing.T) {
	const before = "0 Desktop, 1 SC, 2 Elite"
	desk, sc, elite := "profiles/desktop.toml", "profiles/sc.toml", "profiles/elite.toml"
	for name, c := range map[string]struct {
		to      map[string]byte
		want    string
		changed []string
	}{
		"onto a free place":          {map[string]byte{elite: 3}, "0 Desktop, 1 SC, 3 Elite", []string{elite}},
		"two change places":          {map[string]byte{elite: 1, sc: 2}, "0 Desktop, 1 Elite, 2 SC", []string{elite, sc}},
		"the default profile":        {map[string]byte{"desktop": 4}, "1 SC, 2 Elite, 4 Desktop", []string{desk}},
		"the default profile swaps":  {map[string]byte{"desktop": 1, sc: 0}, "0 SC, 1 Desktop, 2 Elite", []string{desk, sc}},
		"three in a round":           {map[string]byte{"desktop": 1, sc: 2, elite: 0}, "0 Elite, 1 Desktop, 2 SC", []string{desk, elite, sc}},
		"one that stands there":      {map[string]byte{elite: 3, sc: 1}, "0 Desktop, 1 SC, 3 Elite", []string{elite}},
		"by the default's file name": {map[string]byte{desk: 4}, "1 SC, 2 Elite, 4 Desktop", []string{desk}},
	} {
		t.Run(name, func(t *testing.T) {
			dir := movingFolder(t, nil)
			was := snapshot(t, dir)
			if got := placesOf(t, dir); got != before {
				t.Fatalf("places at first: %s", got)
			}
			res, err := MoveProfiles(dir, placesVersion(t, dir), 5, c.to)
			if err != nil {
				t.Fatal(err)
			}
			if res.Change != Apply {
				t.Errorf("change = %v, want an Apply", res.Change)
			}
			if got := placesOf(t, dir); got != c.want {
				t.Errorf("places %q, want %q", got, c.want)
			}
			if got := placesVersion(t, dir); res.Version != got {
				t.Errorf("version %q, the folder has %q", res.Version, got)
			}
			now := withoutBackups(snapshot(t, dir))
			var changed []string
			for rel, data := range now {
				if was[rel] != data {
					changed = append(changed, rel)
				}
			}
			slices.Sort(changed)
			if !slices.Equal(changed, c.changed) || len(now) != len(was) {
				t.Errorf("changed %v, want %v; %d files, had %d", changed, c.changed, len(now), len(was))
			}
		})
	}
}

func TestMoveProfilesKeepsTheRestOfTheGameFile(t *testing.T) {
	dir := movingFolder(t, map[string]string{"profiles/elite.toml": "name = \"Elite\"\nshort_name = \"ED\"\nprogram = \"Elite.exe\"\norder = 7\n[devices]\nkb7 = 2\ng703 = 3\n"})
	if _, err := MoveProfiles(dir, placesVersion(t, dir), 5, map[string]byte{"profiles/elite.toml": 4}); err != nil {
		t.Fatal(err)
	}
	want := &layout.GameFile{Name: "Elite", ShortName: "ED", Program: "Elite.exe", Order: 7, Devices: map[string]any{"kb7": int64(4), "g703": int64(3)}}
	if got := gameOf(t, dir, "profiles/elite.toml"); !reflect.DeepEqual(got, want) {
		t.Errorf("the game file is %+v, want %+v", got, want)
	}
}

func TestMoveProfilesRefuses(t *testing.T) {
	dir := movingFolder(t, nil)
	version := placesVersion(t, dir)
	before := snapshot(t, dir)
	for name, c := range map[string]struct {
		version string
		to      map[string]byte
		want    error
	}{
		"onto one that stays":      {version, map[string]byte{"profiles/elite.toml": 1}, nil},
		"two on one place":         {version, map[string]byte{"profiles/elite.toml": 3, "profiles/sc.toml": 3}, nil},
		"a place that isn't there": {version, map[string]byte{"profiles/elite.toml": 5}, nil},
		"one that isn't on it":     {version, map[string]byte{"profiles/music.toml": 3}, ErrChanged},
		"one that is gone":         {version, map[string]byte{"profiles/gone.toml": 3}, ErrChanged},
		"an older version":         {"0123456789abcdef", map[string]byte{"profiles/elite.toml": 3}, ErrChanged},
		"without a version":        {"", map[string]byte{"profiles/elite.toml": 3}, ErrChanged},
	} {
		_, err := MoveProfiles(dir, c.version, 5, c.to)
		if err == nil || c.want != nil && !errors.Is(err, c.want) {
			t.Errorf("%s: err = %v, want %v", name, err, c.want)
		}
		if got := snapshot(t, dir); !reflect.DeepEqual(got, before) {
			t.Errorf("%s: files changed: %v", name, keys(got))
		}
	}
}

func TestPlacesVersionFollowsOnlyThePlaces(t *testing.T) {
	dir := movingFolder(t, nil)
	version := placesVersion(t, dir)
	if _, _, err := SaveGame(dir, "profiles/elite.toml", fileVersion(t, dir, "profiles/elite.toml"), GameEdit{Name: "Elite Dangerous", Program: "Elite.exe", KB7: kb7(2)}); err != nil {
		t.Fatal(err)
	}
	if got := placesVersion(t, dir); got != version {
		t.Error("a rename changed the version of the places")
	}
	if _, _, err := SaveGame(dir, "profiles/elite.toml", fileVersion(t, dir, "profiles/elite.toml"), GameEdit{Name: "Elite", Program: "Elite.exe"}); err != nil {
		t.Fatal(err)
	}
	if got := placesVersion(t, dir); got == version {
		t.Error("a game profile was taken off and the version of the places stayed")
	}
}

func aRound() map[string]byte {
	return map[string]byte{"desktop": 1, "profiles/sc.toml": 2, "profiles/elite.toml": 0}
}

const (
	beforeTheRound = "0 Desktop, 1 SC, 2 Elite"
	afterTheRound  = "0 Elite, 1 Desktop, 2 SC"
)

func TestMoveProfilesIsAllOrNone(t *testing.T) {
	for stop := 1; ; stop++ {
		dir := movingFolder(t, nil)
		version := placesVersion(t, dir)
		failed := failWrites(t, stop)
		res, err := MoveProfiles(dir, version, 5, aRound())
		stopped := failed()
		if stopped != errors.Is(err, errStopped) || !stopped && err != nil {
			t.Fatalf("stop %d: err = %v", stop, err)
		}
		if !stopped {
			if got := placesOf(t, dir); got != afterTheRound || stop < 9 {
				t.Errorf("after %d writes: places %q", stop-1, got)
			}
			return
		}
		if got := placesOf(t, dir); got != beforeTheRound || res.Written {
			t.Errorf("stop %d: places %q, written %v", stop, got, res.Written)
		}
		if _, there := snapshot(t, dir)[layout.MovingFile]; there {
			t.Errorf("stop %d: the record of the move stayed", stop)
		}
	}
}

func TestACrashDuringAMoveLeavesAllOrNone(t *testing.T) {
	seen := map[string]int{}
	for stop := 1; ; stop++ {
		dir := movingFolder(t, nil)
		version := placesVersion(t, dir)
		if !crashAfter(stop, func() {
			if _, err := MoveProfiles(dir, version, 5, aRound()); err != nil {
				t.Fatal(err)
			}
		}) {
			if seen[beforeTheRound] == 0 || seen[afterTheRound] < 2 {
				t.Fatalf("the crashes gave %v", seen)
			}
			return
		}
		written := snapshot(t, dir)
		got := placesOf(t, dir)
		seen[got]++
		if got != beforeTheRound && got != afterTheRound {
			t.Fatalf("crash %d: places %q", stop, got)
		}
		if now := snapshot(t, dir); !reflect.DeepEqual(now, written) {
			t.Errorf("crash %d: loading wrote", stop)
		}
		data, err := GameData(dir, "profiles/sc.toml", true)
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := SaveGame(dir, "profiles/sc.toml", Version(data), GameEdit{Name: "SC", Program: "StarCitizen.exe", KB7: kb7(4)}); err != nil {
			t.Fatalf("crash %d: the save after it: %v", stop, err)
		}
		want := strings.Replace(strings.Replace(got, ", 1 SC", "", 1), ", 2 SC", "", 1) + ", 4 SC"
		if now := placesOf(t, dir); now != want {
			t.Errorf("crash %d: places after the next save %q, want %q", stop, now, want)
		}
		if _, there := snapshot(t, dir)[layout.MovingFile]; there {
			t.Errorf("crash %d: the record of the move stayed after the next save", stop)
		}
	}
}

func recordOf(moves ...string) string {
	var b strings.Builder
	for _, m := range moves {
		var file string
		var from, to int
		if _, err := fmt.Sscanf(m, "%s %d %d", &file, &from, &to); err != nil {
			panic(err)
		}
		fmt.Fprintf(&b, "[[profile]]\nfile = \"profiles/%s.toml\"\nfrom = %d\nto = %d\n", file, from, to)
	}
	return b.String()
}

func eliteOn(place int) string {
	return fmt.Sprintf("name = \"Elite\"\nprogram = \"Elite.exe\"\norder = 2\n[devices]\nkb7 = %d\n", place)
}

func age(t *testing.T, dir string, ages map[string]int) {
	t.Helper()
	now := time.Now()
	for rel, minutes := range ages {
		at := now.Add(-time.Duration(minutes) * time.Minute)
		if err := os.Chtimes(filepath.Join(dir, filepath.FromSlash(rel)), at, at); err != nil {
			t.Fatal(err)
		}
	}
}

func TestARecordOfAMoveCountsOnlyWhileItIsHalfDone(t *testing.T) {
	const sc, elite, desk = "profiles/sc.toml", "profiles/elite.toml", "profiles/desktop.toml"
	for name, c := range map[string]struct {
		files map[string]string
		ages  map[string]int
		want  string
	}{
		"half done":                             {map[string]string{layout.MovingFile: recordOf("elite 2 3", "sc 1 2"), elite: eliteOn(3)}, map[string]int{sc: 9, layout.MovingFile: 5, elite: 4}, "0 Desktop, 2 SC, 3 Elite"},
		"half done, two on one place":           {map[string]string{layout.MovingFile: recordOf("elite 2 1", "sc 1 2"), elite: eliteOn(1)}, map[string]int{sc: 9, layout.MovingFile: 5, elite: 4}, "0 Desktop, 1 Elite, 2 SC"},
		"half done, copied to another PC":       {map[string]string{layout.MovingFile: recordOf("elite 2 1", "sc 1 2"), elite: eliteOn(1)}, map[string]int{sc: 1, layout.MovingFile: 5, elite: 1}, "0 Desktop, 1 Elite, 2 SC"},
		"not begun or put back":                 {map[string]string{layout.MovingFile: recordOf("sc 1 2", "elite 2 1")}, nil, "0 Desktop, 1 SC, 2 Elite"},
		"completed":                             {map[string]string{layout.MovingFile: recordOf("elite 2 3", "sc 4 1"), elite: eliteOn(3)}, nil, "0 Desktop, 1 SC, 3 Elite"},
		"completed, then one changed by hand":   {map[string]string{layout.MovingFile: recordOf("elite 3 2", "sc 4 1"), elite: eliteOn(3)}, map[string]int{sc: 4, layout.MovingFile: 5, elite: 1}, "0 Desktop, 1 SC, 3 Elite"},
		"one stands on a third place":           {map[string]string{layout.MovingFile: recordOf("sc 1 2", "elite 2 1"), elite: eliteOn(4)}, map[string]int{sc: 9, layout.MovingFile: 5}, "0 Desktop, 1 SC, 4 Elite"},
		"one is gone":                           {map[string]string{layout.MovingFile: recordOf("elite 2 3", "sc 1 2", "gone 4 1"), elite: eliteOn(3)}, map[string]int{sc: 9, layout.MovingFile: 5}, "0 Desktop, 1 SC, 3 Elite"},
		"a round, one put elsewhere by hand":    {map[string]string{layout.MovingFile: recordOf("desktop 0 1", "sc 1 2", "elite 2 0"), desk: "[devices]\nkb7 = 1\n", elite: eliteOn(4)}, map[string]int{sc: 9, layout.MovingFile: 5, desk: 4, elite: 1}, "1 Desktop, 2 SC, 4 Elite"},
		"a round, one is gone":                  {map[string]string{layout.MovingFile: recordOf("desktop 0 1", "sc 1 2", "gone 2 0"), desk: "[devices]\nkb7 = 1\n", elite: eliteOn(4)}, map[string]int{sc: 9, layout.MovingFile: 5, desk: 4}, "1 Desktop, 2 SC, 4 Elite"},
		"a round, a finished one put elsewhere": {map[string]string{layout.MovingFile: recordOf("desktop 0 1", "sc 1 2", "elite 2 0"), desk: "[devices]\nkb7 = 4\n", sc: "name = \"SC\"\n[devices]\nkb7 = 2\n"}, map[string]int{elite: 9, layout.MovingFile: 5, sc: 4, desk: 1}, "0 Elite, 2 SC, 4 Desktop"},
		"another took the place": {map[string]string{layout.MovingFile: recordOf("elite 2 4", "sc 1 3"), elite: eliteOn(4),
			"profiles/new.toml": "name = \"New\"\nprogram = \"New.exe\"\n[devices]\nkb7 = 3\n"}, map[string]int{sc: 9, layout.MovingFile: 5}, "0 Desktop, 1 SC, 3 New, 4 Elite"},
		"empty":           {map[string]string{layout.MovingFile: ""}, nil, "0 Desktop, 1 SC, 2 Elite"},
		"broken":          {map[string]string{layout.MovingFile: "[[profile"}, nil, "0 Desktop, 1 SC, 2 Elite"},
		"no such place":   {map[string]string{layout.MovingFile: recordOf("elite 2 1", "sc 1 9"), elite: eliteOn(1), sc: "name = \"SC\"\n[devices]\nkb7 = 3\n"}, nil, "0 Desktop, 1 Elite, 3 SC"},
		"the default too": {map[string]string{layout.MovingFile: recordOf("desktop 4 0", "sc 3 1"), desk: "[devices]\nkb7 = 0\n", sc: "name = \"SC\"\n[devices]\nkb7 = 3\n"}, map[string]int{sc: 9, layout.MovingFile: 5}, "0 Desktop, 1 SC, 2 Elite"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := movingFolder(t, c.files)
			age(t, dir, c.ages)
			if got := placesOf(t, dir); got != c.want {
				t.Fatalf("places %q, want %q", got, c.want)
			}
			data, err := GameData(dir, "profiles/music.toml", true)
			if err != nil {
				t.Fatal(err)
			}
			if _, _, err := SaveGame(dir, "profiles/music.toml", Version(data), GameEdit{Name: "Songs", Program: "Music.exe"}); err != nil {
				t.Fatalf("the next save: %v", err)
			}
			if got := placesOf(t, dir); got != c.want {
				t.Errorf("places after the next save %q, want %q", got, c.want)
			}
			if _, there := snapshot(t, dir)[layout.MovingFile]; there {
				t.Error("the record is still there after the next save")
			}
		})
	}
}

func TestARecordThatCannotBeReadIsKept(t *testing.T) {
	dir := movingFolder(t, nil)
	record := filepath.Join(dir, filepath.FromSlash(layout.MovingFile))
	if err := os.MkdirAll(filepath.Join(record, "held"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := layout.Load(dir); err == nil || !strings.Contains(err.Error(), layout.MovingFile) {
		t.Errorf("Load gives %v, want an error that names the record", err)
	}
	if _, _, err := NewProfileOn(dir, 4); err == nil {
		t.Error("a save went on without the record")
	}
	if _, err := os.Stat(record); err != nil {
		t.Errorf("the record is gone: %v", err)
	}
}

func stuckRecord(t *testing.T) (free func()) {
	t.Helper()
	newSaveWriter = func(dir string) *writer {
		w := newWriter(dir)
		remove := w.remove
		w.wait = func(time.Duration) {}
		w.remove = func(path string) error {
			if strings.HasSuffix(filepath.ToSlash(path), layout.MovingFile) {
				return errors.New("held open")
			}
			return remove(path)
		}
		return w
	}
	t.Cleanup(func() { newSaveWriter = newWriter })
	return func() { newSaveWriter = newWriter }
}

func TestARecordThatStaysBlocksAndChangesNothing(t *testing.T) {
	var log []string
	appdata.SetDetailLog(func(format string, args ...any) { log = append(log, fmt.Sprintf(format, args...)) })
	t.Cleanup(func() { appdata.SetDetailLog(nil) })
	dir := movingFolder(t, nil)
	stuckRecord(t)
	move := func(to map[string]byte, want string) {
		t.Helper()
		if _, err := MoveProfiles(dir, placesVersion(t, dir), 5, to); err != nil {
			t.Fatal(err)
		}
		if got := placesOf(t, dir); got != want {
			t.Errorf("places %q, want %q", got, want)
		}
	}
	move(map[string]byte{"profiles/elite.toml": 3, "profiles/sc.toml": 2}, "0 Desktop, 2 SC, 3 Elite")
	if _, there := snapshot(t, dir)[layout.MovingFile]; !there {
		t.Fatal("the record went")
	}
	if len(log) != 1 || !strings.Contains(log[0], layout.MovingFile) || !strings.Contains(log[0], "held open") {
		t.Errorf("the log has %q", log)
	}
	move(map[string]byte{"profiles/sc.toml": 1}, "0 Desktop, 1 SC, 3 Elite")
	move(map[string]byte{"profiles/elite.toml": 2}, "0 Desktop, 1 SC, 2 Elite")
	move(map[string]byte{"profiles/elite.toml": 3}, "0 Desktop, 1 SC, 3 Elite")
	if _, _, err := NewProfileOn(dir, 2); err != nil {
		t.Fatal(err)
	}
	if got := placesOf(t, dir); got != "0 Desktop, 1 SC, 2 Profile 3, 3 Elite" {
		t.Errorf("places %q", got)
	}
}

func TestAMoveWhoseUndoFailsCounts(t *testing.T) {
	for name, to := range map[string]map[string]byte{
		"two change places": {"profiles/sc.toml": 2, "profiles/elite.toml": 1}, "one to a free place": {"profiles/sc.toml": 3, "profiles/elite.toml": 1}, "a round": aRound(),
	} {
		t.Run(name, func(t *testing.T) {
			dir := movingFolder(t, nil)
			version := placesVersion(t, dir)
			renames := 0
			newSaveWriter = func(dir string) *writer {
				w := newWriter(dir)
				rename := w.rename
				w.rename = func(from, to string) error {
					if strings.Contains(filepath.ToSlash(to), "/profiles/") {
						if renames++; renames > 1 {
							return errStopped
						}
					}
					return rename(from, to)
				}
				return w
			}
			t.Cleanup(func() { newSaveWriter = newWriter })
			res, err := MoveProfiles(dir, version, 5, to)
			newSaveWriter = newWriter
			if err != nil || res.Change != Apply || !res.Written {
				t.Fatalf("the move: %+v, %v", res, err)
			}
			want := placesOf(t, dir)
			if res.Version != placesVersion(t, dir) || res.Version == version {
				t.Errorf("version %q, the folder has %q", res.Version, placesVersion(t, dir))
			}
			cfg := loads(t, dir)
			for id, place := range to {
				if g := (&view{abs: cfg.Dir, cfg: cfg}).gameWith(id); g == nil || g.KB7 == nil || *g.KB7 != place {
					t.Errorf("%s isn't on place %d: %s", id, place, want)
				}
			}
			data, err := GameData(dir, "profiles/music.toml", true)
			if err != nil {
				t.Fatal(err)
			}
			if _, _, err := SaveGame(dir, "profiles/music.toml", Version(data), GameEdit{Name: "Songs", Program: "Music.exe"}); err != nil {
				t.Fatal(err)
			}
			if _, there := snapshot(t, dir)[layout.MovingFile]; there || placesOf(t, dir) != want {
				t.Errorf("after the next save: record %v, places %q, want %q", there, placesOf(t, dir), want)
			}
		})
	}
}
func TestMoveProfilesInAFolderThatIsRewritten(t *testing.T) {
	dir := legacyFolder(t, nil)
	cfg, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	g := cfg.Games[slices.IndexFunc(cfg.Games, func(g layout.Game) bool { return g.KB7 != nil })]
	rel, err := filepath.Rel(cfg.Dir, g.File)
	if err != nil {
		t.Fatal(err)
	}
	free := byte(slices.IndexFunc([]byte{0, 1, 2, 3, 4}, func(n byte) bool { return owner(cfg, n) == nil }))
	res, err := MoveProfiles(dir, PlacesVersion(cfg), 5, map[string]byte{filepath.ToSlash(rel): free})
	if err != nil {
		t.Fatal(err)
	}
	if res.Change != Apply {
		t.Errorf("change = %v", res.Change)
	}
	if at := gameNamed(t, loads(t, dir), g.Name); slotOf(at) != int(free) {
		t.Errorf("%s is on %d, want %d", g.Name, slotOf(at), free)
	}
}

func TestMoveProfilesLosesNoChangeThatComesMeanwhile(t *testing.T) {
	const byHand = "name = \"Elite by hand\"\n[devices]\nkb7 = 2\n"
	for write := range 4 {
		dir := movingFolder(t, nil)
		version := placesVersion(t, dir)
		meanwhile(t, write, func() { mustPut(t, dir, "profiles/elite.toml", byHand) })
		_, err := MoveProfiles(dir, version, 5, map[string]byte{"profiles/elite.toml": 1, "profiles/sc.toml": 2})
		newSaveWriter = newWriter
		if !errors.Is(err, ErrChanged) {
			t.Fatalf("write %d: %v", write, err)
		}
		if got := snapshot(t, dir)["profiles/elite.toml"]; got != byHand {
			t.Errorf("write %d: the change is gone: %q", write, got)
		}
		if got := placesOf(t, dir); got != "0 Desktop, 1 SC, 2 Elite by hand" {
			t.Errorf("write %d: places %q", write, got)
		}
	}
}

func TestNewProfileOnAChosenPlace(t *testing.T) {
	dir := movingFolder(t, nil)
	n, res, err := NewProfileOn(dir, 4)
	if err != nil || n != 4 || res.Change != Apply {
		t.Fatalf("NewProfileOn = %d, %v, %v", n, res.Change, err)
	}
	if got := placesOf(t, dir); got != "0 Desktop, 1 SC, 2 Elite, 4 Profile 5" {
		t.Errorf("places %q", got)
	}
	before := snapshot(t, dir)
	for _, place := range []byte{1, 5} {
		if _, _, err := NewProfileOn(dir, place); err == nil {
			t.Errorf("place %d was given away", place)
		}
	}
	if got := snapshot(t, dir); !reflect.DeepEqual(got, before) {
		t.Errorf("files changed: %v", keys(got))
	}
}

func TestNewProfileOnAPlaceWithoutItsFile(t *testing.T) {
	dir := movingFolder(t, map[string]string{"profiles/bare.toml": "name = \"Bare\"\n[devices]\nkb7 = 3\n"})
	n, _, err := NewProfileOn(dir, 3)
	if err != nil || n != 3 {
		t.Fatalf("NewProfileOn = %d, %v", n, err)
	}
	if got := placesOf(t, dir); got != "0 Desktop, 1 SC, 2 Elite, 3 Bare" {
		t.Errorf("places %q", got)
	}
	if profileOf(loads(t, dir), 3) == nil {
		t.Error("it still has no KB7 file")
	}
}

func TestAMoveKeepsItsRecordWhileTheFolderCannotBeRead(t *testing.T) {
	for name, c := range map[string]struct {
		fails func(n int) bool
		want  string
	}{
		"never began": {func(n int) bool { return n == 1 }, "0 Desktop, 1 SC, 2 Elite"},
		"put back":    {func(n int) bool { return n == 2 }, "0 Desktop, 1 SC, 2 Elite"},
		"half done":   {func(n int) bool { return n > 1 }, "0 Desktop, 1 Elite, 2 SC"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := movingFolder(t, nil)
			version := placesVersion(t, dir)
			music := textOf(t, dir, "profiles/music.toml")
			renames := 0
			newSaveWriter = func(dir string) *writer {
				w := newWriter(dir)
				rename := w.rename
				w.rename = func(from, to string) error {
					if strings.Contains(filepath.ToSlash(to), "/profiles/") {
						if renames++; c.fails(renames) {
							mustPut(t, dir, "profiles/music.toml", "[[")
							return errStopped
						}
					}
					return rename(from, to)
				}
				return w
			}
			t.Cleanup(func() { newSaveWriter = newWriter })
			_, err := MoveProfiles(dir, version, 5, map[string]byte{"profiles/sc.toml": 2, "profiles/elite.toml": 1})
			newSaveWriter = newWriter
			if !errors.Is(err, errStopped) {
				t.Fatalf("the move: %v", err)
			}
			if _, err := layout.Load(dir); err == nil {
				t.Fatal("the folder loads with a broken file")
			}
			mustPut(t, dir, "profiles/music.toml", music)
			if got := placesOf(t, dir); got != c.want {
				t.Errorf("places %q, want %q", got, c.want)
			}
			if _, there := snapshot(t, dir)[layout.MovingFile]; !there {
				t.Error("the record is gone")
			}
			data, err := GameData(dir, "profiles/music.toml", true)
			if err != nil {
				t.Fatal(err)
			}
			if _, _, err := SaveGame(dir, "profiles/music.toml", Version(data), GameEdit{Name: "Songs", Program: "Music.exe"}); err != nil {
				t.Fatal(err)
			}
			if _, there := snapshot(t, dir)[layout.MovingFile]; there || placesOf(t, dir) != c.want {
				t.Errorf("after the next save: record %v, places %q, want %q", there, placesOf(t, dir), c.want)
			}
		})
	}
}
