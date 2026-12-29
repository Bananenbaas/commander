// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/layout"
)

var errStopped = errors.New("disk full")

func failWrites(t *testing.T, stops ...int) (failed func() bool) {
	t.Helper()
	calls, hit := 0, false
	stop := func() bool {
		calls++
		if slices.Contains(stops, calls) {
			hit = true
			return true
		}
		return false
	}
	newSaveWriter = func(dir string) *writer {
		w := newWriter(dir)
		write, rename := w.writeFile, w.rename
		w.writeFile = func(path string, data []byte) error {
			if stop() {
				return errStopped
			}
			return write(path, data)
		}
		w.rename = func(from, to string) error {
			if stop() {
				return errStopped
			}
			return rename(from, to)
		}
		return w
	}
	t.Cleanup(func() { newSaveWriter = newWriter })
	return func() bool {
		newSaveWriter = newWriter
		return hit
	}
}

func scIsWhole(t *testing.T, dir string) {
	t.Helper()
	files := []string{"profiles/sc.toml", "devices/kb7/profiles/sc.toml", "devices/displaypad/profiles/sc.toml"}
	in := ""
	if kept := listKept(t, dir); len(kept) == 1 {
		in = "backup/deleted/sc/"
	}
	there := snapshot(t, dir)
	if _, active := there[files[0]]; active {
		in = ""
	}
	for _, rel := range files {
		if _, ok := there[in+rel]; !ok {
			t.Errorf("%s is not there: %v", in+rel, keys(there))
		}
	}
}

