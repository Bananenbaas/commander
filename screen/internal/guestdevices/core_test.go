// SPDX-License-Identifier: GPL-2.0-or-later

package guestdevices

import (
	"slices"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/guest"
	"github.com/Bananenbaas/commander/screen/internal/module"
)

func TestWithoutADeviceNothingEverStarts(t *testing.T) {
	p := newPlay(t)
	p.happens(begun{[]known{{keyboardID, false}}})
	p.sees()
	p.passes(24 * time.Hour)
	p.want("a day", "look")
	for range 100 {
		p.changes()
	}
	for _, d := range p.did {
		if d != "look" {
			t.Fatalf("%q", p.did)
		}
	}
	if len(p.notes) != 0 {
		t.Errorf("the log has %q", p.notes)
	}
}

func TestADeviceThatIsPluggedInStartsIt(t *testing.T) {
	p := newPlay(t)
	p.happens(begun{})
	p.want("at the start", "look")
	p.sees(keyboard, mouse)
	p.want("two of them", "start")
	p.runs()
	p.want("it runs", "list")
	p.finds("u1", theKeyboard)
	p.finds("u2", theMouse)
	p.turns(true, keyboardID, mouseID)
	p.lists()
	p.want("found", "put razer-keyboard 1.u1", "put razer-mouse 1.u2")
	p.passes(time.Hour)
	p.want("an hour later")
	if p.noted("needed") != 1 {
		t.Errorf("%q", p.notes)
	}
}

func TestADeviceThatComesDuringTheStartIsSeenOnceTheTrayIsThere(t *testing.T) {
	p := newPlay(t)
	p.happens(begun{})
	p.sees()
	p.passes(time.Second)
	p.want("the first look came too early", "look")
	p.changes(mouse)
	p.want("the tray is there", "look", "start", "look")
}

func TestARememberedDeviceStartsItOnlyWhenItsMakerIsPluggedIn(t *testing.T) {
	p := newPlay(t)
	p.happens(begun{[]known{{keyboardID, true}, {mouseID, true}}})
	p.passes(lookWait - 1)
	p.want("before the first look", "look")
	p.sees()
	p.passes(24 * time.Hour)
	p.turns(false, keyboardID)
	p.turns(true, keyboardID)
	p.want("a day with nothing plugged in")
	if len(p.notes) != 0 {
		t.Errorf("the log has %q", p.notes)
	}
	p.changes(keyboard)
	p.want("plugged in", "look", "start", "look")

	p = newPlay(t)
	p.happens(begun{[]known{{keyboardID, true}}})
	p.sees(keyboard)
	p.want("plugged in at the start", "look", "start")
}

func TestItStopsAMinuteAfterTheLastOneIsUnplugged(t *testing.T) {
	p := inPlay(t)
	p.finds("u2", theMouse)
	p.turns(true, keyboardID, mouseID)
	p.loses("u1")
	p.changes(mouse)
	p.lists()
	p.lists()
	p.passes(time.Hour)
	p.want("one of two is left", "put razer-mouse 1.u2", "take razer-keyboard", "look", "list", "look", "list")

	p.loses("u2")
	p.changes()
	p.lists()
	p.lists()
	p.passes(idleWait - changeAgain - 1)
	p.want("the last one, nearly a minute ago", "take razer-mouse", "look", "list", "look", "list")
	p.passes(1)
	p.want("a minute ago", "end")
	p.happens(stopEnded{true})
	p.passes(time.Hour)
	p.turns(false, mouseID)
	p.turns(true, mouseID)
	p.want("and it stays off")
	p.changes(mouse)
	p.want("plugged in again", "look", "start", "look")
}

func TestACableThatMovesDoesNotStopIt(t *testing.T) {
	p := inPlay(t)
	p.loses("u1")
	p.changes()
	p.passes(idleWait - 2*changeAgain)
	p.changes(keyboard)
	p.finds("u2", theKeyboard)
	p.lists()
	p.lists()
	p.passes(time.Hour)
	p.want("back in time", "take razer-keyboard", "look", "list", "look", "look", "look", "put razer-keyboard 1.u2", "list")
}

