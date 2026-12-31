// SPDX-License-Identifier: GPL-2.0-or-later

//go:build !pretend

package main

import (
	"slices"
	"testing"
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
		if other := partsThatAre(false, real, outsideFor(exe, portable, real)); len(other) != 0 {
			t.Errorf("portable %v: other parts %q", portable, other)
		}
	}
}
