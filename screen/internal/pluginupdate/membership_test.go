// SPDX-License-Identifier: GPL-2.0-or-later

package pluginupdate

import (
	"os"
	"testing"
)

func stagedMembership(t *testing.T, install bool) (Store, *Exchange) {
	t.Helper()
	s := testStore(t)
	put(t, s.path(previous+"game/version"), "previous")
	put(t, s.path(preferences+"game/choice"), "keep")
	put(t, s.path(removed+"game/version"), "saved")
	put(t, s.path(removed+"game/data/save"), "mine")
	if install {
		if _, err := s.prepare("game"); err != nil {
			t.Fatal(err)
		}
		put(t, s.path(work+"/incoming/game/version"), "new")
	} else {
		put(t, s.path("plugins/game/version"), "live")
	}
	x, err := s.BeginMembership("game", install)
	if err != nil {
		t.Fatal(err)
	}
	return s, x
}

func TestRestartDuringInstallAndRemoval(t *testing.T) {
	for _, install := range []bool{false, true} {
		_, sample := stagedMembership(t, install)
		for i := range sample.moves() {
			for _, before := range []bool{true, false} {
				s, x := stagedMembership(t, install)
				for j, m := range x.moves()[:i+1] {
					x.Step = j + 1
					if err := x.record(); err != nil {
						t.Fatal(err)
					}
					if before && i == j {
						break
					}
					if err := s.move(m.from, m.to); err != nil {
						t.Fatal(err)
					}
				}
				restarted := New(s.Dir, "v0.3.0", s.Now, t.Logf)
				forgot := false
				restarted.Forget = func(id string, added bool) error {
					forgot = id == "game" && added == install
					return nil
				}
				for range 2 {
					if _, err := restarted.Recover(func(string) bool { return true }); err != nil {
						t.Fatalf("install=%t step=%d before=%t: %v", install, i, before, err)
					}
				}
				done := !before && i+1 == len(x.moves())
				if forgot != done || s.Exists("plugins/game") != (done == install) {
					t.Fatalf("install=%t step=%d before=%t forgot=%t", install, i, before, forgot)
				}
				if !done {
					expectFile(t, s.path(previous+"game/version"), "previous")
					expectFile(t, s.path(preferences+"game/choice"), "keep")
					expectFile(t, s.path(removed+"game/version"), "saved")
					if !install {
						expectFile(t, s.path("plugins/game/version"), "live")
					}
				} else if s.HasPrevious("game") || s.Exists(preferences+"game") {
					t.Fatal("previous version or icon choice survived")
				}
				if done && install {
					expectFile(t, s.path("plugins/game/version"), "new")
					expectFile(t, s.path("plugins/game/data/save"), "mine")
				} else {
					expectFile(t, s.path(removed+"game/data/save"), "mine")
				}
				if done && !install {
					expectFile(t, s.path(removed+"game/version"), "live")
				}
			}
		}
	}
}

func TestPluginFolderIgnoringCase(t *testing.T) {
	s := testStore(t)
	put(t, s.path("plugins/Game/other"), "untouched")
	if s.Vacant("game") == nil {
		t.Fatal("allowed a second copy")
	}
	expectFile(t, s.path("plugins/Game/other"), "untouched")
	if err := os.Symlink(s.path("plugins/Game"), s.path("plugins/link")); err != nil {
		t.Skip(err)
	}
	if _, err := s.BeginMembership("link", false); err == nil {
		t.Fatal("accepted a link")
	}
	expectFile(t, s.path("plugins/Game/other"), "untouched")
}
