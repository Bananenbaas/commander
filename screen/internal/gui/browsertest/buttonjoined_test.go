// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"fmt"
	"testing"
	"time"
)

func init() {
	comparedTests = append(comparedTests,
		TestShortenedTextOfOneOfTwoPlacements, TestTheSameTextShortenedOnMoreButtons, TestShortenedTextAfterASave, TestShortenedTextOfADangerousButton, TestCopyOfALongTextThatIsRefused, TestSaveThatStoppedHalfway, TestHarmlessActionThatHasToBeHeld,
		TestLayoutOfAShortenedText,
	)
}

func shortenedTo(left string) string {
	return "The text didn't fit on the button, so it was shortened to \"" + left + "\"."
}

func TestShortenedTextOfOneOfTwoPlacements(t *testing.T) {
	const full = "Could not copy the button. That game profile is full."
	cut := object{"change": object{"titleCut": true}}
	fails := object{"change": object{"ok": false, "error": full}}
	each(t, map[string]struct {
		first, second object
		says          string
		errors        []string
	}{
		"the first one":           {cut, nil, shortenedTo("Lights") + " / " + dragHint, []string{}},
		"the second one":          {nil, cut, shortenedTo("Horn") + " / " + dragHint, []string{}},
		"both":                    {cut, cut, shortenedTo("Lights") + " / " + shortenedTo("Horn") + " / " + dragHint, []string{}},
		"the first, one fails":    {cut, fails, full + " / " + shortenedTo("Lights") + " / " + dragHint, []string{full}},
		"the second, one fails":   {fails, cut, full + " / " + shortenedTo("Horn") + " / " + dragHint, []string{full}},
		"none, and a light stays": {object{"change": object{"lightDropped": "Radio"}}, cut, "That game profile doesn't have the status light \"Radio\", so that step was left out. / " + shortenedTo("Horn") + " / " + dragHint, []string{}},
	}, func(t *testing.T, c struct {
		first, second object
		says          string
		errors        []string
	}) {
		p := open(t, screen{})
		p.next("placeButton", with(c.first, "wait", true))
		p.next("placeButton", with(c.second, "after", 1))
		p.dragWith(withCtrl, at(0), keyed("profile:0"), still)
		p.dragWith(withCtrl, at(1), keyed("profile:2"), still)
		p.release("placeButton", 1)
		p.forward(time.Second)
		same(t, "the number of placements", len(p.asked("placeButton")), 2)
		same(t, "the lines", p.say(".bnote"), c.says)
		same(t, "the errors", p.seen().Errors, c.errors)
	})
}

func TestTheSameTextShortenedOnMoreButtons(t *testing.T) {
	onMore := func(n int, left string) string {
		return fmt.Sprintf("The text didn't fit on %d buttons, so it was shortened to \"%s\" on each of them.", n, left)
	}
	each(t, map[string]struct {
		from []string
		says string
	}{
		"two of one button":               {[]string{at(0), at(0)}, onMore(2, "Lights")},
		"three of one button":             {[]string{at(0), at(0), at(0)}, onMore(3, "Lights")},
		"two, and another button between": {[]string{at(0), at(1), at(0)}, onMore(2, "Lights") + " / " + shortenedTo("Horn")},
	}, func(t *testing.T, c struct {
		from []string
		says string
	}) {
		p := open(t, screen{})
		p.next("placeButton", object{"wait": true, "change": object{"titleCut": true}})
		for range c.from[1:] {
			p.next("placeButton", object{"change": object{"titleCut": true}})
		}
		for i, from := range c.from {
			p.dragWith(withCtrl, from, keyed(fmt.Sprint("profile:", []int{0, 2, 0}[i])), still)
		}
		p.release("placeButton", 1)
		p.forward(time.Second)
		same(t, "the lines", p.say(".bnote"), c.says+" / "+dragHint)
	})
	t.Run("once more after another change", func(t *testing.T) {
		p := open(t, screen{})
		for range 2 {
			p.next("placeButton", object{"change": object{"titleCut": true}})
			p.dragWith(withCtrl, at(0), keyed("profile:0"), still)
			same(t, "the lines", p.say(".bnote"), shortenedTo("Lights")+" / "+dragHint)
			clicking(keyed("profile:1"))(p)
		}
	})
}

func TestShortenedTextAfterASave(t *testing.T) {
	each(t, map[string]string{"copy": copyButton, "move": moveButton}, func(t *testing.T, how string) {
		p := open(t, screen{})
		p.duringASave(nil, func() { p.sendsToThePad(how, 5, object{"change": object{"titleCut": true}}) })
		same(t, "the lines", p.say(".bnote"), shortenedTo("Lights")+" / "+dragHint)
		p.wake()
		same(t, "the lines once it is read again", p.say(".bnote"), shortenedTo("Lights")+" / "+dragHint)
		same(t, "the errors", p.seen().Errors, []string{})
		p.bar("before the save", undoWaits)
		clicking(saveButton)(p)
		p.bar("after the save", "")
	})
}

func TestShortenedTextOfADangerousButton(t *testing.T) {
	p := twoAtOnce(t, bothDevices["DisplayPad"])
	p.next("placeButton", object{"change": object{"titleCut": true}})
	p.js(`void testStores.displaypad.place("move", { page: 1, position: 0 }, "kb7", 1, null)`, nil)
	p.forward(time.Second)
	same(t, "the lines", p.say(".bnote"), shortenedTo("Lights")+" / "+holdsAgain+" / "+dragHint)
	same(t, "the errors", p.seen().Errors, []string{})
}

