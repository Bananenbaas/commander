// SPDX-License-Identifier: GPL-2.0-or-later

package folder

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"golang.org/x/sys/windows"
)

func TestUnitsKeepsADeviceWhoseSettingsCantBeRead(t *testing.T) {
	dir := t.TempDir()
	path := Path(dir, Device("acme-comet").Settings())
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("[device]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateFile(name, windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(h)
	if _, err := os.ReadFile(path); err == nil {
		t.Fatal("the file isn't locked")
	}
	if got := Units(dir); !slices.Equal(got, []Device{"acme-comet"}) {
		t.Errorf("%v", got)
	}
}
