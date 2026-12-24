// SPDX-License-Identifier: GPL-2.0-or-later

package appdata

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

func TestAPartThatCannotBeDeletedKeepsTheNewerOnes(t *testing.T) {
	path := filepath.Join(t.TempDir(), logName)
	for n := 1; n <= 3; n++ {
		if err := os.WriteFile(partPath(path, n), make([]byte, 100), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	name, err := windows.UTF16PtrFromString(partPath(path, 3))
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateFile(name, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	pruneParts(path, 0, false)
	windows.CloseHandle(h)
	if got := parts(path); len(got) != 3 {
		t.Fatalf("parts left = %v, want all 3 while the oldest is in use", got)
	}
	pruneParts(path, 0, false)
	if got := parts(path); len(got) != 0 {
		t.Fatalf("parts left = %v, want none", got)
	}
}