func TestTheLastLineOfTheLogIsTrue(t *testing.T) {
	const needed, notNeeded = "devices: the program is needed: razer-keyboard is on", "devices: the program isn't needed anymore"
	p := newPlay(t)
	p.happens(begun{[]known{{keyboardID, true}}})
	p.sees(keyboard)
	p.runs()
	p.lists()
	for range 3 {
		p.passes(10 * time.Second)
		p.changes()
		p.lists()
		p.passes(10 * time.Second)
		p.changes(keyboard)
		p.lists()
	}
	p.passes(24 * time.Hour)
	if want := []string{needed}; !slices.Equal(p.notes, want) {
		t.Errorf("a loose cable: %q, want %q", p.notes, want)
	}
	p.changes()
	p.lists()
	p.passes(idleWait)
	p.happens(stopEnded{true})
	if want := []string{needed, notNeeded}; !slices.Equal(p.notes, want) {
		t.Errorf("unplugged: %q, want %q", p.notes, want)
	}
	p.changes(keyboard)
	if want := []string{needed, notNeeded, needed}; !slices.Equal(p.notes, want) {
		t.Errorf("plugged in at once after that: %q, want %q", p.notes, want)
	}
}

func TestADeviceThatIsOnKeepsItWhileAnythingOfItsMakerIsPluggedIn(t *testing.T) {
	for id, stays := range map[string]bool{keyboardID: true, "acme-comet": false} {
		p := newPlay(t)
		p.happens(begun{[]known{{id, true}}})
		p.sees(headset)
		p.runs()
		p.lists()
		p.passes(time.Hour)
		if want := []string{"look", "start", "list", "end"}; stays {
			p.want(id, want[:3]...)
		} else {
			p.want(id, want...)
		}
	}
}

func TestADeviceThatIsOnCountsAsPluggedInWhileUSBCantBeListed(t *testing.T) {
	p := newPlay(t)
	p.happens(begun{[]known{{keyboardID, true}}})
	p.happens(plugged{nil, errNo})
	p.want("the first look fails", "look", "start")
	p.runs()
	p.lists()
	p.passes(lookAgain)
	p.happens(plugged{nil, errNo})
	p.lists()
	p.passes(lookAgain / 2)
	p.want("more than a minute later", "list", "look", "list")
	p.changes()
	p.lists()
	p.lists()
	p.passes(idleWait)
	p.want("it works again, and nothing is there", "look", "list", "look", "list", "end")
	p.happens(stopEnded{true})
	p.happens(pluggedChanged{})
	p.passes(changeWait)
	p.happens(plugged{nil, errNo})
	p.want("it fails again", "look", "start")
}

func TestWhatIsPluggedInAndNotUsedKeepsItForAMinute(t *testing.T) {
	for what, remembered := range map[string][]known{"a headset": nil, "a device that is off": {{keyboardID, false}}} {
		p := newPlay(t)
		p.happens(begun{remembered})
		p.sees(headset)
		p.runs()
		if remembered != nil {
			p.finds("u1", theKeyboard)
			p.turns(false, keyboardID)
			p.did = p.did[:3]
		}
		p.want(what, "look", "start", "list")
		p.lists()
		p.passes(idleWait - 1)
		p.want(what + ", nearly a minute")
		p.passes(1)
		if remembered != nil {
			p.want(what+", a minute", "end", "take razer-keyboard")
		} else {
			p.want(what+", a minute", "end")
		}
		p.happens(stopEnded{true})
		p.changes(headset)
		p.passes(time.Hour)
		p.want(what+", it stays off", "look", "look")
		p.changes()
		p.did = nil
		p.happens(pluggedChanged{})
		p.passes(changeWait)
		p.sees(headset)
		p.want(what+", plugged in again", "look", "start")
	}
}

