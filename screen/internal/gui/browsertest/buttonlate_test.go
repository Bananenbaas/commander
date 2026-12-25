// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"strings"
	"testing"
	"time"
)

func init() {
	comparedTests = append(comparedTests,
		TestTwoPlacementsAtOnce, TestLineOfAPlacementThatFails, TestAnotherButtonWhereAMoveBegan, TestButtonThatWasDeletedBeforeItWasPlaced, TestPlacementOfAButtonThatIsReadAgain,
		TestPopupOfAButtonThatWaitsForItsMove, TestProfileThatGoesWhileAButtonIsPlaced,
	)
}

const diskFull = "Could not save. The drive is full."

func (p *page) whilePlaced(during func()) {
	p.t.Helper()
	p.next("placeButton", object{"wait": true, "early": true})
	p.dragAndDrop(at(0), keyed("profile:0"), still)
	during()
	p.release("placeButton", 1)
	p.forward(time.Second)
}

func TestTwoPlacementsAtOnce(t *testing.T) {
	each(t, map[string]struct {
		modifiers int
		own       string
	}{
		"moves":  {0, "1:2 Map, 1:3 Radio, 1:4 Camera, 1:5 Reset, 1:6 Chat, 2:0 Notes, 2:1 Record"},
		"copies": {withCtrl, ""},
	}, func(t *testing.T, c struct {
		modifiers int
		own       string
	}) {
		p := open(t, screen{})
		p.next("placeButton", object{"wait": true, "early": true})
		p.dragWith(c.modifiers, at(0), keyed("profile:0"), still)
		p.dragWith(c.modifiers, at(1), keyed("profile:2"), still)
		p.release("placeButton", 1)
		p.forward(time.Second)
		same(t, "the number of placements", len(p.asked("placeButton")), 2)
		same(t, "the errors", p.seen().Errors, []string{})
		same(t, "the profile that is shown", p.shownProfile(), "profile:2")
		same(t, "the chosen button", p.chosen(), "Row 3, column 2: Horn")
		clicking(saveButton)(p)
		saves := strings.Join(p.saves(), " | ")
		for _, want := range []string{"kb7 0 b1: 1:0 Lights, 1:1 Horn", "1:7 Lights", "kb7 2 b1: 1:0 Lights, 1:1 Horn", "1:7 Horn"} {
			if !strings.Contains(saves, want) {
				t.Errorf("the saves are %q, without %q", saves, want)
			}
		}
		if own := strings.Contains(saves, "kb7 1 b1: "+c.own); own != (c.own != "") {
			t.Errorf("the saves are %q", saves)
		}
		p.bar("in the end", "")
	})
}

func TestLineOfAPlacementThatFails(t *testing.T) {
	const full = "Could not move the button. That game profile is full."
	alongside(t)
	t.Run("the first of two", func(t *testing.T) {
		p := open(t, screen{})
		p.next("placeButton", object{"wait": true, "change": object{"ok": false, "error": full}})
		p.dragAndDrop(at(0), keyed("profile:0"), still)
		p.dragAndDrop(at(1), keyed("profile:2"), still)
		p.release("placeButton", 1)
		p.forward(time.Second)
		same(t, "the profile that is shown", p.shownProfile(), "profile:2")
		same(t, "the errors", p.seen().Errors, []string{full})
		p.dragAndDrop(at(1), keyed("profile:0"), still)
		same(t, "the errors after the next one", p.seen().Errors, []string{})
	})
	t.Run("both", func(t *testing.T) {
		p := open(t, screen{})
		p.next("placeButton", object{"wait": true, "change": object{"ok": false, "error": full}})
		p.next("placeButton", object{"error": "placeButton: something broke"})
		p.dragAndDrop(at(0), keyed("profile:0"), still)
		p.dragAndDrop(at(1), keyed("profile:2"), still)
		p.release("placeButton", 1)
		p.forward(time.Second)
		same(t, "the errors", p.seen().Errors, []string{full + " Could not read the game profile Deep Dive on the KB7. Something broke."})
		same(t, "the buttons", p.titlesShown(), firstPage)
	})
	t.Run("a save that fails before a copy", func(t *testing.T) {
		p := open(t, screen{})
		p.duringASave(object{"file": "save.failed"}, func() { p.sendsToThePad(copyButton, 5, nil) })
		same(t, "the number of placements", len(p.asked("placeButton")), 1)
		same(t, "the errors", p.seen().Errors, []string{diskFull})
	})
	t.Run("a light left behind by the first of two", func(t *testing.T) {
		p := open(t, screen{})
		p.next("placeButton", object{"wait": true, "change": object{"lightDropped": "Radio"}})
		p.dragWith(withCtrl, at(0), keyed("profile:0"), still)
		p.dragWith(withCtrl, at(1), keyed("profile:2"), still)
		p.release("placeButton", 1)
		p.forward(time.Second)
		same(t, "the lines", p.say(".bnote"), "That game profile doesn't have the status light \"Radio\", so that step was left out. / "+dragHint)
	})
}

