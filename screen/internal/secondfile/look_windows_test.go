// SPDX-License-Identifier: GPL-2.0-or-later

package secondfile

import (
	"testing"

	"golang.org/x/sys/windows"
)

func hold(t *testing.T, path string, share uint32) (letGo func()) {
	t.Helper()
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateFile(name, windows.GENERIC_READ, share, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	open := true
	letGo = func() {
		if open {
			open = false
			windows.CloseHandle(h)
		}
	}
	t.Cleanup(letGo)
	return letGo
}

func TestAFileThatAnotherProgramHolds(t *testing.T) {
	b := newBench(t)
	letGo := hold(t, b.write(t, ownName, ownData), 0)
	if got := b.Look(); got != Unreadable {
		t.Errorf("Look = %v", got)
	}
	if got := b.Fetch(t.Context()); got != CantSave {
		t.Errorf("Fetch = %q", got)
	}
	if isThere(b.at(ownName + ".new")) {
		t.Error("the download stays")
	}
	letGo()
	b.holds(t, map[string]string{ownName: ownData})
}

func TestAnOldFileThatIsHeldStaysNoted(t *testing.T) {
	b := newBench(t)
	old := b.write(t, oldName, "old")
	letGo := hold(t, old, windows.FILE_SHARE_READ)
	note(t, old)
	b.Tidy()
	noted(t, old)
	letGo()
	b.Tidy()
	noted(t)
	b.holds(t, map[string]string{})
}

func TestAScannerThatHoldsTheDownloadForAMoment(t *testing.T) {
	b := newBench(t)
	rename, tries := b.rename, 0
	var letGo func()
	b.rename = func(from, to string) error {
		if tries++; tries == 1 {
			letGo = hold(t, from, windows.FILE_SHARE_READ)
		}
		if tries == 3 {
			letGo()
		}
		return rename(from, to)
	}
	if got := b.Fetch(t.Context()); got != Fetched || tries != 3 {
		t.Errorf("Fetch = %q after %d tries", got, tries)
	}
}