func TestADeviceThatIsTurnedOnInTheLastMinuteKeepsIt(t *testing.T) {
	p := inPlay(t)
	p.turns(false, keyboardID)
	p.passes(idleWait - 1)
	p.turns(true, keyboardID)
	p.passes(time.Hour)
	p.want("on again in time")
	p.turns(false, keyboardID)
	p.passes(idleWait)
	p.want("a whole minute off", "end", "take razer-keyboard")
}

func TestItStartsAgainOnlyOnceTheOldOneHasEnded(t *testing.T) {
	p := inPlay(t)
	p.turns(false, keyboardID)
	p.passes(idleWait)
	p.did = nil
	p.turns(true, keyboardID)
	p.happens(stopEnded{false})
	p.want("it hangs", "end")
	p.happens(stopEnded{true})
	p.want("it has ended", "start")
}

func TestALookThatFailsCountsOnce(t *testing.T) {
	p := newPlay(t)
	p.happens(begun{})
	p.happens(plugged{nil, errNo})
	p.want("the first look fails", "look", "start")
	p.runs()
	p.lists()
	p.passes(idleWait)
	p.happens(stopEnded{true})
	p.happens(plugged{nil, errNo})
	p.want("nothing was found", "list", "look", "end")
	for range 5 {
		p.happens(pluggedChanged{})
		p.passes(changeWait)
		p.happens(plugged{nil, errNo})
		p.passes(changeAgain)
		p.happens(plugged{nil, errNo})
	}
	p.want("it fails again", "look", "look", "look", "look", "look", "look", "look", "look", "look", "look")
	if n := p.noted("can't be listed"); n != 1 {
		t.Errorf("logged %d times: %q", n, p.notes)
	}
	p.changes(keyboard)
	p.want("it works again", "look", "start", "look")
	p.happens(plugged{nil, errNo})
	if n := p.noted("can't be listed"); n != 2 {
		t.Errorf("logged %d times: %q", n, p.notes)
	}
}

func TestAfterALookThatFailsItLooksAgainUntilOneWorks(t *testing.T) {
	p := newPlay(t)
	p.happens(begun{[]known{{keyboardID, true}}})
	p.sees(keyboard)
	p.runs()
	p.lists()
	p.did = nil
	p.happens(pluggedChanged{})
	p.passes(changeWait)
	p.happens(plugged{nil, errNo})
	p.lists()
	p.passes(changeAgain)
	p.want("unplugged, and the first look fails", "look", "list", "look")
	for range 3 {
		p.happens(plugged{nil, errNo})
		p.lists()
		p.passes(lookAgain - 1)
		p.want("it fails again", "list")
		p.passes(1)
		p.want("a minute later", "look")
	}
	p.sees()
	p.lists()
	p.passes(idleWait)
	p.want("it works again", "list", "end")
	p.happens(stopEnded{true})
	p.passes(24 * time.Hour)
	p.want("and that was all")
	if n := p.noted("can't be listed"); n != 1 {
		t.Errorf("logged %d times: %q", n, p.notes)
	}
}

func TestALookWithoutAnAnswerCountsAsOneThatFails(t *testing.T) {
	p := newPlay(t)
	p.happens(begun{[]known{{keyboardID, true}}})
	p.passes(lookWait - 1)
	p.want("the first look takes long", "look")
	p.passes(1)
	p.want("too long", "start")
	p.runs()
	p.finds("u1", theKeyboard)
	p.lists()
	p.want("it runs", "list", "put razer-keyboard 1.u1")
	p.happens(pluggedChanged{})
	p.passes(24 * time.Hour)
	p.want("one look at a time, also after a day")
	if n := p.noted("can't be listed: no answer within 10s"); n != 1 {
		t.Errorf("logged %d times: %q", n, p.notes)
	}
	p.sees(keyboard)
	p.want("the late answer counts, and one more look follows it", "list", "look")
	p.sees()
	p.lists()
	p.lists()
	p.passes(idleWait)
	p.want("unplugged", "list", "end", "take razer-keyboard")
}

