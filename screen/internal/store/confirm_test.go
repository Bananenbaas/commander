// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/action"
	"github.com/Bananenbaas/commander/screen/internal/layout"
)

const ejectButton = `[[button]]
page = 1
position = 0
title = "Eject"
action = ["plugin star-citizen eject"]
confirm_off = ["plugin star-citizen eject"]
`

func textOf(t *testing.T, dir, rel string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestACopiedGameProfileAsksToHoldAgain(t *testing.T) {
	kept := func(t *testing.T, dir string) {
		t.Helper()
		if got := textOf(t, dir, "devices/kb7/profiles/desktop.toml"); !strings.Contains(got, "confirm_off") {
			t.Errorf("the game profile that was copied lost its own choice:\n%s", got)
		}
	}
	files := map[string]string{"devices/kb7/profiles/desktop.toml": ejectButton}
	for name, tt := range map[string]struct {
		copy func(dir string) error
		rel  string
	}{
		"duplicated": {func(dir string) error { _, _, err := DuplicateProfile(dir, 0); return err }, "devices/kb7/profiles/desktop-copy.toml"},
		"new":        {func(dir string) error { _, _, err := NewProfile(dir); return err }, "devices/kb7/profiles/profile-3.toml"},
		"new with a program": {func(dir string) error {
			n := byte(3)
			_, _, err := SaveGame(dir, "", "", GameEdit{Name: "Other", Program: "other.exe", KB7: &n})
			return err
		}, "devices/kb7/profiles/other.toml"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := profileFolder(t, files)
			if err := tt.copy(dir); err != nil {
				t.Fatal(err)
			}
			if got := textOf(t, dir, tt.rel); strings.Contains(got, "confirm_off") || !strings.Contains(got, "plugin star-citizen eject") {
				t.Errorf("the copy:\n%s", got)
			}
			kept(t, dir)
		})
	}
}

func TestASharedProfileThatIsSplitAsksToHoldAgain(t *testing.T) {
	dir := folder(t, map[string]string{
		"kb7.toml":              "profile = 0\n\n" + ejectButton,
		"profiles/desktop.toml": "name = \"Desktop\"\n[devices]\nkb7 = 0\n",
		"profiles/sc.toml":      "name = \"Star Citizen\"\nprogram = \"sc.exe\"\norder = 1\n[devices]\nkb7 = 0\n",
	})
	v, err := openView(dir, viewOpts{rewrite: true})
	if err != nil {
		t.Fatal(err)
	}
	own, copied := string(v.files(nil)["devices/kb7/profiles/desktop.toml"]), string(v.files(nil)["devices/kb7/profiles/sc.toml"])
	if !strings.Contains(own, "confirm_off") {
		t.Errorf("the first game profile lost its choice:\n%s", own)
	}
	if strings.Contains(copied, "confirm_off") || !strings.Contains(copied, "plugin star-citizen eject") {
		t.Errorf("the copy:\n%s", copied)
	}
}

func TestSwitchingTheHoldOffReloadsTheKB7(t *testing.T) {
	button := layout.Button{Page: 1, Action: steps(t, "plugin sc eject")}
	off := button
	off.ConfirmOff = []action.Plugin{{Plugin: "sc", Action: "eject"}}
	old, now := &layout.Profile{Buttons: []layout.Button{button}}, &layout.Profile{Buttons: []layout.Button{off}}
	if a, b := Decide(old, now), Decide(now, old); a != Reload || b != Reload {
		t.Errorf("off %v, on again %v, want a reload", a, b)
	}
}
