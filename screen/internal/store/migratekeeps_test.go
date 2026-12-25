// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"errors"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/layout"
)

func linkedLayout(extra map[string]string) map[string]string {
	files := map[string]string{
		"desk.toml":             "profile = 0\n",
		"flight.toml":           "profile = 1\nswitch_when_running = \"sim.exe\"\n",
		"profiles/desktop.toml": "name = \"Desktop\"\n[devices]\nkb7 = 0\n",
	}
	for rel, data := range extra {
		files[rel] = data
	}
	return files
}

func TestMigrationMakesNoDefaultProfile(t *testing.T) {
	for name, extra := range map[string]map[string]string{
		"with the program's name": {"settings.toml": "default = \"profiles/sim.toml\"\n"},
		"with the layout's name": {
			"settings.toml": "default = \"profiles/flight.toml\"\n",
			layout.PadProfilesFolder + "/flight.toml": "[[button]]\nposition = 2\naction = [\"A\"]\n",
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir := folder(t, linkedLayout(extra))
			rewriteNow(t, dir, 0)
			cfg := mustLoad(t, dir)
			if g := gameNamed(t, cfg, "sim"); cfg.Desktop.Name != "Desktop" || g.Program != "sim.exe" || slotOf(g) != 1 {
				t.Errorf("the default profile is %+v, the game profile of the program %+v", cfg.Desktop, g)
			}
		})
	}
}

func TestMigrationTakesNoOtherButtonsOnTheDisplayPad(t *testing.T) {
	other := layout.PadProfilesFolder + "/sim.toml"
	dir := folder(t, linkedLayout(map[string]string{other: "[[button]]\nposition = 2\ntitle = \"Other\"\naction = [\"A\"]\n"}))
	rewriteNow(t, dir, 0)
	pad, err := layout.LoadPad(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	cfg := mustLoad(t, dir)
	if got := pad.ShownFile(gameNamed(t, cfg, "sim"), cfg.Desktop); got != "desktop.toml" {
		t.Errorf("the DisplayPad shows %s, and showed the default profile's before", got)
	}
}

func TestAMigrationThatStopsKeepsTheProgram(t *testing.T) {
	for stop := 1; ; stop++ {
		dir := folder(t, linkedLayout(nil))
		failed := failWrites(t, stop)
		_, _, err := SaveGame(dir, "", "", GameEdit{Name: "Other", Program: "other.exe", NoLayout: true})
		stopped := failed()
		if stopped != errors.Is(err, errStopped) {
			t.Fatalf("stop %d: %v", stop, err)
		}
		if _, g := mustLoad(t, dir).Choose([]string{"sim.exe"}); g == nil {
			t.Errorf("stop %d: no game profile has sim.exe anymore", stop)
		}
		if !stopped {
			return
		}
	}
}