func TestFiftyChangesInASecondGiveTwoLooksAndTwoLists(t *testing.T) {
	p := inPlay(t)
	for range 50 {
		p.happens(pluggedChanged{})
		p.passes(20 * time.Millisecond)
	}
	p.want("while it goes on")
	p.passes(changeWait)
	p.sees(keyboard)
	p.lists()
	p.passes(changeAgain)
	p.sees(keyboard)
	p.lists()
	p.passes(time.Minute)
	p.want("after it", "look", "list", "look", "list")
}

func TestChangesWithoutAnEndAreStillLookedAt(t *testing.T) {
	p := inPlay(t)
	for range 100 {
		p.happens(pluggedChanged{})
		p.passes(100 * time.Millisecond)
	}
	p.want("ten seconds of changes", "look")
}

func TestOneListAtATimeAndOneMoreAfterIt(t *testing.T) {
	p := inPlay(t)
	p.changes(keyboard)
	p.changes(keyboard)
	p.want("the first isn't answered yet", "look", "list", "look", "look", "look")
	p.lists()
	p.want("one more", "list")
	p.lists()
	p.want("and that was all")
}

func TestOneLookAtATimeAndOneMoreAfterIt(t *testing.T) {
	p := newPlay(t)
	p.happens(begun{})
	p.happens(pluggedChanged{})
	p.passes(lookWait - 1)
	p.want("the first look takes long", "look")
	p.sees()
	p.want("one more", "look")
	p.sees()
	p.passes(time.Minute)
	p.want("and that was all")
}

func TestAListThatFailsIsAskedAgain(t *testing.T) {
	p := newPlay(t)
	p.happens(begun{})
	p.sees(headset)
	p.runs()
	p.did = nil
	for range 3 {
		p.happens(listed{1, errNo})
		p.passes(listWait - 1)
		p.want("not yet")
		p.passes(1)
		p.want("after 5 s", "list")
	}
	p.passes(2 * idleWait)
	p.want("nobody looked at the headset yet")
	p.lists()
	p.passes(idleWait)
	p.want("now it was", "end")
}

func TestANumberThatCameAfterTheListWasAskedWasNotLookedAt(t *testing.T) {
	p := newPlay(t)
	p.happens(begun{})
	p.sees(headset)
	p.runs()
	p.happens(pluggedChanged{})
	p.passes(changeWait)
	p.sees(headset, mouse)
	p.did = nil
	p.lists()
	p.want("one more for the mouse", "list")
	p.finds("u1", theMouse)
	p.turns(true, mouseID)
	p.lists()
	p.passes(changeAgain)
	p.sees(headset, mouse)
	p.lists()
	p.passes(time.Hour)
	p.want("the mouse is used", "put razer-mouse 1.u1", "look", "list")
}

func TestAPauseEndsItAndNothingStartsUntilItIsOver(t *testing.T) {
	p := inPlay(t)
	p.happens(pauseAsked{})
	p.want("a pause", "end", "take razer-keyboard")
	p.dies("", false)
	p.happens(stopEnded{true})
	p.turns(false, keyboardID)
	p.turns(true, keyboardID)
	p.changes(keyboard, mouse)
	p.happens(fileThere{})
	p.passes(time.Hour)
	p.want("during the pause", "look", "look", "done")
	p.happens(resumed{})
	p.want("after it", "start")
	p.runs()
	p.finds("u1", theKeyboard)
	p.want("found again", "list", "put razer-keyboard 2.u1")
}

func TestAPauseThatIsOverBeforeTheEnd(t *testing.T) {
	p := inPlay(t)
	p.happens(pauseAsked{})
	p.happens(resumed{})
	p.want("it still ends", "end", "take razer-keyboard")
	p.happens(stopEnded{true})
	p.want("then it starts", "start")
}

func TestAfterAStopNothingHappensAnymore(t *testing.T) {
	p := inPlay(t)
	p.happens(stopAsked{})
	p.want("the stop itself is for the caller")
	for _, what := range []happened{pluggedChanged{}, switched{map[string]bool{mouseID: true}}, resumed{}, pauseAsked{}, fileThere{}, plugged{nil, nil}, became{guest.Now{Phase: module.Running}}, found{guest.Place{Run: 1, Unit: "u9"}, theMouse}, stopEnded{true}} {
		p.happens(what)
		p.passes(time.Hour)
	}
	p.want("after it", "done")
	if !p.wake.IsZero() {
		t.Error("the timer still runs")
	}
}

