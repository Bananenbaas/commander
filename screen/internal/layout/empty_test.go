// SPDX-License-Identifier: GPL-2.0-or-later

package layout

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A new, empty configuration folder, as the installer makes it, loads as a
// configuration without profiles, so Commander starts with nothing set up.
func TestLoadEmptyFolder(t *testing.T) {
	dir := t.TempDir()
	// Commander's own folder of a portable Commander holds a settings.toml
	// one level down; it is not a layout.
	if err := os.MkdirAll(filepath.Join(dir, "commander"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "commander"), "settings.toml", "check_updates = false\n")
	c, err := Load(dir)
	if err != nil {
		t.Fatalf("Load(empty folder) = %v", err)
	}
	if len(c.Profiles) != 0 || len(c.Games) != 0 || c.Desktop != nil {
		t.Fatalf("Load(empty folder) = %+v, want nothing set up", c)
	}
	if c.DesktopProfile() != 0 {
		t.Errorf("DesktopProfile = %d, want 0", c.DesktopProfile())
	}
	abs, _ := filepath.Abs(dir)
	if c.Dir != abs {
		t.Errorf("Dir = %q, want %q", c.Dir, abs)
	}
}

// kb7screen's commands keep refusing a folder without layout files.
func TestLoadLayoutsRefusesAnEmptyFolder(t *testing.T) {
	dir := t.TempDir()
	if _, err := LoadLayouts(dir); err == nil || !strings.Contains(err.Error(), "no *.toml layout files") {
		t.Fatalf("LoadLayouts(empty folder) = %v, want the error about no layout files", err)
	}
	write(t, dir, "desktop.toml", desktopTOML)
	c, err := LoadLayouts(dir)
	if err != nil || len(c.Profiles) != 1 {
		t.Fatalf("LoadLayouts with a layout = %+v, %v", c, err)
	}
	if _, err := LoadLayouts(filepath.Join(dir, "missing")); err == nil {
		t.Fatal("LoadLayouts(missing folder) = nil error")
	}
}
