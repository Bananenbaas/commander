// SPDX-License-Identifier: GPL-2.0-or-later

//go:build !pretend

package main

import (
	"slices"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/appdata"
)

func TestANormalCommanderReachesWhatItIsGiven(t *testing.T) {
	if !inItsOwnProcess(t) {
		return
	}
	dir, exe := portableFolderIn(t)
	write(t, beside(exe, "commander-devices-pretend.exe"), "MZ")
	w := beginWholeStart(t, dir, exe, dir+`\`+portableFolder)
	w.usesEverything()
	w.quits()
	want := []string{
		"Start with Windows is read", "Start with Windows is switched off", "Start with Windows is switched on",
		"a built-in module is listed", "a built-in module is started", "a service is read", "a service is switched",
		"the KB7", "the files of an update", "the internet: acpv.prod.turtlebeach.com", "the internet: api.github.com",
		"the internet: raw.githubusercontent.com", "the motherboard",
	}
	if all := w.r.all(); !slices.Equal(all, want) {
		t.Errorf("reached %q, want %q\n%s", all, want, w.log())
	}
}

func TestANormalStartKeepsEverythingReal(t *testing.T) {
	_, exe := portableFolderIn(t)
	real := standIns(&reached{}, &standInTray{}, "real-")
	for _, portable := range []bool{true, false} {
		got, mayStart := outsideFor(exe, portable, real)
		if other := partsThatAre(false, real, got); !mayStart || len(other) != 0 {
			t.Errorf("portable %v: it may start: %v, and has other parts %q", portable, mayStart, other)
		}
	}
}

func TestANormalCommanderKnowsItsSavedFolder(t *testing.T) {
	useSettings(t)
	dir := t.TempDir()
	if err := appdata.SaveFolder(dir); err != nil {
		t.Fatal(err)
	}
	if got, err := savedFolder(); got != dir || err != nil {
		t.Errorf("%q, %v, want %q", got, err, dir)
	}
}
