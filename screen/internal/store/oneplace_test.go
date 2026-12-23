// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"reflect"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/layout"
)

// One place for each profile on a device (docs/design/one-profile.md): a
// game profile is on the KB7 at a place of its own or not on it, taken off
// and put on with a save of its page.

const deskKB7File = "[[button]]\npage = 1\nposition = 3\ntitle = \"Mail\"\naction = [\"M\"]\n"

func bytePtr(n byte) *byte { return &n }

// TestTakeOffKeepsTheFile: a game profile saved without a KB7 place is off
// the KB7; its KB7 file stays as it was, its place is free, and while its
// game runs the KB7 shows the default profile's.
func TestTakeOffKeepsTheFile(t *testing.T) {
	dir := scFolder(t, nil)
	_, res, err := SaveGame(dir, "profiles/sc.toml", fileVersion(t, dir, "profiles/sc.toml"), GameEdit{Name: "SC", Program: "StarCitizen.exe"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Change != Apply {
		t.Errorf("change = %v, want an Apply", res.Change)
	}
	after := snapshot(t, dir)
	if after["devices/kb7/profiles/sc.toml"] != keptKB7File {
		t.Errorf("the KB7 file changed: %q", after["devices/kb7/profiles/sc.toml"])
	}
	if _, on := gameOf(t, dir, "profiles/sc.toml").Devices["kb7"]; on {
		t.Error("SC is still on the KB7")
	}
	cfg := loads(t, dir)
	for _, p := range cfg.Profiles {
		if p.Number == 1 {
			t.Errorf("profile 1 is still in use: %+v", p)
		}
	}
	if p, g := cfg.Choose([]string{"StarCitizen.exe"}); p != 0 || g == nil || g.Name != "SC" {
		t.Errorf("Choose = %d, %+v; want the default profile's 0 for SC", p, g)
	}
	// The place is free: a new profile on the KB7's page gets it.
	if n, _, err := NewProfile(dir); err != nil || n != 1 {
		t.Errorf("NewProfile = %d, %v; want the free place 1", n, err)
	}
}

// TestPutOnBringsTheFileBack: put on again, on the lowest free place, the
// game profile has its KB7 file byte for byte as before it was taken off.
func TestPutOnBringsTheFileBack(t *testing.T) {
	dir := scFolder(t, map[string]string{
		"profiles/elite.toml":             "name = \"Elite\"\nprogram = \"Elite.exe\"\norder = 2\n[devices]\nkb7 = 2\n",
		"devices/kb7/profiles/elite.toml": "",
	})
	if _, _, err := SaveGame(dir, "profiles/sc.toml", fileVersion(t, dir, "profiles/sc.toml"), GameEdit{Name: "SC", Program: "StarCitizen.exe"}); err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, dir)
	_, res, err := SaveGame(dir, "profiles/sc.toml", fileVersion(t, dir, "profiles/sc.toml"), GameEdit{Name: "SC", Program: "StarCitizen.exe", KB7: bytePtr(1)})
	if err != nil {
		t.Fatal(err)
	}
	if res.Change != Apply {
		t.Errorf("change = %v, want an Apply", res.Change)
	}
	after := snapshot(t, dir)
	if after["devices/kb7/profiles/sc.toml"] != keptKB7File {
		t.Errorf("the KB7 file is %q, want %q", after["devices/kb7/profiles/sc.toml"], keptKB7File)
	}
	for rel, data := range before {
		if rel != "profiles/sc.toml" && after[rel] != data {
			t.Errorf("%s changed", rel)
		}
	}
	cfg := loads(t, dir)
	if p, g := cfg.Choose([]string{"StarCitizen.exe"}); p != 1 || g == nil || g.Name != "SC" {
		t.Errorf("Choose = %d, %+v", p, g)
	}
}

// TestPutOnWithoutAFileCopiesTheDefault: a game profile put on the KB7
// that has no KB7 settings kept gets a copy of the default profile's, as a
// new game profile does (before, it got an empty file).
func TestPutOnWithoutAFileCopiesTheDefault(t *testing.T) {
	dir := gameFolder(t, map[string]string{
		"devices/kb7/profiles/desktop.toml": deskKB7File,
		"profiles/elite.toml":               "name = \"Elite\"\nprogram = \"Elite.exe\"\n",
	})
	if _, _, err := SaveGame(dir, "profiles/elite.toml", fileVersion(t, dir, "profiles/elite.toml"), GameEdit{Name: "Elite", Program: "Elite.exe", KB7: bytePtr(1)}); err != nil {
		t.Fatal(err)
	}
	cfg := loads(t, dir)
	var desk, elite *layout.Profile
	for i := range cfg.Profiles {
		switch cfg.Profiles[i].Number {
		case 0:
			desk = &cfg.Profiles[i]
		case 1:
			elite = &cfg.Profiles[i]
		}
	}
	if desk == nil || elite == nil {
		t.Fatalf("profiles = %+v", cfg.Profiles)
	}
	if len(elite.Buttons) != 1 || !reflect.DeepEqual(elite.Buttons, desk.Buttons) {
		t.Errorf("Elite's buttons %+v, want the default profile's %+v", elite.Buttons, desk.Buttons)
	}
	if got := snapshot(t, dir)["devices/kb7/profiles/desktop.toml"]; got != deskKB7File {
		t.Errorf("the default profile's file changed: %q", got)
	}
}

// TestPutOnWithNoPlaceFree: with every place in use, a place another game
// profile is on is refused and nothing is written. The window does not ask
// then; it says that all places are in use.
func TestPutOnWithNoPlaceFree(t *testing.T) {
	files := map[string]string{"profiles/off.toml": "name = \"Off\"\nprogram = \"Off.exe\"\n"}
	for _, n := range []string{"1", "2", "3", "4"} {
		files["profiles/g"+n+".toml"] = "name = \"G" + n + "\"\nprogram = \"G" + n + ".exe\"\n[devices]\nkb7 = " + n + "\n"
		files["devices/kb7/profiles/g"+n+".toml"] = ""
	}
	dir := gameFolder(t, files)
	before := snapshot(t, dir)
	for _, n := range []byte{0, 1, 4} {
		_, _, err := SaveGame(dir, "profiles/off.toml", fileVersion(t, dir, "profiles/off.toml"), GameEdit{Name: "Off", Program: "Off.exe", KB7: bytePtr(n)})
		if err == nil || !strings.Contains(err.Error(), "uses this profile") {
			t.Errorf("place %d: %v, want a refusal", n, err)
		}
	}
	if got := snapshot(t, dir); !reflect.DeepEqual(got, before) {
		t.Errorf("files changed: %v", keys(got))
	}
}

// TestDefaultCannotBeTakenOff: the default profile is on every device; a
// save that takes it off the KB7 is refused and writes nothing.
func TestDefaultCannotBeTakenOff(t *testing.T) {
	dir := scFolder(t, nil)
	before := snapshot(t, dir)
	_, _, err := SaveGame(dir, "desktop", fileVersion(t, dir, "profiles/desktop.toml"), GameEdit{Name: "Desktop"})
	if err == nil || err.Error() != "Desktop needs a KB7 profile." {
		t.Errorf("err = %v", err)
	}
	if got := snapshot(t, dir); !reflect.DeepEqual(got, before) {
		t.Errorf("files changed: %v", keys(got))
	}
}

// TestOldFoldersLoadUnchanged: a game file without [devices] kb7 (the
// "(don't switch)" of before) is a game profile off the KB7, in a folder
// kept per game profile and in one with layouts in its root; loading reads
// both as they are and writes nothing.
func TestOldFoldersLoadUnchanged(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"per game profile": {
			"profiles/desktop.toml":             "[devices]\nkb7 = 0\n",
			"devices/kb7/profiles/desktop.toml": "",
			"profiles/music.toml":               "name = \"Music\"\nprogram = \"Music.exe\"\n",
		},
		"layouts in the root": {
			"kb7-desktop.toml":    "profile = 0\n",
			"profiles/music.toml": "name = \"Music\"\nprogram = \"Music.exe\"\n",
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir := folder(t, files)
			before := snapshot(t, dir)
			for _, load := range []func(string) (*layout.Config, error){layout.Load, Load} {
				cfg, err := load(dir)
				if err != nil {
					t.Fatal(err)
				}
				if len(cfg.Games) != 1 || cfg.Games[0].Name != "Music" || cfg.Games[0].KB7 != nil {
					t.Errorf("games = %+v", cfg.Games)
				}
				if p, g := cfg.Choose([]string{"Music.exe"}); p != 0 || g == nil {
					t.Errorf("Choose = %d, %+v; want the default profile's 0", p, g)
				}
			}
			if _, err := GameData(dir, "profiles/music.toml", true); err != nil {
				t.Fatal(err)
			}
			if got := snapshot(t, dir); !reflect.DeepEqual(got, before) {
				t.Errorf("loading wrote: %v", keys(got))
			}
		})
	}
}

// TestLoadKeptWithoutAFileCopiesTheDefault: a kept game profile that was on
// the KB7 without a KB7 file comes back on a free place with a copy of the
// default profile's, as a save gives.
func TestLoadKeptWithoutAFileCopiesTheDefault(t *testing.T) {
	dir := gameFolder(t, map[string]string{
		"devices/kb7/profiles/desktop.toml":  deskKB7File,
		"backup/deleted/sc/profiles/sc.toml": keptGameFile,
	})
	if _, _, err := LoadKept(dir, "sc", false); err != nil {
		t.Fatal(err)
	}
	if got := snapshot(t, dir)["devices/kb7/profiles/sc.toml"]; !strings.Contains(got, `title = "Mail"`) {
		t.Errorf("SC's KB7 file = %q, want a copy of the default profile's", got)
	}
}
