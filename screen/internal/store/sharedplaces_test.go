// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"image/color"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/gameswitch"
	"github.com/Bananenbaas/commander/screen/internal/layout"
)

const sharedLayout = `profile = 1
name = "Star Citizen"

[[button]]
page = 1
position = 0
title = "Gear"
symbol = "media/symbols/gear.png"
color = "#00FF00"
action = ["N"]

[[button]]
page = 2
position = 3
picture = "media/pictures/map.png"
picture_zoom = 2.0
action = ["game Elite"]

[light]
fps = 25

[[light.layer]]
effect = "static"
color = "#102030"

[stored_light]
color = "#405060"
brightness = 60
`

func sharedFolder(t *testing.T, extra map[string]string) string {
	t.Helper()
	files := map[string]string{
		"spare.toml":             "",
		"four.toml":              "",
		"desk.toml":              "profile = 0\nname = \"Desktop\"\n[[button]]\npage = 1\nposition = 0\ntitle = \"Elite\"\naction = [\"game Elite\"]\n",
		"sc.toml":                sharedLayout,
		"media/symbols/gear.png": string(pngBytes(t, color.NRGBA{R: 255, G: 255, B: 255, A: 255})),
		"media/pictures/map.png": string(pngBytes(t, color.NRGBA{B: 255, A: 255})),
		"devices/displaypad/profiles/desktop.toml": "[[button]]\nposition = 2\ntitle = \"Elite\"\naction = [\"game Elite\"]\n",
	}
	for k, v := range extra {
		files[k] = v
	}
	return legacyFolder(t, files)
}

func TestLaterGameProfilesLeaveTheKB7(t *testing.T) {
	third := "name = \"Third\"\nprogram = \"third.exe\"\norder = 4\n[devices]\nkb7 = 1\n"
	desktopShares := "name = \"Desktop\"\n[devices]\nkb7 = 1\n"
	for _, c := range []struct {
		name  string
		extra map[string]string
		def   string
		on    map[string]int
		off   []string
	}{
		{"two", nil, "Desktop", map[string]int{"Desktop": 0, "Star Citizen": 1}, []string{"Elite"}},
		{"three", map[string]string{"profiles/third.toml": third},
			"Desktop", map[string]int{"Desktop": 0, "Star Citizen": 1}, []string{"Elite", "Third"}},
		{"Desktop first", map[string]string{"profiles/desktop.toml": desktopShares, "desk.toml": ""},
			"Desktop", map[string]int{"Desktop": 1}, []string{"Star Citizen", "Elite"}},
		{"Desktop later", map[string]string{"profiles/desktop.toml": "order = 9\n" + desktopShares, "desk.toml": "", "settings.toml": "default = \"profiles/sc.toml\"\n"},
			"Star Citizen", map[string]int{"Star Citizen": 1}, []string{"Desktop", "Elite"}},
		{"the default profile has the highest order", map[string]string{"settings.toml": "default = \"profiles/elite.toml\"\n"},
			"Elite", map[string]int{"Desktop": 0, "Elite": 1}, []string{"Star Citizen"}},
		{"beside a layout no game profile uses", map[string]string{"spare.toml": "profile = 3\nname = \"Spare\"\n"},
			"Desktop", map[string]int{"Desktop": 0, "Star Citizen": 1, "Spare": 3}, []string{"Elite"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := sharedFolder(t, c.extra)
			shared, err := layout.DecodeFile([]byte(sharedLayout))
			if err != nil {
				t.Fatal(err)
			}
			copied, err := layout.ProfileOf(shared).Encode()
			if err != nil {
				t.Fatal(err)
			}
			before := mustLoad(t, dir)
			planned, err := Load(dir)
			if err != nil {
				t.Fatal(err)
			}
			rewriteNow(t, dir, 1)
			for what, cfg := range map[string]*layout.Config{"planned": planned, "saved": mustLoad(t, dir)} {
				if cfg.Desktop == nil || cfg.Desktop.Name != c.def || int(cfg.DesktopProfile()) != c.on[c.def] {
					t.Errorf("%s: default profile %+v on %d, want %s on %d", what, cfg.Desktop, cfg.DesktopProfile(), c.def, c.on[c.def])
				}
				if len(cfg.Profiles) != len(c.on) {
					t.Errorf("%s: %d KB7 profiles, want %d", what, len(cfg.Profiles), len(c.on))
				}
				for name, slot := range c.on {
					if g := gameNamed(t, cfg, name); slotOf(g) != slot || profileOf(cfg, byte(slot)) == nil {
						t.Errorf("%s: %s is on %d, want %d", what, name, slotOf(g), slot)
					}
				}
				for _, name := range c.off {
					was, g := gameNamed(t, before, name), gameNamed(t, cfg, name)
					if slotOf(g) != -1 {
						t.Errorf("%s: %s is on %d, want off the KB7", what, name, slotOf(g))
					}
					if g.ShortName != was.ShortName || g.Program != was.Program || g.Order != was.Order {
						t.Errorf("%s: %s = %+v, was %+v", what, name, g, was)
					}
					if g.Program != "" {
						if p, by := cfg.Choose([]string{g.Program}); int(p) != c.on[c.def] || by == nil || by.Name != name {
							t.Errorf("%s: %s shows KB7 profile %d by %+v, want the default profile's %d", what, g.Program, p, by, c.on[c.def])
						}
					}
				}
			}
			files := snapshot(t, dir)
			for _, name := range append([]string{gameNamed(t, before, c.def).Name}, c.off...) {
				g := gameNamed(t, before, name)
				if slotOf(g) != 1 {
					continue
				}
				if got := files[layout.KB7FileOf(g)]; got != string(copied) {
					t.Errorf("%s has not the layout it had:\n%s\nwant\n%s", name, got, copied)
				}
			}
		})
	}
}

