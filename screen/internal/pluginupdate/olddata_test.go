// SPDX-License-Identifier: GPL-2.0-or-later

package pluginupdate

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func withData(t *testing.T, s Store, dir, content string) {
	t.Helper()
	put(t, s.path(dir+"/version"), dir)
	switch content {
	case "":
	case "empty":
		if err := os.MkdirAll(s.path(dir+"/data/more"), 0700); err != nil {
			t.Fatal(err)
		}
	default:
		put(t, s.path(dir+"/data/save"), content)
	}
}

func saves(t *testing.T, s Store) map[string]string {
	t.Helper()
	got := map[string]string{}
	err := fs.WalkDir(os.DirFS(s.Dir), ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.Name() != "save" {
			return err
		}
		b, err := os.ReadFile(filepath.Join(s.Dir, path))
		got[path] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestRemovalKeepsOlderData(t *testing.T) {
	const kept = "backup/removed-plugins/game/data/save"
	const older = "backup/removed-plugins/game.3/data/save"
	for _, c := range []struct {
		live, saved string
		want        map[string]string
	}{
		{"new", "old", map[string]string{kept: "new", older: "old"}},
		{"empty", "old", map[string]string{kept: "old"}},
		{"", "old", map[string]string{kept: "old"}},
		{"new", "empty", map[string]string{kept: "new"}},
		{"new", "", map[string]string{kept: "new"}},
		{"empty", "empty", map[string]string{}},
	} {
		t.Run(c.live+" over "+c.saved, func(t *testing.T) {
			begin := func() (Store, *Exchange) {
				s := testStore(t)
				withData(t, s, "plugins/game", c.live)
				withData(t, s, removed+"game", c.saved)
				put(t, s.path(removed+"game.2/version"), "of another plugin")
				x, err := s.BeginRemoval("game")
				if err != nil {
					t.Fatal(err)
				}
				return s, x
			}
			s, x := begin()
			if err := errors.Join(x.Apply(), x.Finish()); err != nil {
				t.Fatal(err)
			}
			got := saves(t, s)
			if len(got) != len(c.want) {
				t.Error(got)
			}
			for path, content := range c.want {
				if got[path] != content {
					t.Errorf("%s: %q in %v", path, got[path], got)
				}
			}
			expectFile(t, s.path(removed+"game/version"), "plugins/game")
			expectFile(t, s.path(removed+"game.2/version"), "of another plugin")

			for i := range x.moves() {
				s, x := begin()
				before := saves(t, s)
				for _, m := range x.moves()[:i] {
					x.Step++
					if err := errors.Join(x.record(), s.move(m.from, m.to)); err != nil {
						t.Fatal(err)
					}
				}
				if _, err := New(s.Dir, "v0.3.0", s.Now, t.Logf).Recover(nil); err != nil {
					t.Fatal(i, err)
				}
				after := saves(t, s)
				for path, content := range before {
					if len(after) != len(before) || after[path] != content {
						t.Errorf("after a restart at step %d: %v", i, after)
					}
				}
				expectFile(t, s.path("plugins/game/version"), "plugins/game")
				expectFile(t, s.path(removed+"game/version"), removed+"game")
			}
		})
	}
}

func TestRecoverRefusesAFolderElsewhere(t *testing.T) {
	for _, journal := range []string{
		`{"ID":"game","Prior":"../plugins"}`,
		`{"ID":"game","Remove":true,"Removed":true,"Aside":"../plugins"}`,
		`{"ID":"game","Remove":true,"Removed":true,"Aside":"other"}`,
		`{"ID":"game","Remove":true,"Removed":true,"Empty":"version"}`,
	} {
		s := testStore(t)
		put(t, s.path("backup/plugin-update.json"), journal)
		if id, err := s.Recover(nil); err == nil || id != "" {
			t.Error(journal, id, err)
		}
	}
}

func TestRemovalKeepsAnEarlierCopyWithoutData(t *testing.T) {
	s := testStore(t)
	put(t, s.path(removed+"game/custom"), "mine")
	put(t, s.path(removed+"game.2/version"), "taken")
	put(t, s.path("plugins/game/version"), "current")
	x, err := s.BeginRemoval("game")
	if err != nil {
		t.Fatal(err)
	}
	if err := x.Apply(); err != nil {
		t.Fatal(err)
	}
	if err := x.Finish(); err != nil {
		t.Fatal(err)
	}
	expectFile(t, s.path(removed+"game/version"), "current")
	expectFile(t, s.path(removed+"game.2/version"), "taken")
	expectFile(t, s.path(removed+"game.3/custom"), "mine")
}

func TestRemovalKeepsBothEarlierCopies(t *testing.T) {
	s := testStore(t)
	put(t, s.path(previous+"game/version"), "original")
	put(t, s.path(removed+"game/version"), "mine")
	put(t, s.path("plugins/game/version"), "current")
	x, err := s.BeginRemoval("game")
	if err != nil {
		t.Fatal(err)
	}
	if err := x.Apply(); err != nil {
		t.Fatal(err)
	}
	if err := x.Finish(); err != nil {
		t.Fatal(err)
	}
	expectFile(t, s.path(removed+"game/version"), "current")
	expectFile(t, s.path(removed+"game.2/version"), "original")
	expectFile(t, s.path(removed+"game.3/version"), "mine")
}

func TestRemovalRefusesAnUnclearDataFolder(t *testing.T) {
	s := testStore(t)
	put(t, s.path("plugins/game/data"), "a file")
	if _, err := s.BeginRemoval("game"); err == nil {
		t.Fatal("removed a plugin whose data isn't a folder")
	}
}

func TestRestartDuringTheRemovalOfAnInstalledCopy(t *testing.T) {
	begin := func() (Store, *Exchange) {
		s := testStore(t)
		s.Fingerprint = func(dir string) (string, error) {
			b, err := os.ReadFile(filepath.Join(dir, "version"))
			return string(b), err
		}
		put(t, s.path("plugins/game/version"), "current")
		put(t, s.path(previous+"game/version"), "original")
		put(t, s.path(removed+"game/version"), "earlier")
		put(t, s.path(removed+"game/data/save"), "old")
		put(t, s.path(preferences+"game/choice.json"), `{"Files":"current","Saved":"other"}`)
		x, err := s.BeginRemoval("game")
		if err != nil {
			t.Fatal(err)
		}
		return s, x
	}
	s, x := begin()
	if err := errors.Join(x.Apply(), x.Finish()); err != nil {
		t.Fatal(err)
	}
	if h := s.History("game"); h != (History{Saved: "current"}) {
		t.Error(h)
	}
	expectFile(t, s.path(removed+"game/data/save"), "old")
	expectFile(t, s.path(removed+"game.2/version"), "original")
	expectFile(t, s.path(removed+"game.3/version"), "earlier")
	for i := range x.moves() {
		s, x := begin()
		for _, m := range x.moves()[:i] {
			x.Step++
			if err := errors.Join(x.record(), s.move(m.from, m.to)); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := s.Recover(nil); err != nil {
			t.Fatal(i, err)
		}
		expectFile(t, s.path("plugins/game/version"), "current")
		expectFile(t, s.path(previous+"game/version"), "original")
		expectFile(t, s.path(removed+"game/version"), "earlier")
		expectFile(t, s.path(removed+"game/data/save"), "old")
		if h := s.History("game"); h != (History{Files: "current", Saved: "other"}) {
			t.Error(i, h)
		}
	}
}