func TestAStopHalfWayLeavesAWholeFolder(t *testing.T) {
	kept := func(t *testing.T) string {
		dir := scFolder(t, nil)
		if _, err := DeleteGame(dir, "profiles/sc.toml", fileVersion(t, dir, "profiles/sc.toml"), DeleteOpts{}); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	keptAndTaken := func(t *testing.T) string {
		dir := kept(t)
		if _, _, err := SaveGame(dir, "", "", GameEdit{Name: "Elite", Program: "elite.exe", KB7: kb7(1)}); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	load := func(t *testing.T, dir string) error {
		_, _, err := LoadKept(dir, "sc", false)
		return err
	}
	whole := func(t *testing.T) string { return scFolder(t, nil) }
	for _, c := range []struct {
		name  string
		dir   func(t *testing.T) string
		do    func(t *testing.T, dir string) error
		check func(t *testing.T, dir string)
	}{
		{"a new game profile on the KB7", whole, func(t *testing.T, dir string) error {
			_, _, err := SaveGame(dir, "", "", GameEdit{Name: "Elite", Program: "elite.exe", KB7: kb7(2)})
			return err
		}, scIsWhole},
		{"a new KB7 profile", whole, func(t *testing.T, dir string) error {
			_, _, err := NewProfile(dir)
			return err
		}, scIsWhole},
		{"a copy of a game profile", whole, func(t *testing.T, dir string) error {
			_, _, err := DuplicateGame(dir, "profiles/sc.toml", CopyOpts{})
			return err
		}, scIsWhole},
		{"another default profile", whole, func(t *testing.T, dir string) error {
			_, err := SetDefault(dir, "profiles/sc.toml", fileVersion(t, dir, "profiles/sc.toml"), false)
			return err
		}, func(t *testing.T, dir string) {
			cfg := loads(t, dir)
			if _, g := cfg.Choose([]string{"StarCitizen.exe"}); g == nil && cfg.Desktop.Name != "SC" {
				t.Error("SC lost its program and is not the default profile")
			}
		}},
		{"a delete that keeps the files", whole, func(t *testing.T, dir string) error {
			_, err := DeleteGame(dir, "profiles/sc.toml", fileVersion(t, dir, "profiles/sc.toml"), DeleteOpts{})
			return err
		}, scIsWhole},
		{"a kept game profile put back", kept, load, scIsWhole},
		{"a kept game profile put back on another profile", keptAndTaken, load, scIsWhole},
	} {
		t.Run(c.name, func(t *testing.T) {
			for stop := 1; ; stop++ {
				dir := c.dir(t)
				failed := failWrites(t, stop)
				err := c.do(t, dir)
				stopped := failed()
				if stopped != errors.Is(err, errStopped) || !stopped && err != nil {
					t.Fatalf("stop %d: err = %v", stop, err)
				}
				cfg := loads(t, dir)
				for _, g := range append([]layout.Game{*cfg.Desktop}, cfg.Games...) {
					if g.KB7 != nil && !fileThere(dir, layout.KB7FileOf(&g)) {
						t.Errorf("stop %d: %s is on the KB7 without its file", stop, g.Name)
					}
				}
				c.check(t, dir)
				if !stopped {
					if stop < 3 {
						t.Fatalf("only %d writes", stop-1)
					}
					return
				}
			}
		})
	}
}

func TestSaveSidesTellsWhenAFileIsNotPutBack(t *testing.T) {
	dir := handFolder(t)
	sc, scBase := buttonsOf(t, dir, scRel)
	desk, deskBase := buttonsOf(t, dir, deskRel)
	failed := failWrites(t, 3, 4)
	res, err := SaveSides(dir, []Side{
		{Slot: 1, Base: scBase, Buttons: without(sc, 1, 1)},
		{Slot: 0, Base: deskBase, Buttons: without(desk, 1, 0)},
	})
	if !failed() || !errors.Is(err, errStopped) {
		t.Fatalf("err = %v, want the write error", err)
	}
	if !res.Written {
		t.Error("Written = false, but the first file has its new bytes")
	}
	if want := "could not put " + scRel + " back"; !strings.Contains(err.Error(), want) {
		t.Errorf("err = %v, want it to say %q", err, want)
	}
}

func TestSaveSidesOfTheDisplayPadLeavesTheRootLayouts(t *testing.T) {
	dir := legacyFolder(t, nil)
	before := snapshot(t, dir)
	if _, err := SaveSides(dir, []Side{
		{Pad: "sc.toml", Base: PadButtonsVersion(&layout.PadFile{}), PadButtons: []layout.PadButton{{Position: 0, Title: "Mail", Action: []string{"A"}}}},
	}); err != nil {
		t.Fatal(err)
	}
	after := snapshot(t, dir)
	delete(after, "devices/displaypad/profiles/sc.toml")
	if !reflect.DeepEqual(after, before) {
		t.Errorf("the folder has %v, had %v", keys(after), keys(before))
	}
}

func TestRewriteLeavesStagedFilesThatDoNotFit(t *testing.T) {
	plain := legacyFolder(t, nil)
	rewriteNow(t, plain, 0)
	want := withoutBackups(snapshot(t, plain))
	dir := legacyFolder(t, map[string]string{
		stagedProfiles + "/sc.toml": "[[button]]\npage = 9\nposition = 0\naction = [\"A\"]\n",
		stagedGames + "/sc.toml":    "name = \"Old\"\n",
		layout.LeftoversFile:        "sc.toml\n",
		stagedReady:                 "\n",
	})
	rewriteNow(t, dir, 0)
	if got := withoutBackups(snapshot(t, dir)); !reflect.DeepEqual(got, want) {
		t.Errorf("the folder has %v, want %v", keys(got), keys(want))
	}
}

func TestLoadKeptNeverGivesDesktopItsFileBack(t *testing.T) {
	dir := scFolder(t, map[string]string{"profiles/desktop.toml": "name = \"Desktop\"\n[devices]\nkb7 = 0\n"})
	if _, err := SetDefault(dir, "profiles/sc.toml", fileVersion(t, dir, "profiles/sc.toml"), false); err != nil {
		t.Fatal(err)
	}
	if _, err := DeleteGame(dir, "profiles/desktop.toml", fileVersion(t, dir, "profiles/desktop.toml"), DeleteOpts{}); err != nil {
		t.Fatal(err)
	}
	kept := listKept(t, dir)
	if len(kept) != 1 {
		t.Fatalf("kept = %+v", kept)
	}
	file, _, err := LoadKept(dir, kept[0].ID, false)
	if err != nil || file != "profiles/desktop-2.toml" {
		t.Errorf("file = %q, %v", file, err)
	}
	loads(t, dir)
}

func TestPutLeavesTheFileReadableForOthers(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no such mode")
	}
	dir := t.TempDir()
	if err := newWriter(dir).put("a.toml", []byte("a = 1\n")); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(filepath.Join(dir, "a.toml")); err != nil || fi.Mode().Perm() != 0o644 {
		t.Errorf("%v, %v", fi, err)
	}
}
