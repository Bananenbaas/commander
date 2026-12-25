// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/layout"
)

func TestWhatWasSavedBeforeAStoppedRewriteGoesOn(t *testing.T) {
	const elite = "profiles/elite.toml"
	for name, c := range map[string]struct {
		change func(t *testing.T, dir string)
		check  func(t *testing.T, cfg *layout.Config)
	}{
		"a new name": {func(t *testing.T, dir string) {
			edit := GameEdit{Name: "Dangerous", ShortName: "ED", Program: "ed.exe", KB7: kb7(1), NoLayout: true}
			if _, _, err := SaveGame(dir, elite, fileVersion(t, dir, elite), edit); err != nil {
				t.Fatal(err)
			}
		}, func(t *testing.T, cfg *layout.Config) {
			if g := gameNamed(t, cfg, "Dangerous"); g.ShortName != "ED" || g.Program != "ed.exe" || slotOf(g) != -1 {
				t.Errorf("it is %+v", g)
			}
		}},
		"a new name for the default profile": {func(t *testing.T, dir string) {
			edit := GameEdit{Name: "Work", KB7: kb7(0), NoLayout: true}
			if _, _, err := SaveGame(dir, desktopID, fileVersion(t, dir, "profiles/desktop.toml"), edit); err != nil {
				t.Fatal(err)
			}
		}, func(t *testing.T, cfg *layout.Config) {
			if g := cfg.Desktop; g.Name != "Work" || g.ShortName != "Desk" || slotOf(g) != 0 {
				t.Errorf("it is %+v", g)
			}
		}},
		"a new one with the name of a layout": {func(t *testing.T, dir string) {
			if _, _, err := SaveGame(dir, "", "", GameEdit{Name: "Spare", Program: "spare.exe", NoLayout: true}); err != nil {
				t.Fatal(err)
			}
		}, func(t *testing.T, cfg *layout.Config) {
			if g := gameNamed(t, cfg, "Spare"); g.Program != "spare.exe" || slotOf(g) != -1 {
				t.Errorf("it is %+v", g)
			}
			if g := gameNamed(t, cfg, "Spare 2"); slotOf(g) != 3 || profileOf(cfg, 3) == nil {
				t.Errorf("the layout went to %+v", g)
			}
		}},
		"a deleted one": {func(t *testing.T, dir string) {
			if _, err := DeleteGame(dir, elite, fileVersion(t, dir, elite), DeleteOpts{NoLayout: true}); err != nil {
				t.Fatal(err)
			}
		}, func(t *testing.T, cfg *layout.Config) {
			for _, g := range cfg.Games {
				if g.Name == "Elite" {
					t.Errorf("it came back: %+v", g)
				}
			}
		}},
	} {
		t.Run(name, func(t *testing.T) {
			dir := stoppedAtReady(t, nil)
			c.change(t, dir)
			for stop := 1; ; stop++ {
				rel, data, err := LayoutFile(dir, 1)
				if err != nil {
					t.Fatal(err)
				}
				f, err := layout.DecodeFile(data)
				if err != nil {
					t.Fatal(err)
				}
				failed := failWrites(t, stop)
				_, err = SaveButtons(dir, 1, ButtonsVersion(rel, f), f.Buttons)
				if !failed() {
					if err != nil {
						t.Fatal(err)
					}
					break
				}
			}
			cfg := loads(t, dir)
			c.check(t, cfg)
			for _, spare := range []string{"Spare", "Profile 5"} {
				gameNamed(t, cfg, spare)
			}
			if cfg.Legacy || fileThere(dir, layout.RewriteFolder) {
				t.Errorf("the rewrite is not finished: %v", keys(snapshot(t, dir)))
			}
		})
	}
}
