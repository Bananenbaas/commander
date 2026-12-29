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
	off, names, _, err := LoadDevices()
	if err != nil || len(off) != 0 || len(names) != 0 || off == nil || names == nil {
		t.Fatalf("LoadDevices = %v, %v, %v; want empty, not nil", off, names, err)
	}
}

func TestDevicesRoundTrip(t *testing.T) {
	roaming, _ := setDirs(t)
	if err := SaveTheme("dark"); err != nil {
		t.Fatal(err)
	}
	if err := SaveDevices([]string{"displaypad", "gone"}, map[string]string{"displaypad": "Stream pad", "gone": "Old"}, nil); err != nil {
		t.Fatal(err)
	}
	off, names, _, err := LoadDevices()
	if err != nil || !reflect.DeepEqual(off, []string{"displaypad", "gone"}) ||
		!reflect.DeepEqual(names, map[string]string{"displaypad": "Stream pad", "gone": "Old"}) {
		t.Fatalf("LoadDevices = %v, %v, %v", off, names, err)
	}
	if theme, err := LoadTheme(); err != nil || theme != "dark" {
		t.Fatalf("the theme after saving the devices: %q, %v", theme, err)
	}
	if err := SaveTheme("light"); err != nil {
		t.Fatal(err)
	}
	if off, _, _, err := LoadDevices(); err != nil || len(off) != 2 {
		t.Fatalf("the devices after saving the theme: %v, %v", off, err)
	}
	raw, err := os.ReadFile(filepath.Join(roaming, appName, "settings.toml"))
	if err != nil || !strings.Contains(string(raw), "[devices]") {
		t.Fatalf("settings.toml: %s, %v", raw, err)
	}
	if err := SaveDevices(nil, nil, nil); err != nil {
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
	off, names, _, err := LoadDevices()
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
	if err := SaveDevices([]string{"displaypad"}, nil, nil); err == nil {
		t.Fatal("SaveDevices wrote over a settings file it cannot read")
	}
	if got, _ := os.ReadFile(path); string(got) != string(bad) {
		t.Fatalf("the file was changed: %q", got)
	}
}

func TestSettingsErrorSaysWhichFailed(t *testing.T) {
	roaming, _ := setDirs(t)
	path := filepath.Join(roaming, appName, "settings.toml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("theme = \n"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := SaveDevices([]string{"displaypad"}, nil, nil)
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
	err = SaveDevices([]string{"displaypad"}, nil, nil)
	se = nil
	if !errors.As(err, &se) || se.Read || !errors.Is(err, full) || err.Error() != "writing the settings: the disk is full" {
		t.Fatalf("a settings file that cannot be saved: %#v", err)
	}
}

func TestDevicesPortable(t *testing.T) {
	roaming, _ := setDirs(t)
	dir := setPortable(t)
	if err := SaveDevices([]string{"displaypad"}, map[string]string{"displaypad": "Stream pad"}, nil); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "settings.toml"))
	if err != nil || !strings.Contains(string(raw), "[devices]") {
		t.Fatalf("portable settings.toml: %s, %v", raw, err)
	}
	if _, err := os.Stat(filepath.Join(roaming, appName)); !os.IsNotExist(err) {
		t.Fatalf("a portable Commander wrote to %%APPDATA%%: %v", err)
	}
	off, names, _, err := LoadDevices()
	if err != nil || !reflect.DeepEqual(off, []string{"displaypad"}) || names["displaypad"] != "Stream pad" {
		t.Fatalf("LoadDevices = %v, %v, %v", off, names, err)
	}
}

func TestOrderOfTheDevices(t *testing.T) {
	roaming, _ := setDirs(t)
	if err := SaveDevices(nil, nil, []string{"everest", "kb7"}); err != nil {
		t.Fatal(err)
	}
	if off, names, order, err := LoadDevices(); err != nil || len(off) != 0 || len(names) != 0 || !reflect.DeepEqual(order, []string{"everest", "kb7"}) {
		t.Fatalf("LoadDevices = %v, %v, %v, %v", off, names, order, err)
	}
	if err := SaveTheme("light"); err != nil {
		t.Fatal(err)
	}
	if _, _, order, err := LoadDevices(); err != nil || len(order) != 2 {
		t.Errorf("after another setting: %v, %v", order, err)
	}
	raw, err := os.ReadFile(filepath.Join(roaming, appName, "settings.toml"))
	if err != nil || !strings.Contains(string(raw), "[devices]\n  order = [\"everest\", \"kb7\"]\n") {
		t.Errorf("settings.toml: %s, %v", raw, err)
	}
}

func TestOrderOfTheProfiles(t *testing.T) {
	setDirs(t)
	if order, err := LoadProfileOrder(); err != nil || len(order) != 0 {
		t.Fatalf("without settings: %v, %v", order, err)
	}
	want := []string{"profiles/b.toml", "profiles/a.toml"}
	if err := SaveProfileOrder(want); err != nil {
		t.Fatal(err)
	}
	if err := SaveDevices([]string{"g703"}, nil, nil); err != nil {
		t.Fatal(err)
	}
	if order, err := LoadProfileOrder(); err != nil || !reflect.DeepEqual(order, want) {
		t.Errorf("read back: %v, %v", order, err)
	}
}

func TestOrderThatCanNotBeSaved(t *testing.T) {
	setDirs(t)
	createTemp = func(string, string) (*os.File, error) { return nil, errors.New("the disk is full") }
	t.Cleanup(func() { createTemp = os.CreateTemp })
	var se *SettingsError
	if err := SaveProfileOrder([]string{"profiles/a.toml"}); !errors.As(err, &se) || se.Read {
		t.Errorf("error %#v", err)
	}
}
