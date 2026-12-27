// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"strings"
	"testing"
	"time"
)

func init() {
	comparedTests = append(comparedTests,
		TestLineUntilTheDisplayPadIsConnected, TestDragOntoAProfileOfTheDisplayPad, TestDragOntoAProfileWithOtherChanges,
		TestAnotherProfileUnderTheDialogOfPlaces, TestGameProfilesOfAStep,
	)
}

func TestLineUntilTheDisplayPadIsConnected(t *testing.T) {
	const later = "Saved. The DisplayPad will get your changes when you connect it."
	p := open(t, screen{state: "nothing connected"})
	p.visitTab("displaypad", "displaypad:buttons")
	p.deleteAt(1)
	p.next("saveDeviceProfile", object{"change": object{"connected": false}})
	clicking(saveButton)(p)
	same(t, "the lines after the save", p.say(".bnote"), later+" / "+dragHint)
	p.become("nothing connected")
	p.wake()
	same(t, "the lines while it is away", p.say(".bnote"), later+" / "+dragHint)
	p.become(calm)
	p.forward(time.Second)
	same(t, "the lines once it is connected", p.say(".bnote"), dragHint)
	p.become("nothing connected")
	p.forward(time.Second)
	same(t, "the lines once it is away again", p.say(".bnote"), dragHint)
}

func TestDragOntoAProfileOfTheDisplayPad(t *testing.T) {
	const deepDive = "displaypad:game:profiles/deep-dive.toml"
	each(t, map[string]struct {
		keys int
		mode string
	}{"move": {0, `"mode":"move"`}, "copy": {withCtrl, `"mode":"copy"`}}, func(t *testing.T, c struct {
		keys int
		mode string
	}) {
		p := open(t, screen{})
		p.visitTab("displaypad", "displaypad:buttons")
		p.fromNow()
		p.dragWith(c.keys, at(0), keyed(deepDive), still)
		asked := p.asked("placeButton")
		if len(asked) != 1 || !strings.Contains(asked[0], c.mode) || !strings.Contains(asked[0], `"to":{"device":"displaypad","profile":"profiles/deep-dive.toml"}`) {
			t.Fatalf("the calls are %q", asked)
		}
		same(t, "the profile shown", p.shownProfile(), deepDive)
		same(t, "the chosen button", strings.HasSuffix(p.chosen(), ": Power"), true)
		same(t, "the place that is marked", p.landed(), "place:5")
		p.bar("after the drag", undoWaits)
		clicking(saveButton)(p)
		saves := p.saves()
		if len(saves) != 1 || strings.Contains(saves[0], "space-trader") != (c.keys == 0) || !strings.Contains(saves[0], "displaypad profiles/deep-dive.toml") {
			t.Errorf("the saves are %q", saves)
		}
		p.bar("after the save", "")
	})
}

func TestDragOntoAProfileWithOtherChanges(t *testing.T) {
	p := open(t, screen{})
	p.visitTab("kb7", "lighting")
	p.setFocus(brightness)
	p.press("Home", 0)
	p.forward(time.Second)
	p.visitTab("kb7", "buttons")
	p.dragAndDrop(at(0), keyed("profile:0"), still)
	same(t, "the profile shown", p.shownProfile(), "profile:1")
	same(t, "the buttons", p.titlesShown(), "- Horn Map Radio Camera Reset Chat - - - - -")
	p.bar("after the drag", "You have unsaved changes in Buttons and Lighting. / Undo / Save / Discard")
	p.fromNow()
	clicking(saveButton)(p)
	same(t, "the calls", p.savesAsked(), "saveBegin saveDeviceProfiles saveDeviceLight saveEnd")
	same(t, "the button is saved in the other profile", strings.Contains(p.saves()[0], "kb7 0 ") && strings.Contains(p.saves()[0], "1:7 Lights"), true)
	p.bar("after the save", "")
}

func TestAnotherProfileUnderTheDialogOfPlaces(t *testing.T) {
	p := open(t, screen{})
	p.deleteAt(1)
	clicking(at(0), keyed("profile:0"))(p)
	p.bar("after the click on the other profile", kb7Closing)
	p.setFocus(copyButton)
	p.press("Enter", 0)
	p.forward(time.Second)
	p.placesUp("before the save", true)
	p.fromNow()
	p.press("s", withCtrl)
	p.forward(time.Second)
	same(t, "everything is saved", p.saved(), true)
	same(t, "the profile shown", p.shownProfile(), "profile:0")
	p.placesUp("after the profile changed", false)
	same(t, "the calls for a profile the dialog was not about", p.asked("placeButton"), []string{})
}

func TestGameProfilesOfAStep(t *testing.T) {
	each(t, map[string]struct {
		game string
		list []string
	}{
		"one of them":         {"Deep Dive", []string{"Desktop", "Space Trader", "Deep Dive", "Music"}},
		"one that isn't left": {"Old Game", []string{"Desktop", "Space Trader", "Deep Dive", "Music", "Old Game"}},
	}, func(t *testing.T, c struct {
		game string
		list []string
	}) {
		p := stepsOpen(t, screen{}, object{"steps": []object{{"game": c.game}}})
		var names []string
		p.js(`Array.from(document.querySelectorAll('`+ofStep("profile", 0)+` option')).map(function (n) { return n.textContent; })`, &names)
		same(t, "the game profiles", names, c.list)
		same(t, "the chosen one", p.value(ofStep("profile", 0)), c.game)
	})
}
