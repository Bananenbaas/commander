// SPDX-License-Identifier: GPL-2.0-or-later

package appdata

import (
	"reflect"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/deviceupdate"
)

func TestDeviceChecksInheritUntilChosen(t *testing.T) {
	roaming, _ := setDirs(t)
	writeSettings(t, roaming, "check_updates = true\ntheme = 'light'\n")
	want := func(value bool) {
		t.Helper()
		if on, err := LoadCheckDeviceUpdates(); err != nil || on != value {
			t.Fatalf("device checks %t, %v, want %t", on, err, value)
		}
	}
	want(true)
	if err := SaveCheckUpdates(false); err != nil {
		t.Fatal(err)
	}
	want(false)
	if err := SaveCheckDeviceUpdates(false); err != nil {
		t.Fatal(err)
	}
	if err := SaveCheckUpdates(true); err != nil {
		t.Fatal(err)
	}
	want(false)
	h := deviceupdate.History{Checked: 35, Release: 0x0150, Learned: map[string]string{"0150": "0.0.0.26"}, Entries: []deviceupdate.Entry{{Version: "0.0.0.27", Date: "2026-11-26", Lines: []string{"One", "Two"}}}}
	if err := SaveDeviceHistory(h); err != nil {
		t.Fatal(err)
	}
	got, err := LoadDeviceHistory()
	if err != nil || !reflect.DeepEqual(got, h) {
		t.Fatal(got, err)
	}
	if theme, _ := LoadTheme(); theme != "light" {
		t.Fatal(theme)
	}
	want(false)
}

func TestPluginUpdatesStartOff(t *testing.T) {
	dir, _ := setDirs(t)
	writeSettings(t, dir, "check_updates = true\ncheck_device_updates = true\n")
	if on, next, err := LoadPluginUpdates(); err != nil || on || next != 0 {
		t.Fatal(on, next, err)
	}
	if err := SavePluginUpdates(true); err != nil {
		t.Fatal(err)
	}
	if err := SaveNextPluginUpdate(123); err != nil {
		t.Fatal(err)
	}
	if on, next, err := LoadPluginUpdates(); err != nil || !on || next != 123 {
		t.Fatal(on, next, err)
	}
	if err := SavePluginUpdates(false); err != nil {
		t.Fatal(err)
	}
	if on, _, err := LoadPluginUpdates(); err != nil || on {
		t.Fatal(on, err)
	}
	if on, err := LoadCheckDeviceUpdates(); err != nil || !on {
		t.Fatal(on, err)
	}
}
