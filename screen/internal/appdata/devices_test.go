// SPDX-License-Identifier: GPL-2.0-or-later

package appdata

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestDevicesWithoutSettings(t *testing.T) {
	setDirs(t)
	off, names, err := LoadDevices()
	if err != nil || len(off) != 0 || len(names) != 0 || off == nil || names == nil {
		t.Fatalf("LoadDevices = %v, %v, %v; want empty, not nil", off, names, err)
	}
}

// TestDevicesRoundTrip: the modules switched off and the names given are
// kept with the other settings, unknown ids included, and saving none
// takes the table out.
func TestDevicesRoundTrip(t *testing.T) {
	roaming, _ := setDirs(t)
	if err := SaveTheme("dark"); err != nil {
		t.Fatal(err)
	}
	if err := SaveDevices([]string{"displaypad", "gone"}, map[string]string{"displaypad": "Stream pad", "gone": "Old"}); err != nil {
		t.Fatal(err)
	}
	off, names, err := LoadDevices()
	if err != nil || !reflect.DeepEqual(off, []string{"displaypad", "gone"}) ||
		!reflect.DeepEqual(names, map[string]string{"displaypad": "Stream pad", "gone": "Old"}) {
		t.Fatalf("LoadDevices = %v, %v, %v", off, names, err)
	}
	if theme, err := LoadTheme(); err != nil || theme != "dark" {
		t.Fatalf("the theme after saving the devices: %q, %v", theme, err)
	}
	// Another setting saved keeps the devices.
	if err := SaveTheme("light"); err != nil {
		t.Fatal(err)
	}
	if off, _, err := LoadDevices(); err != nil || len(off) != 2 {
		t.Fatalf("the devices after saving the theme: %v, %v", off, err)
	}
	raw, err := os.ReadFile(filepath.Join(roaming, appName, "settings.toml"))
	if err != nil || !strings.Contains(string(raw), "[devices]") {
		t.Fatalf("settings.toml: %s, %v", raw, err)
	}
	if err := SaveDevices(nil, nil); err != nil {
		t.Fatal(err)
	}
	raw, err = os.ReadFile(filepath.Join(roaming, appName, "settings.toml"))
	if err != nil || strings.Contains(string(raw), "devices") {
		t.Fatalf("settings.toml with no device off or named: %s, %v", raw, err)
	}
}

func TestDevicesReadByHand(t *testing.T) {
	roaming, _ := setDirs(t)
	path := filepath.Join(roaming, appName, "settings.toml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("theme = \"dark\"\n\n[devices]\noff = [\"g703\"]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	off, names, err := LoadDevices()
	if err != nil || !reflect.DeepEqual(off, []string{"g703"}) || len(names) != 0 {
		t.Fatalf("LoadDevices = %v, %v, %v", off, names, err)
	}
}

func TestSaveDevicesBadFile(t *testing.T) {
	roaming, _ := setDirs(t)
	path := filepath.Join(roaming, appName, "settings.toml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	bad := []byte("theme = \n")
	if err := os.WriteFile(path, bad, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := SaveDevices([]string{"displaypad"}, nil); err == nil {
		t.Fatal("SaveDevices wrote over a settings file it cannot read")
	}
	if got, _ := os.ReadFile(path); string(got) != string(bad) {
		t.Fatalf("the file was changed: %q", got)
	}
}

// TestSettingsErrorSaysWhichFailed: a settings file that cannot be read and
// one that cannot be saved each give a *SettingsError that says which, and
// that wraps the error of the file with its text unchanged.
func TestSettingsErrorSaysWhichFailed(t *testing.T) {
	roaming, _ := setDirs(t)
	path := filepath.Join(roaming, appName, "settings.toml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("theme = \n"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := SaveDevices([]string{"displaypad"}, nil)
	var se *SettingsError
	if !errors.As(err, &se) || !se.Read || err.Error() != se.Err.Error() || !strings.HasPrefix(err.Error(), "reading ") {
		t.Fatalf("a settings file that cannot be read: %#v", err)
	}

	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	full := errors.New("the disk is full")
	createTemp = func(string, string) (*os.File, error) { return nil, full }
	t.Cleanup(func() { createTemp = os.CreateTemp })
	err = SaveDevices([]string{"displaypad"}, nil)
	se = nil
	if !errors.As(err, &se) || se.Read || !errors.Is(err, full) || err.Error() != "writing the settings: the disk is full" {
		t.Fatalf("a settings file that cannot be saved: %#v", err)
	}
}

// TestDevicesPortable: a portable Commander keeps the [devices] table in
// its own settings file and writes nothing to %APPDATA%.
func TestDevicesPortable(t *testing.T) {
	roaming, _ := setDirs(t)
	dir := setPortable(t)
	if err := SaveDevices([]string{"displaypad"}, map[string]string{"displaypad": "Stream pad"}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "settings.toml"))
	if err != nil || !strings.Contains(string(raw), "[devices]") {
		t.Fatalf("portable settings.toml: %s, %v", raw, err)
	}
	if _, err := os.Stat(filepath.Join(roaming, appName)); !os.IsNotExist(err) {
		t.Fatalf("a portable Commander wrote to %%APPDATA%%: %v", err)
	}
	off, names, err := LoadDevices()
	if err != nil || !reflect.DeepEqual(off, []string{"displaypad"}) || names["displaypad"] != "Stream pad" {
		t.Fatalf("LoadDevices = %v, %v, %v", off, names, err)
	}
}
