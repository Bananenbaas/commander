// SPDX-License-Identifier: GPL-2.0-or-later

//go:build windows

package main

import (
	"os"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/module"
	"github.com/Bananenbaas/commander/screen/internal/tray"
)

// TestMenuHidesTheKB7Items: the tray menu asks, each time it opens, whether
// its two items of the KB7 show, and every other item is always there. The
// menu is only built here: nothing is clicked, so no supervisor is needed.
func TestMenuHidesTheKB7Items(t *testing.T) {
	save, restore := false, false
	items := menu(nil, func() (bool, bool) { return save, restore }, func() module.DeviceName { return kb7Product }, func() {}, t.TempDir(), "", t.Logf, func() {}, nil)
	find := func(label string) tray.Item {
		t.Helper()
		for _, it := range items {
			if it.Label == label || (it.LabelFunc != nil && it.LabelFunc() == label) {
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
	for _, label := range []string{"Open Commander", "Reload configuration", "Start with Windows", "Open configuration folder", "Open log", "Help", "Quit"} {
		if find(label).Visible != nil {
			t.Errorf("%q can be hidden", label)
		}
	}
}

// TestMenuHelp keeps the tray's Help: right after Open log, then the
// separator and Quit, and it opens control.HelpURL through openPath, the
// shell's open of Open configuration folder and Open log, which the
// window's openHelp call reaches too. Nothing is clicked here: a click
// would open the browser.
func TestMenuHelp(t *testing.T) {
	items := menu(nil, func() (bool, bool) { return false, false }, func() module.DeviceName { return kb7Product }, func() {}, t.TempDir(), "", t.Logf, func() {}, nil)
	at := -1
	for i, it := range items {
		if it.Label == "Help" {
			if at >= 0 {
				t.Fatal("the menu has two items Help")
			}
			at = i
		}
	}
	if at < 1 || at+2 >= len(items) {
		t.Fatalf("Help is item %d of %d", at, len(items))
	}
	if items[at-1].Label != "Open log" || !items[at+1].Separator || items[at+2].Label != "Quit" {
		t.Errorf("around Help: %q, separator %v, %q", items[at-1].Label, items[at+1].Separator, items[at+2].Label)
	}
	if items[at].OnClick == nil || items[at].Checked != nil {
		t.Error("Help has no click, or a check mark")
	}
	src, err := os.ReadFile("main_windows.go")
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(src), "openPath(control.HelpURL, logf)"); n != 1 {
		t.Errorf("main_windows.go opens control.HelpURL %d times, want 1", n)
	}
}

// TestMenuSaveLabelFollowsTheName: the label of Save to the KB7 is made each
// time the menu opens, so a rename shows without a restart.
func TestMenuSaveLabelFollowsTheName(t *testing.T) {
	name := kb7Product
	items := menu(nil, func() (bool, bool) { return true, false }, func() module.DeviceName { return name }, func() {}, t.TempDir(), "", t.Logf, func() {}, nil)
	var save tray.Item
	for _, it := range items {
		if it.LabelFunc != nil {
			save = it
		}
	}
	if save.LabelFunc == nil {
		t.Fatal("no item with a label made when the menu opens")
	}
	if got := save.LabelFunc(); got != "Save to the KB7" {
		t.Errorf("label %q", got)
	}
	name = myBoard
	if got := save.LabelFunc(); got != "Save to My board" {
		t.Errorf("label after a rename %q", got)
	}
}
