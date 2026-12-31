// SPDX-License-Identifier: GPL-2.0-or-later

package guestdevices

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/guest"
)

func TestADeviceThatMovesToAnotherPort(t *testing.T) {
	p := inPlay(t)
	p.loses("u1")
	p.finds("u2", theKeyboard)
	p.want("moved", "take razer-keyboard", "put razer-keyboard 1.u2")
}

func TestASecondOneWaitsBehindTheFirst(t *testing.T) {
	p := inPlay(t)
	p.finds("u2", theKeyboard)
	p.finds("u3", theKeyboard)
	p.want("two more")
	if p.noted("u2") != 1 {
		t.Errorf("%q", p.notes)
	}
	p.loses("u2")
	p.want("one that waits goes")
	p.loses("u1")
	p.want("the first goes", "put razer-keyboard 1.u3")
	p.loses("u3")
	p.want("the last goes", "take razer-keyboard")
	p.loses("u3")
	p.loses("u9")
	p.want("one that isn't there")
}

func TestADeviceThatCantBeTakenGetsNoRow(t *testing.T) {
	p := inPlay(t)
	bad := theMouse
	bad.Maker = ""
	p.finds("u2", bad)
	p.want("no maker")
	p.loses("u2")
	p.want("and it goes")
	if p.noted("maker is empty") != 1 {
		t.Errorf("%q", p.notes)
	}
}

func TestACrashKeepsTheLinksUntilTheDevicesAreFoundAgain(t *testing.T) {
	p := inPlay(t)
	p.sees(keyboard, mouse)
	p.finds("u2", theMouse)
	p.lists()
	p.turns(true, keyboardID, mouseID)
	p.did = nil
	p.dies(guest.CauseEnded, false)
	p.want("a crash")
	p.runs()
	p.finds("u1", theMouse)
	p.finds("u2", theKeyboard)
	p.want("the numbers are swapped", "list", "put razer-mouse 2.u1", "put razer-keyboard 2.u2")
	p.lists()
	p.want("both are there")
}

func TestADeviceThatDoesNotComeBackAfterACrash(t *testing.T) {
	p := inPlay(t)
	p.finds("u2", theMouse)
	p.turns(true, keyboardID, mouseID)
	p.dies(guest.CauseEnded, false)
	p.runs()
	p.finds("u1", theMouse)
	p.did = nil
	p.happens(listed{2, errNo})
	p.want("a list that failed says nothing")
	p.lists()
	p.want("a good one does", "take razer-keyboard")
	p.happens(gone{guest.Place{Run: 1, Unit: "u1"}})
	p.want("an old event")
}

func TestALostDeviceThatIsNotFoundAgainIsAway(t *testing.T) {
	p := inPlay(t)
	p.dies(guest.CauseEnded, true)
	p.happens(fileThere{})
	p.runs()
	p.did = nil
	p.lists()
	p.want("it wasn't found", "take razer-keyboard", "done")
}

func TestAListOfAnEarlierProgramTakesNothing(t *testing.T) {
	p := inPlay(t)
	p.happens(listed{0, nil})
	p.want("an old list")
}

func TestADeviceThatIsFoundTwiceIsPutOnce(t *testing.T) {
	p := inPlay(t)
	p.finds("u1", theKeyboard)
	p.want("the same event")
}

func TestWhatIsFoundWhileNothingRunsIsOld(t *testing.T) {
	p := inPlay(t)
	p.happens(pauseAsked{})
	p.did = nil
	p.finds("u2", theMouse)
	p.want("after the end")
	p.happens(stopEnded{true})
	p.happens(resumed{})
	p.did = nil
	p.finds("u2", theMouse)
	p.want("before the next one runs")
}

func TestManyDevices(t *testing.T) {
	p := inPlay(t)
	for n := 2; n <= 256; n++ {
		p.finds(guest.Unit(fmt.Sprintf("u%d", n)), toy(fmt.Sprintf("n%d", n), "keyboard", lighting("keys")))
	}
	if len(p.did) != 255 {
		t.Errorf("%d were put", len(p.did))
	}
	p.did = nil
	p.happens(pauseAsked{})
	if len(p.did) != 257 {
		t.Errorf("%d deeds at the end", len(p.did))
	}
}

func TestABadCableFillsNoLog(t *testing.T) {
	p := inPlay(t)
	p.notes = nil
	for n := range 1000 {
		p.loses(guest.Unit(fmt.Sprintf("u%d", n+1)))
		p.passes(1800 * time.Millisecond)
		p.finds(guest.Unit(fmt.Sprintf("u%d", n+2)), theKeyboard)
		p.passes(1800 * time.Millisecond)
	}
	if len(p.notes) > 120 {
		t.Errorf("%d lines in an hour", len(p.notes))
	}
	if p.noted("left out") == 0 {
		t.Errorf("nothing says how many were left out: %q", p.notes[:3])
	}
}

func TestABadCableOfTheOnlyDeviceFillsNoLog(t *testing.T) {
	p := inPlay(t)
	p.notes = nil
	for range 1000 {
		p.sees()
		p.passes(1800 * time.Millisecond)
		p.sees(keyboard)
		p.passes(1800 * time.Millisecond)
	}
	if len(p.notes) != 0 {
		t.Errorf("%d lines in an hour: %q", len(p.notes), p.notes[0])
	}
	if slices.Contains(p.did, "end") || slices.Contains(p.did, "start") {
		t.Error("the program doesn't keep running")
	}
	p.sees()
	p.passes(idleWait)
	if p.noted("isn't needed anymore") != 1 {
		t.Errorf("unplugged for good: %q", p.notes)
	}
}