func TestSharedKB7ProfileWithoutALayout(t *testing.T) {
	dir := sharedFolder(t, map[string]string{
		"profiles/sc.toml":    "name = \"Star Citizen\"\nprogram = \"sc.exe\"\norder = 1\n[devices]\nkb7 = 2\n",
		"profiles/elite.toml": "name = \"Elite\"\nprogram = \"elite.exe\"\norder = 2\n[devices]\nkb7 = 2\n",
	})
	rewriteNow(t, dir, 0)
	cfg := mustLoad(t, dir)
	if sc, elite := gameNamed(t, cfg, "Star Citizen"), gameNamed(t, cfg, "Elite"); slotOf(sc) != 2 || slotOf(elite) != -1 {
		t.Errorf("Star Citizen on %d, Elite on %d; want 2 and off the KB7", slotOf(sc), slotOf(elite))
	}
	if profileOf(cfg, 2) != nil || profileOf(cfg, 3) != nil || profileOf(cfg, 4) != nil {
		t.Errorf("KB7 profiles = %+v", cfg.Profiles)
	}
}

func TestPutOnAfterSharing(t *testing.T) {
	dir := sharedFolder(t, nil)
	was := profileOf(mustLoad(t, dir), 1)
	rewriteNow(t, dir, 0)
	kept := snapshot(t, dir)["devices/kb7/profiles/elite.toml"]
	if kept == "" {
		t.Fatal("Elite's KB7 file was not kept")
	}
	if _, _, err := SaveGame(dir, "profiles/elite.toml", fileVersion(t, dir, "profiles/elite.toml"), GameEdit{Name: "Elite", Program: "elite.exe", KB7: bytePtr(2)}); err != nil {
		t.Fatal(err)
	}
	if got := snapshot(t, dir)["devices/kb7/profiles/elite.toml"]; got != kept {
		t.Errorf("Put on changed Elite's KB7 file:\n%s\nwas\n%s", got, kept)
	}
	p := profileOf(mustLoad(t, dir), 2)
	if p == nil {
		t.Fatal("Elite is not on KB7 profile 2")
	}
	if p.Name != "Elite" || !reflect.DeepEqual(p.Buttons, was.Buttons) || !reflect.DeepEqual(p.Light, was.Light) || !reflect.DeepEqual(p.StoredLight, was.StoredLight) {
		t.Errorf("Elite on the KB7 = %+v\nbefore the first save %+v", p, was)
	}
}

func TestStepsToAGameProfileThatLeftTheKB7(t *testing.T) {
	dir := sharedFolder(t, nil)
	rewriteNow(t, dir, 0)
	rewriteNow(t, dir, 1)
	cfg := mustLoad(t, dir)
	if g, ok := gameswitch.Find(gameswitch.Pick{Name: "Elite"}, cfg.Games, cfg.Desktop); !ok || g == nil || g.Name != "Elite" {
		t.Errorf("the step finds %+v, %v", g, ok)
	}
	steps := []string{
		"devices/kb7/profiles/desktop.toml",
		"devices/kb7/profiles/sc.toml",
		"devices/kb7/profiles/elite.toml",
		"devices/displaypad/profiles/desktop.toml",
	}
	files := snapshot(t, dir)
	for _, rel := range steps {
		if !strings.Contains(files[rel], "game Elite") {
			t.Errorf("%s lost its step:\n%s", rel, files[rel])
		}
	}
	if _, _, err := SaveGame(dir, "profiles/elite.toml", fileVersion(t, dir, "profiles/elite.toml"), GameEdit{Name: "Elite 2", Program: "elite.exe"}); err != nil {
		t.Fatal(err)
	}
	files = snapshot(t, dir)
	for _, rel := range steps {
		if !strings.Contains(files[rel], "game Elite 2") {
			t.Errorf("%s does not follow the rename:\n%s", rel, files[rel])
		}
	}
	mustLoad(t, dir)
	if _, err := layout.LoadPad(filepath.Clean(dir), nil); err != nil {
		t.Error(err)
	}
}
