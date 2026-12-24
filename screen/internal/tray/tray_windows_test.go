// SPDX-License-Identifier: GPL-2.0-or-later

//go:build amd64

package tray

import (
	"testing"
	"unsafe"
)

func TestStructSizesAMD64(t *testing.T) {
	cases := []struct {
		name      string
		got, want uintptr
	}{
		{"NOTIFYICONDATAW", unsafe.Sizeof(notifyIconData{}), 976},
		{"WNDCLASSEXW", unsafe.Sizeof(wndClassEx{}), 80},
		{"MSG", unsafe.Sizeof(winMsg{}), 48},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("%s: %d bytes, want %d", c.name, c.got, c.want)
		}
	}
}

func TestTheEndOfTheSessionIsAskedAgainAfterItWasCalledOff(t *testing.T) {
	const window = 1
	ends := 0
	trays.Store(uintptr(window), &Tray{onEnd: func() { ends++ }})
	t.Cleanup(func() { trays.Delete(uintptr(window)) })
	ask := func() {
		t.Helper()
		if windowProc(window, wmQueryEndSession, 0, 0) != 1 {
			t.Fatal("the end of the session was refused")
		}
	}
	ask()
	ask()
	if ends != 1 {
		t.Fatalf("OnEndSession ran %d times for one end, want 1", ends)
	}
	windowProc(window, wmEndSession, 0, 0)
	ask()
	if ends != 2 {
		t.Fatalf("OnEndSession ran %d times after an end that was called off and a new one, want 2", ends)
	}
}
