// SPDX-License-Identifier: GPL-2.0-or-later

package layout

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	paths "github.com/Bananenbaas/commander/screen/internal/folder"
)

const dockText = `[dock]
clock = "analog"
menu_color = "#F0CC20"
screensaver = true
screensaver_after = 30
screensaver_shows = "cpu"
screen_off = false
screen_off_after = 3600

[dock.menus]
clock = true
profile = false
lighting = true
volume = false
brightness = true
pc_info = false
`

func TestEverestDockFile(t *testing.T) {
	dir := t.TempDir()
	if d, err := LoadEverestDock(dir); d != nil || err != nil {
		t.Fatal(d, err)
	}
	path := paths.Path(dir, EverestSettingsFile)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(text string) {
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("")
	if d, err := LoadEverestDock(dir); d != nil || err != nil {
		t.Fatal(d, err)
	}
	write(dockText)
	d, err := LoadEverestDock(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := EverestDock{
		Clock: "analog", MenuColor: "#F0CC20", Screensaver: true, ScreensaverAfter: 30, ScreensaverShows: "cpu", ScreenOffAfter: 3600,
		Menus: EverestMenus{Clock: true, Lighting: true, Brightness: true},
	}
	if *d != want {
		t.Fatalf("%+v", d)
	}
	out, err := EverestSettings{Dock: d}.Encode()
	if err != nil {
		t.Fatal(err)
	}
	if again, err := DecodeEverestSettings(out); err != nil || *again.Dock != want {
		t.Fatalf("%s: %v", out, err)
	}
	write(strings.Replace(dockText, "30", "4", 1))
	if _, err := LoadEverestDock(dir); err == nil || !strings.HasPrefix(err.Error(), "devices/everest/settings.toml: line 5: ") {
		t.Fatal(err)
	}
}

func TestEverestDockErrorsHaveLines(t *testing.T) {
	for _, c := range []struct {
		old, line string
		at        string
	}{
		{`clock = "analog"`, `clock = "round"`, "line 2"},
		{`menu_color = "#F0CC20"`, `menu_color = "yellow"`, "line 3"},
		{`menu_color = "#F0CC20"`, `menu_color = "#FFF"`, "line 3"},
		{`screensaver = true`, `screensaver = 1`, "line 4"},
		{`screensaver_after = 30`, `screensaver_after = 3601`, "line 5"},
		{`screensaver_after = 30`, `screensaver_after = 30.5`, "line 5"},
		{`screensaver_shows = "cpu"`, `screensaver_shows = "games"`, "line 6"},
		{`screen_off_after = 3600`, `screen_off_after = 4`, "line 8"},
		{`screen_off_after = 3600`, `screen_of_after = 3600`, "line 8"},
		{`screen_off = false`, ``, "line 1"},
		{`pc_info = false`, ``, "line 1"},
		{`pc_info = false`, `apm = true`, "line 16"},
	} {
		_, err := DecodeEverestSettings([]byte(strings.Replace(dockText, c.old, c.line, 1)))
		if err == nil || !strings.Contains(err.Error(), c.at) {
			t.Errorf("%q: %v, want %s", c.line, err, c.at)
		}
	}
	for _, text := range []string{"[dock]\n", "[other]\n", "dock = 3\n", strings.ReplaceAll(dockText[strings.Index(dockText, "[dock.menus]"):], "true", "false")} {
		if _, err := DecodeEverestSettings([]byte(text)); err == nil {
			t.Errorf("accepted %q", text)
		}
	}
	none := EverestDockDefault()
	none.Menus = EverestMenus{}
	if none.Check() == nil {
		t.Error("accepted a dock without a menu")
	}
	if err := EverestDockDefault().Check(); err != nil {
		t.Error(err)
	}
}