func TestCopyOfALongTextThatIsRefused(t *testing.T) {
	const needs = "Could not save. Fix the problem on one of your buttons first."
	each(t, map[string]struct {
		opens func(*testing.T) *page
		call  string
		sent  string
	}{
		"alone":                {threeButtons, "saveDeviceProfile", "kb7 1 b1: 1:0 Lights, 1:1 Horn, 1:2 Map, 1:8 Gear"},
		"with another profile": {movedToThePad, "saveDeviceProfiles", "kb7 1 b1: 1:1 Horn, 1:2 Map, 1:8 Gear and displaypad desktop b1: 1:0 Power, 1:5 Lights"},
	}, func(t *testing.T, c struct {
		opens func(*testing.T) *page
		call  string
		sent  string
	}) {
		p := c.opens(t)
		p.dragWith(withCtrl, at(1), at(8), still)
		refused := refusedFor(1, 8, "title", textTooLong)
		refused["change"].(object)["side"] = 0
		p.next(c.call, refused)
		clicking(saveButton)(p)
		same(t, "the chosen button", p.chosen(), "Row 3, column 3: Horn. "+textTooLong)
		same(t, "the mark in the grid", p.flagged(), "place:8")
		same(t, "the errors", p.seen().Errors, []string{textTooLong, needs})
		clicking(changeShows)(p)
		p.retype(popupText, "Gear")
		p.fromNow()
		clicking(popupSave)(p)
		p.popupOpen("after a shorter text", false)
		same(t, "the saves", p.saves(), []string{c.sent})
		same(t, "the errors after a shorter text", p.seen().Errors, []string{})
		p.bar("after a shorter text", "")
	})
	t.Run("a change of the first one", func(t *testing.T) {
		p := threeButtons(t)
		p.dragWith(withCtrl, at(0), at(8), still)
		p.lightsX()
		p.fromNow()
		clicking(popupSave)(p)
		same(t, "the saves", p.saves(), []string{"kb7 1 b1: 1:0 LightsX, 1:1 Horn, 1:2 Map"})
		p.bar("after the save", undoWaits)
	})
}

func TestSaveThatStoppedHalfway(t *testing.T) {
	const both = "kb7 1 b1: 1:1 Horn, 1:2 Map and displaypad desktop b1: 1:0 Power, 1:5 Lights"
	written := aProfile("b3", aButton(1, "Horn", nil), aButton(2, "Map", nil))
	each(t, map[string]struct {
		reads []object
		next  string
	}{
		"nothing stays written":        {[]object{{}, {}}, both},
		"the shown profile stays":      {[]object{written, {}, written}, "displaypad desktop b1: 1:0 Power, 1:5 Lights"},
		"it stays, the other is newer": {[]object{written, padWith("b2"), written}, "displaypad desktop b2: 1:0 Boost, 1:5 Lights"},
	}, func(t *testing.T, c struct {
		reads []object
		next  string
	}) {
		p := movedToThePad(t)
		p.next("saveDeviceProfiles", object{"file": "save.changed"})
		for _, read := range c.reads {
			p.next("deviceProfile", read)
		}
		p.fromNow()
		clicking(saveButton)(p)
		same(t, "the saves", p.saves(), []string{both, c.next})
		same(t, "the errors", p.seen().Errors, []string{})
		same(t, "the buttons", p.titlesShown(), "- Horn Map - - - - - - - - -")
		p.bar("after the save", "")
	})
}

func TestHarmlessActionThatHasToBeHeld(t *testing.T) {
	p := onThePad(t, screen{setup: withPlugins(with(riskyPlugin(), "held", []string{"*"}))}, runsAction("wave"))
	clicking(at(0))(p)
	same(t, "the card", p.lines(secondCard)[1], runsHeld)
	clicking(changeDoes)(p)
	same(t, "when it runs", p.runsNow(), heldFor+"1.5 s")
	clicking(atPress, yesDanger)(p)
	p.fromNow()
	clicking(popupSave)(p)
	p.popupOpen("after Save", false)
	p.savedButton(0, object{"confirmMs": 0, "confirmOff": offFor(0, "wave")})
	p.wake()
	same(t, "the card after Save", p.lines(secondCard)[1]+p.say(cardWarn), onPress+"One press runs Wave. Holding is off.")
	same(t, "the errors", p.seen().Errors, []string{})
}

func TestLayoutOfAShortenedText(t *testing.T) {
	const full = "Could not copy the button. That game profile is full."
	alongside(t)
	for _, theme := range themes {
		for _, size := range []struct{ width, height int }{{1150, 950}, {900, 600}} {
			t.Run(fmt.Sprint(theme, " ", size.width), func(t *testing.T) {
				t.Parallel()
				p := open(t, screen{theme: theme, width: size.width, height: size.height, named: true})
				p.next("placeButton", object{"wait": true, "change": object{"titleCut": true, "lightDropped": "Radio"}})
				p.next("placeButton", object{"change": object{"ok": false, "error": full}})
				p.dragWith(withCtrl, at(0), keyed("profile:0"), still)
				p.dragWith(withCtrl, at(1), keyed("profile:2"), still)
				p.release("placeButton", 1)
				p.forward(time.Second)
				p.pointAway()
				p.js(`document.querySelector(".bnote").lastElementChild.scrollIntoView({ block: "nearest" }), 0`, nil)
				p.layout(t, fmt.Sprintf("shortened text %s %d", theme, size.width))
			})
		}
	}
}
