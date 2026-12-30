// SPDX-License-Identifier: GPL-2.0-or-later

package appdata

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDevicesThatAreNotConnectedShowUntilTurnedOff(t *testing.T) {
	roaming, _ := setDirs(t)
	want := func(when string, value bool) {
		t.Helper()
		if on, err := LoadShowDisconnected(); err != nil || on != value {
			t.Fatalf("%s: %t, %v; want %t", when, on, err, value)
		}
	}
	want("without a file", true)
	writeSettings(t, roaming, "theme = 'light'\nside_width = 300\n")
	want("without the key", true)
	for _, on := range []bool{false, true, false} {
		if err := SaveShowDisconnected(on); err != nil {
			t.Fatal(err)
		}
		want("after a save", on)
	}
	raw, err := os.ReadFile(filepath.Join(roaming, appName, "settings.toml"))
	if err != nil || !strings.Contains(string(raw), "show_disconnected_devices = false\n") {
		t.Errorf("%v, the file:\n%s", err, raw)
	}
	if theme, _ := LoadTheme(); theme != "light" {
		t.Errorf("the theme became %q", theme)
	}
	writeSettings(t, roaming, "show_disconnected_devices = 'yes'\n")
	if _, err := LoadShowDisconnected(); err == nil {
		t.Error("a value that isn't true or false is taken")
	}
}

func TestTakeOverPortableTakesTheSidebarSwitch(t *testing.T) {
	path := consentSettings(t)
	home, config, file := portableFile(t)
	for _, c := range []struct {
		name  string
		own   *bool
		given string
		want  bool
	}{
		{"off in the portable one", nil, "show_disconnected_devices = false\n", false},
		{"on in the portable one", new(false), "show_disconnected_devices = true\n", true},
		{"no key", new(false), "theme = \"dark\"\n", false},
		{"no key in either", nil, "theme = \"dark\"\n", true},
	} {
		putSettings(t, path, settings{ShowDisconnected: c.own})
		putText(t, file, c.given)
		mustTakeOver(t, home, config)
		if on, err := LoadShowDisconnected(); err != nil || on != c.want {
			t.Errorf("%s: %t, %v; want %t", c.name, on, err, c.want)
		}
	}
}
