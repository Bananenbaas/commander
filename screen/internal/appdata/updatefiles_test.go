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
	const newFile, oldFile = `D:\My games\commander.exe.new`, `D:\My games\commander.exe.old-2`
	if err := SaveUpdateFiles(newFile, oldFile); err != nil {
		t.Fatal(err)
	}
	if n, o, err := LoadUpdateFiles(); err != nil || n != newFile || o != oldFile {
		t.Errorf("LoadUpdateFiles = %q, %q, %v", n, o, err)
	}
	path := filepath.Join(roaming, "Commander", "settings.toml")
	raw, _ := os.ReadFile(path)
	if !strings.Contains(string(raw), `update_new = "D:\\My games\\commander.exe.new"`) || !strings.Contains(string(raw), `update_old = "D:\\My games\\commander.exe.old-2"`) {
		t.Errorf("not as the installer reads it:\n%s", raw)
	}
	if err := SaveUpdateFiles("", ""); err != nil {
		t.Fatal(err)
	}
	if raw, _ := os.ReadFile(path); strings.Contains(string(raw), "update_") {
		t.Errorf("the keys stay:\n%s", raw)
	}
}
