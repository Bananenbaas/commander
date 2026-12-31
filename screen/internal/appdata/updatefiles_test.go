// SPDX-License-Identifier: GPL-2.0-or-later

package appdata

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUpdateFiles(t *testing.T) {
	roaming, _ := setDirs(t)
	want := UpdateFiles{New: `D:\My games\commander.exe.new`, Old: `D:\My games\commander.exe.old-2`, OldSum: strings.Repeat("a1", 32)}
	if err := SaveUpdateFiles(want); err != nil {
		t.Fatal(err)
	}
	if got, err := LoadUpdateFiles(); err != nil || got != want {
		t.Errorf("LoadUpdateFiles = %q, %v", got, err)
	}
	path := filepath.Join(roaming, "Commander", "settings.toml")
	raw, _ := os.ReadFile(path)
	if !strings.Contains(string(raw), `update_new = "D:\\My games\\commander.exe.new"`) || !strings.Contains(string(raw), `update_old = "D:\\My games\\commander.exe.old-2"`) {
		t.Errorf("not as the installer reads it:\n%s", raw)
	}
	if err := SaveUpdateFiles(UpdateFiles{}); err != nil {
		t.Fatal(err)
	}
	if raw, _ := os.ReadFile(path); strings.Contains(string(raw), "update_") {
		t.Errorf("the keys stay:\n%s", raw)
	}
}

func TestUpdateFilesBesideASettingOfAnotherKind(t *testing.T) {
	roaming, _ := setDirs(t)
	path := filepath.Join(roaming, "Commander", "settings.toml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("theme = 3\nupdate_old = \"commander.exe.old-5\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadTheme(); err == nil {
		t.Fatal("the theme can be read")
	}
	if got, err := LoadUpdateFiles(); err != nil || got.Old != "commander.exe.old-5" {
		t.Errorf("LoadUpdateFiles = %q, %v", got, err)
	}
}