func TestAMissingFileHasItsName(t *testing.T) {
	for _, cause := range []guest.Cause{guest.CauseMissing, guest.CauseChanged} {
		p := newPlay(t)
		p.happens(begun{[]known{{keyboardID, true}}})
		p.sees(keyboard)
		p.becomes(module.Starting, "", false)
		p.want("before the check", "look", "start")
		p.dies(cause, true)
		p.want(string(cause), `tell "devices.exe"`)
		p.passes(time.Hour)
		p.want("nobody tries by himself")

		p.happens(fileThere{})
		p.want("it was fetched", `tell ""`, "again")
		p.runs()
		p.finds("u1", theKeyboard)
		p.want("it runs", "list", "put razer-keyboard 1.u1")
		p.lists()
		p.want("its list is there", "done")
	}
}

func TestAFileThatIsGoneAgainAtOnce(t *testing.T) {
	p := newPlay(t)
	p.happens(begun{[]known{{keyboardID, true}}})
	p.sees(keyboard)
	p.dies(guest.CauseMissing, true)
	p.happens(fileThere{})
	p.did = nil
	p.becomes(module.Starting, guest.CauseMissing, false)
	p.dies(guest.CauseMissing, true)
	p.want("gone again", `tell "devices.exe"`, "done")
}

func TestAFileThatIsFetchedWhileNothingNeedsIt(t *testing.T) {
	p := newPlay(t)
	p.happens(begun{})
	p.sees()
	p.happens(fileThere{})
	p.want("nothing waits", "look", "done")
	p = inPlay(t)
	p.happens(fileThere{})
	p.want("it runs already", "done")
}

func TestTheNameIsThereOnlyWhileTheFileIsNeeded(t *testing.T) {
	missing := func() *play {
		p := newPlay(t)
		p.happens(begun{[]known{{keyboardID, true}}})
		p.sees(keyboard)
		p.dies(guest.CauseMissing, true)
		p.want("the file is missing", "look", "start", `tell "devices.exe"`)
		return p
	}
	p := missing()
	p.changes()
	p.want("unplugged", "look", `tell ""`, "look")
	p.changes(keyboard)
	p.dies(guest.CauseMissing, true)
	p.want("plugged in within the minute", "look", "again", "look", `tell "devices.exe"`)

	p = missing()
	p.changes(keyboard)
	p.happens(pluggedChanged{})
	p.passes(changeWait)
	p.sees(keyboard, mouse)
	p.want("one more", "look", "look", "look", "again")
	p.sees()
	p.want("and all of them go during the check", `tell ""`)
	p.dies(guest.CauseMissing, true)
	p.want("the check has ended")
}

func TestTheNameGoesWithTheLastDevice(t *testing.T) {
	p := newPlay(t)
	p.happens(begun{[]known{{keyboardID, true}}})
	p.sees(keyboard)
	p.dies(guest.CauseMissing, true)
	p.did = nil
	p.changes()
	p.passes(idleWait)
	p.happens(stopEnded{true})
	p.want("nothing needs it", "look", `tell ""`, "look", "end")
	p = newPlay(t)
	p.happens(begun{[]known{{keyboardID, true}}})
	p.sees(keyboard)
	p.dies(guest.CauseMissing, true)
	p.changes(keyboard, mouse)
	p.dies(guest.CauseRefused, true)
	p.want("another cause", "look", "start", `tell "devices.exe"`, "look", "again", "look", `tell ""`, "lose razer-keyboard 3")
}

