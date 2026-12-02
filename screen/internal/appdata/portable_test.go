// SPDX-License-Identifier: GPL-2.0-or-later

package appdata

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// setPortable makes the package portable in a new folder for one test.
func setPortable(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "config", "commander")
	SetPortable(dir)
	t.Cleanup(func() { SetPortable("") })
	return dir
}

// A portable Commander keeps its settings, both logs and WebView2's data in
// its own folder and writes nothing to %APPDATA% or %LOCALAPPDATA%.
func TestPortablePaths(t *testing.T) {
	roaming, local := setDirs(t)
	dir := setPortable(t)
	if got := Portable(); got != dir {
		t.Fatalf("Portable = %q, want %q", got, dir)
	}
	for name, got := range map[string]string{
		"commander.log": LogPath(),
		"window.log":    WindowLogPath(),
		"WebView2":      WebView2Dir(),
	} {
		if want := filepath.Join(dir, name); got != want {
			t.Errorf("%s at %q, want %q", name, got, want)
		}
	}
	if err := SaveTheme("dark"); err != nil {
		t.Fatal(err)
	}
	if err := SaveCheckUpdates(true); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "settings.toml"))
	if err != nil {
		t.Fatalf("portable settings: %v", err)
	}
	if bytes.Contains(raw, []byte("folder")) {
		t.Errorf("portable settings have a folder key:\n%s", raw)
	}
	if on, err := LoadCheckUpdates(); err != nil || !on {
		t.Errorf("LoadCheckUpdates = %v, %v", on, err)
	}
	w, err := OpenLog()
	if err != nil {
		t.Fatal(err)
	}
	fmt.Fprintln(w, "portable line")
	w.Close()
	if lines := readLines(t, filepath.Join(dir, "commander.log")); len(lines) != 1 {
		t.Errorf("portable log = %q", lines)
	}
	for _, d := range []string{roaming, local} {
		if entries, _ := os.ReadDir(d); len(entries) != 0 {
			t.Errorf("%s was written to: %v", d, entries)
		}
	}
}

// A portable Commander never remembers a folder.
func TestPortableSaveFolderRefused(t *testing.T) {
	setDirs(t)
	dir := setPortable(t)
	if err := SaveFolder(`D:\elsewhere`); err == nil {
		t.Fatal("SaveFolder worked for a portable Commander")
	}
	if _, err := os.Stat(filepath.Join(dir, "settings.toml")); !os.IsNotExist(err) {
		t.Errorf("SaveFolder wrote the settings: %v", err)
	}
	if got, err := LoadFolder(); err != nil || got != "" {
		t.Errorf("LoadFolder = %q, %v", got, err)
	}
}

// SetPortable("") goes back to the user's folders.
func TestNotPortable(t *testing.T) {
	_, local := setDirs(t)
	SetPortable(filepath.Join(t.TempDir(), "x"))
	SetPortable("")
	if Portable() != "" {
		t.Fatal("still portable")
	}
	if got, want := LogPath(), filepath.Join(local, "Commander", "commander.log"); got != want {
		t.Errorf("LogPath = %q, want %q", got, want)
	}
}

// Settings saved without a folder have no folder key, and those with one
// keep it as the installer reads it.
func TestFolderKeyOnlyWhenSet(t *testing.T) {
	roaming, _ := setDirs(t)
	if err := SaveTheme("light"); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(roaming, "Commander", "settings.toml")
	raw, _ := os.ReadFile(path)
	if bytes.Contains(raw, []byte("folder")) {
		t.Errorf("settings without a folder have the key:\n%s", raw)
	}
	if err := SaveFolder(`D:\kb7 config`); err != nil {
		t.Fatal(err)
	}
	raw, _ = os.ReadFile(path)
	if !bytes.Contains(raw, []byte(`folder = "D:\\kb7 config"`)) {
		t.Errorf("settings file:\n%s", raw)
	}
}
