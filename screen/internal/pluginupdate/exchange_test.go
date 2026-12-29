// SPDX-License-Identifier: GPL-2.0-or-later

package pluginupdate

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func put(t *testing.T, name, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
}

func expectFile(t *testing.T, path, want string) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil || string(b) != want {
		t.Fatalf("%s: got %q, want %q (%v)", path, b, want, err)
	}
}

func staged(t *testing.T, restore bool) (Store, *Exchange) {
	t.Helper()
	s := testStore(t)
	put(t, s.path("plugins/game/version"), "current")
	put(t, s.path("plugins/game/data/save"), "mine")
	put(t, s.path(previous+"game/version"), "previous")
	put(t, s.path(preferences+"game/marker"), "icons")
	if _, err := s.prepare("game"); err != nil {
		t.Fatal(err)
	}
	if !restore {
		put(t, s.path(work+"/incoming/game/version"), "new")
	}
	x, err := s.Begin("game", restore, "v1.0.0", Files{})
	if err != nil {
		t.Fatal(err)
	}
	return s, x
}

func TestRestartAtEveryMove(t *testing.T) {
	for _, restore := range []bool{false, true} {
		_, sample := staged(t, restore)
		for i := range sample.moves() {
			for _, before := range []bool{false, true} {
				s, x := staged(t, restore)
				for j, m := range x.moves()[:i+1] {
					x.Step = j + 1
					if err := x.record(); err != nil {
						t.Fatal(err)
					}
					if before && j == i {
						break
					}
					if err := s.move(m.from, m.to); err != nil {
						t.Fatal(err)
					}
				}
				restarted := New(s.Dir, "v0.3.0", s.Now, t.Logf)
				if _, err := restarted.Recover(func(string) bool { return false }); err != nil {
					t.Fatalf("restore=%t step=%d: %v", restore, i, err)
				}
				expectFile(t, s.path("plugins/game/version"), "current")
				expectFile(t, s.path("plugins/game/data/save"), "mine")
				expectFile(t, s.path(previous+"game/version"), "previous")
				expectFile(t, s.path(preferences+"game/marker"), "icons")
				if _, err := restarted.Recover(func(string) bool { return false }); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
}

func TestCompletedBeforeRestart(t *testing.T) {
	s, x := staged(t, false)
	if err := x.Apply(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Recover(func(id string) bool { return id == "game" }); err != nil {
		t.Fatal(err)
	}
	expectFile(t, s.path("plugins/game/version"), "new")
	expectFile(t, s.path("plugins/game/data/save"), "mine")
	expectFile(t, s.path(previous+"game/version"), "current")
}

func TestRollbackWithFirstSave(t *testing.T) {
	s := testStore(t)
	put(t, s.path("plugins/game/release"), "first")
	if _, err := s.prepare("game"); err != nil {
		t.Fatal(err)
	}
	put(t, s.path(work+"/incoming/game/release"), "second")
	x, err := s.Begin("game", false, "", Files{})
	if err != nil {
		t.Fatal(err)
	}
	if err = x.Apply(); err != nil {
		t.Fatal(err)
	}
	put(t, s.path("plugins/game/data/save"), "mine")
	if _, err = s.Recover(func(string) bool { return false }); err != nil {
		t.Fatal(err)
	}
	expectFile(t, s.path("plugins/game/data/save"), "mine")
	expectFile(t, s.path("plugins/game/release"), "first")
}

func TestInterruptedRollback(t *testing.T) {
	for _, restore := range []bool{false, true} {
		_, sample := staged(t, restore)
		for i := range sample.moves() {
			s, x := staged(t, restore)
			if err := x.Apply(); err != nil {
				t.Fatal(err)
			}
			steps := x.moves()
			for x.Step > i {
				step := steps[x.Step-1]
				if err := s.move(step.to, step.from); err != nil {
					t.Fatal(err)
				}
				x.Step--
				if x.Step == i {
					break
				}
				if err := x.record(); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := s.Recover(func(string) bool { return false }); err != nil {
				t.Fatal(err)
			}
			expectFile(t, s.path("plugins/game/version"), "current")
			expectFile(t, s.path("plugins/game/data/save"), "mine")
			expectFile(t, s.path(previous+"game/version"), "previous")
		}
	}
}

func TestIconChoices(t *testing.T) {
	s := testStore(t)
	live := s.path("plugins/game")
	name := "symbols/gear.png"
	put(t, filepath.Join(live, name), "a")
	for _, v := range []string{"b", "c"} {
		if _, err := s.prepare("game"); err != nil {
			t.Fatal(err)
		}
		put(t, s.path(work+"/incoming/game/"+name), v)
		put(t, s.path(work+"/incoming/game/symbols/"+v+".png"), v)
		x, err := s.Begin("game", false, "v1.0.0", Files{})
		if err != nil {
			t.Fatal(err)
		}
		if err = x.Apply(); err != nil {
			t.Fatal(err)
		}
		if err = x.Commit(); err != nil {
			t.Fatal(err)
		}
		if !s.History("game").Changed {
			t.Fatal("no icon change")
		}
		if v == "b" {
			expectFile(t, filepath.Join(s.IconDir("game", name, live), name), "a")
			if err = s.ChooseIcons("game", false); err != nil {
				t.Fatal(err)
			}
		}
		expectFile(t, filepath.Join(s.IconDir("game", name, live), name), "a")
		extra := "symbols/" + v + ".png"
		expectFile(t, filepath.Join(s.IconDir("game", extra, live), extra), v)
	}
	if err := s.ChooseIcons("game", true); err != nil {
		t.Fatal(err)
	}
	expectFile(t, filepath.Join(s.IconDir("game", name, live), name), "c")
}

func TestIconsAtGoingBack(t *testing.T) {
	s, x := staged(t, false)
	if err := x.Undo(); err != nil {
		t.Fatal(err)
	}
	name := "symbols/gear.png"
	live := s.path("plugins/game")
	put(t, filepath.Join(live, name), "new")
	put(t, filepath.Join(s.Previous("game"), name), "old")
	if _, err := s.prepare("game"); err != nil {
		t.Fatal(err)
	}
	x, err := s.Begin("game", true, "v1.1.0", Files{})
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(x.Apply(), x.Commit()); err != nil {
		t.Fatal(err)
	}
	if s.History("game").Changed {
		t.Fatal("asks about icons at going back")
	}
	expectFile(t, filepath.Join(s.IconDir("game", name, live), name), "old")
}

func TestUndoStopsWhenBothFoldersAreThere(t *testing.T) {
	s, x := staged(t, true)
	x.Step = 1
	if err := x.record(); err != nil {
		t.Fatal(err)
	}
	m := x.moves()[0]
	if err := s.move(m.from, m.to); err != nil {
		t.Fatal(err)
	}
	put(t, s.path("plugins/game/stray"), "other")
	if id, err := s.Recover(func(string) bool { return false }); err == nil || id != "game" {
		t.Fatal(id, err)
	}
	expectFile(t, s.path(m.to+"/data/save"), "mine")
	if err := s.Clean(); err == nil {
		t.Fatal("cleaned up an unfinished exchange")
	}
	if err := os.RemoveAll(s.path("plugins/game")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Recover(func(string) bool { return false }); err != nil {
		t.Fatal(err)
	}
	expectFile(t, s.path("plugins/game/data/save"), "mine")
}