func TestAProgramThatIsOffTriesAgainForThreeReasons(t *testing.T) {
	broken := func() *play {
		p := inPlay(t)
		p.dies(guest.CauseEnded, false)
		p.want("another try follows by itself")
		p.dies(guest.CauseEnded, true)
		p.want("off", "lose razer-keyboard 3")
		return p
	}
	p := broken()
	p.changes(keyboard)
	p.turns(true, keyboardID)
	p.turns(false, keyboardID)
	p.want("nothing new", "look", "look")
	p.turns(true, keyboardID)
	p.want("turned on", "again")

	p = broken()
	p.changes()
	p.turns(false, keyboardID)
	p.turns(true, keyboardID)
	p.happens(fileThere{})
	p.want("nothing is plugged in", "look", "take razer-keyboard", "look", "done")
	p.changes(keyboard)
	p.want("and now it is", "look", "again", "look")

	p = broken()
	p.changes(keyboard, mouse)
	p.want("something new", "look", "again", "look")

	p = broken()
	p.changes()
	p.changes(keyboard)
	p.want("plugged in again", "look", "take razer-keyboard", "look", "look", "again", "look")

	p = broken()
	p.happens(fileThere{})
	p.want("a new file", "again")
}

func TestWhoIsLostWhenTheProgramIsOff(t *testing.T) {
	p := newPlay(t)
	p.happens(begun{[]known{{keyboardID, true}, {"acme-comet", true}}})
	p.sees(keyboard)
	p.dies(guest.CauseRefused, true)
	p.want("a device of one of the makers is there", "look", "start", "lose razer-keyboard 3")
	p.happens(pluggedChanged{})
	p.passes(changeWait)
	p.happens(fileThere{})
	p.sees()
	p.dies(guest.CauseRefused, true)
	p.want("and now of none", "look", "again", "take razer-keyboard", "done")
}

func TestADeviceThatIsUnpluggedIsNotLost(t *testing.T) {
	broken := func(p *play) {
		p.dies(guest.CauseEnded, false)
		p.dies(guest.CauseEnded, true)
	}
	p := inPlay(t)
	p.loses("u1")
	p.want("unplugged while it runs", "take razer-keyboard")
	p.changes()
	broken(p)
	p.want("off after that", "look", "list", "look")

	p = inPlay(t)
	broken(p)
	p.changes()
	p.want("unplugged while it is off", "lose razer-keyboard 3", "look", "take razer-keyboard", "look")
	p.changes(keyboard)
	broken(p)
	p.want("plugged in again", "look", "again", "look", "lose razer-keyboard 3")

	p = inPlay(t)
	p.dies(guest.CauseEnded, false)
	p.changes()
	p.want("unplugged between two tries", "look", "take razer-keyboard", "look")

	p = inPlay(t)
	p.happens(pluggedChanged{})
	p.passes(changeWait)
	p.sees(headset)
	broken(p)
	p.want("the program ends before it says so", "look", "list", "take razer-keyboard")
}

func TestARememberedDeviceThatIsAwayIsNotLost(t *testing.T) {
	p := newPlay(t)
	p.happens(begun{[]known{{keyboardID, true}}})
	p.sees(headset)
	p.dies(guest.CauseRefused, true)
	p.want("nobody knows what is plugged in", "look", "start", "lose razer-keyboard 3")
	p.changes()
	p.want("and that goes", "look", "take razer-keyboard", "look")

	p = newPlay(t)
	p.happens(begun{[]known{{keyboardID, true}}})
	p.sees(headset)
	p.runs()
	p.lists()
	p.dies(guest.CauseEnded, true)
	p.want("the program knew that it isn't the keyboard", "look", "start", "list")
}

func TestADeviceIsStillLostWhenALookFails(t *testing.T) {
	p := newPlay(t)
	p.happens(begun{})
	p.happens(plugged{nil, errNo})
	p.runs()
	p.finds("u1", theKeyboard)
	p.lists()
	p.dies(guest.CauseEnded, true)
	p.want("it can't be looked up", "look", "start", "list", "put razer-keyboard 1.u1", "lose razer-keyboard 3")
	p.happens(pluggedChanged{})
	p.passes(changeWait)
	p.happens(plugged{nil, errNo})
	p.want("still not", "look")
	p.passes(changeAgain)
	p.sees()
	p.want("now it can, and it isn't there", "look", "take razer-keyboard")
}