func TestAnotherButtonWhereAMoveBegan(t *testing.T) {
	replaced := func(p *page) {
		p.deleteAt(0)
		p.dragWith(withCtrl, at(1), at(0), still)
	}
	alongside(t)
	t.Run("while it is placed", func(t *testing.T) {
		p := open(t, screen{})
		p.whilePlaced(func() { replaced(p) })
		same(t, "the number of placements", len(p.asked("placeButton")), 1)
		same(t, "the buttons", p.titlesShown(), "Horn Horn Map Radio Camera Reset Chat - - - - -")
		same(t, "the errors", p.seen().Errors, []string{moveLost})
	})
	t.Run("while it waits for a save", func(t *testing.T) {
		p := open(t, screen{})
		p.duringASave(nil, func() {
			p.sendsToThePad(moveButton, 5, nil)
			p.deleteAt(0)
			p.dragWith(withCtrl, at(2), at(0), still)
		})
		same(t, "the placements", p.asked("placeButton"), []string{})
		same(t, "the buttons", p.titlesShown(), "Map - Map Radio Camera Reset Chat - - - - -")
		same(t, "the errors", p.seen().Errors, []string{moveLost})
	})
	t.Run("one that looks the same", func(t *testing.T) {
		p := open(t, screen{})
		p.dragWith(withCtrl, at(0), at(8), still)
		p.whilePlaced(func() {
			p.deleteAt(0)
			p.dragWith(withCtrl, at(8), at(0), still)
		})
		same(t, "the number of placements", len(p.asked("placeButton")), 1)
		same(t, "the buttons", p.titlesShown(), "Lights Horn Map Radio Camera Reset Chat - Lights - - -")
		same(t, "the errors", p.seen().Errors, []string{moveLost})
	})
	t.Run("one from a changed file", func(t *testing.T) {
		p := threeButtons(t)
		p.whilePlaced(func() {
			p.next("deviceProfile", outside(0, "Siren"))
			p.wake()
		})
		same(t, "the number of placements", len(p.asked("placeButton")), 1)
		same(t, "the buttons", p.titlesShown(), "Siren Horn Map - - - - - - - - -")
		same(t, "the errors", p.seen().Errors, []string{moveLost})
	})
}

func TestButtonThatWasDeletedBeforeItWasPlaced(t *testing.T) {
	alongside(t)
	t.Run("while it is moved", func(t *testing.T) {
		p := open(t, screen{})
		p.whilePlaced(func() { p.deleteAt(0) })
		same(t, "the buttons", p.titlesShown(), "- Horn Map Radio Camera Reset Chat - - - - -")
		same(t, "the errors", p.seen().Errors, []string{moveLost})
	})
	t.Run("while the move waits for a save", func(t *testing.T) {
		p := open(t, screen{})
		p.duringASave(nil, func() {
			p.sendsToThePad(moveButton, 5, nil)
			p.deleteAt(0)
		})
		same(t, "the placements", p.asked("placeButton"), []string{})
		same(t, "the errors", p.seen().Errors, []string{moveLost})
	})
}

func TestPlacementOfAButtonThatIsReadAgain(t *testing.T) {
	tidied := func(version string) object {
		return aProfile(version, aButton(0, "Lights", object{"color": "#ABCDEF"}), aButton(2, "Map", nil))
	}
	alongside(t)
	t.Run("after the save it waited for", func(t *testing.T) {
		p := threeButtons(t)
		p.duringASave(nil, func() {
			p.sendsToThePad(copyButton, 5, object{"wait": true, "early": true})
			p.next("deviceProfile", object{"wait": true, "change": tidied("s1")["change"]})
		})
		p.release("deviceProfile", 1)
		p.forward(time.Second)
		p.release("placeButton", 1)
		p.forward(time.Second)
		same(t, "the errors", p.seen().Errors, []string{})
		p.fromNow()
		clicking(saveButton)(p)
		if saves := strings.Join(p.saves(), " | "); !strings.Contains(saves, "1:5 Lights") {
			t.Errorf("the saves are %q", saves)
		}
	})
}

func TestPopupOfAButtonThatWaitsForItsMove(t *testing.T) {
	p := open(t, screen{})
	p.duringASave(nil, func() {
		p.sendsToThePad(moveButton, 5, nil)
		clicking(at(0), changeShows)(p)
		p.popupOpen("before the button has moved", false)
	})
	p.popupOpen("after the button has moved", false)
	same(t, "the buttons", p.titlesShown(), "- - Map Radio Camera Reset Chat - - - - -")
	p = open(t, screen{})
	p.duringASave(nil, func() {
		clicking(at(2), changeShows)(p)
		p.popupOpen("on a button that doesn't move", true)
	})
}

func TestProfileThatGoesWhileAButtonIsPlaced(t *testing.T) {
	p := open(t, screen{before: keepStores})
	p.visitTab("displaypad", "displaypad:buttons")
	p.next("placeButton", object{"wait": true, "early": true})
	p.js(`void testStores.displaypad.place("move", { page: 1, position: 0 }, "kb7", 1, null)`, nil)
	p.withoutSpaceTrader()
	p.release("placeButton", 1)
	p.forward(time.Second)
	same(t, "the errors", p.seen().Errors, []string{moveLost})
}
