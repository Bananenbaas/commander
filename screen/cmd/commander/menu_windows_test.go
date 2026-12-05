// SPDX-License-Identifier: GPL-2.0-or-later

//go:build windows

package main

import (
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/tray"
)

// TestMenuHidesTheKB7Items: the tray menu asks, each time it opens, whether
// its two items of the KB7 show, and every other item is always there. The
// menu is only built here: nothing is clicked, so no supervisor is needed.
func TestMenuHidesTheKB7Items(t *testing.T) {
	save, restore := false, false
	items := menu(nil, func() (bool, bool) { return save, restore }, func() {}, t.TempDir(), "", t.Logf, func() {}, nil)
	find := func(label string) tray.Item {
		t.Helper()
		for _, it := range items {
			if it.Label == label {
				return it
			}
		}
		t.Fatalf("the menu has no item %q", label)
		return tray.Item{}
	}
	saveItem, restoreItem := find("Save to the KB7"), find("Restore Commander settings")
	if saveItem.Visible == nil || restoreItem.Visible == nil {
		t.Fatal("an item of the KB7 is always shown")
	}
	for _, c := range []struct{ save, restore bool }{{false, false}, {true, false}, {true, true}} {
		save, restore = c.save, c.restore
		if saveItem.Visible() != c.save || restoreItem.Visible() != c.restore {
			t.Errorf("with %+v: Save shown %v, Restore shown %v", c, saveItem.Visible(), restoreItem.Visible())
		}
	}
	for _, label := range []string{"Open Commander", "Reload configuration", "Start with Windows", "Open configuration folder", "Open log", "Quit"} {
		if find(label).Visible != nil {
			t.Errorf("%q can be hidden", label)
		}
	}
}
