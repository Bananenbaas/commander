// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func init() {
	comparedTests = append(comparedTests,
		TestClosingTheWindowWhileAButtonIsPlaced, TestAnotherProfileWhileAButtonIsPlaced, TestAnotherButtonUnderTheDialogOfPlaces, TestTheSameButtonUnderTheDialogOfPlaces,
		TestLastChoiceForAButtonDuringASave, TestSaveWithChoicesThatWait, TestButtonThatChangedBeforeItWasPlaced, TestStatusLightLeftBehind, TestLongNameOnTheWayToTheKB7, TestTextShortenedOnTheWay, TestHoldingIsOnAgainAfterAMove,
	)
}

const (
	copyLost = "Could not copy the button. It changed in the meantime."
	moveLost = "Could not move the button. It changed in the meantime."
)

func (p *page) sendsToThePad(how string, position int, answer object) {
	p.t.Helper()
	clicking(at(0), how)(p)
	p.pick(targetDevice, 1)
	if answer != nil {
		p.next("placeButton", answer)
	}
	clicking(goal(position))(p)
}

func TestClosingTheWindowWhileAButtonIsPlaced(t *testing.T) {
	each(t, map[string]struct {
		answer, saved string
		closes        bool
	}{
		"Save":         {saveButton, "displaypad desktop b1: 1:0 Power, 1:1 Shields, 1:2 Engines, 1:3 Fuel, 1:4 Chat, 1:5 Lights, 1:6 Map, 1:11 Desktop", true},
		"Discard":      {saveDiscard, "", true},
		"Keep editing": {saveKeep, "", false},
	}, func(t *testing.T, c struct {
		answer, saved string
		closes        bool
	}) {
		p := open(t, screen{})
		p.fromNow()
		p.sendsToThePad(copyButton, 5, object{"wait": true})
		p.bar("while the button is placed", kb7Waits)
		same(t, "what the window is told", p.asked("__unsaved"), []string{"__unsaved true"})
		p.closeWindow()
		p.closed("while the button is placed", false)
		p.bar("after the click on the cross", kb7Closing)
		clicking(c.answer)(p)
		p.release("placeButton", 1)
		p.forward(time.Second)
		same(t, "the saves", strings.Join(p.saves(), " | "), c.saved)
		p.closed("after the answer", c.closes)
		if !c.closes {
			p.bar("after Keep editing", kb7Waits)
		}
	})
}

func TestAnotherProfileWhileAButtonIsPlaced(t *testing.T) {
	alongside(t)
	t.Run("the answer comes later", func(t *testing.T) {
		p := open(t, screen{})
		p.sendsToThePad(copyButton, 5, object{"wait": true})
		clicking(keyed("profile:0"))(p)
		same(t, "the profile shown", p.shownProfile(), "profile:1")
		p.bar("after the click on the other profile", kb7Closing)
		p.release("placeButton", 1)
		p.forward(time.Second)
		p.bar("after the answer", kb7Closing)
		clicking(saveButton)(p)
		same(t, "the profile shown after Save", p.shownProfile(), "profile:0")
		if saves := p.saves(); len(saves) != 1 || !strings.Contains(saves[0], "1:5 Lights") {
			t.Errorf("the saves are %q", saves)
		}
	})
	t.Run("a placement that fails", func(t *testing.T) {
		p := open(t, screen{})
		p.sendsToThePad(copyButton, 5, object{"wait": true, "file": "placeButton.taken"})
		p.bar("while the button is placed", kb7Waits)
		p.release("placeButton", 1)
		p.forward(time.Second)
		p.bar("after the failure", "")
		clicking(keyed("profile:0"))(p)
		same(t, "the profile shown", p.shownProfile(), "profile:0")
	})
}

func swapped() object {
	return aProfile("b2", aButton(0, "Horn", nil), aButton(1, "Lights", nil), aButton(2, "Map", nil))
}

func TestAnotherButtonUnderTheDialogOfPlaces(t *testing.T) {
	each(t, map[string]string{"copy": copyButton, "move": moveButton}, func(t *testing.T, how string) {
		p := threeButtons(t)
		clicking(at(0), how)(p)
		p.next("deviceProfile", swapped())
		p.wake()
		p.placesUp("with another button on that place", false)
		same(t, "the buttons", p.titlesShown(), "Horn Lights Map - - - - - - - - -")
		p.bar("after that", "")
	})
}

func TestTheSameButtonUnderTheDialogOfPlaces(t *testing.T) {
	alongside(t)
	t.Run("another one changed outside", func(t *testing.T) {
		p := threeButtons(t)
		clicking(at(0), moveButton)(p)
		p.next("deviceProfile", outside(1, "Siren"))
		p.wake()
		p.placesUp("with another button changed", true)
		same(t, "the places", p.goals(), "[Lights] Siren Map - - - - - - - - -")
	})
	t.Run("its place changed outside after a drag", func(t *testing.T) {
		p := threeButtons(t)
		p.dragAndDrop(at(0), at(1), still)
		clicking(at(1), moveButton)(p)
		p.next("deviceProfile", outside(1, "Siren"))
		p.wake()
		p.placesUp("with the button that was dragged there", true)
		clicking(goal(8))(p)
		same(t, "the buttons", p.titlesShown(), "Horn - Map - - - - - Lights - - -")
	})
	t.Run("the save writes it in another form", func(t *testing.T) {
		p := threeButtons(t)
		p.deleteAt(2)
		clicking(at(0), moveButton)(p)
		p.setFocus(goal(8))
		tidied := aProfile("s1", aButton(0, "Lights", object{"color": "#ABCDEF"}), aButton(1, "Horn", nil))
		p.next("deviceProfile", tidied)
		p.press("s", withCtrl)
		p.forward(time.Second)
		p.placesUp("after Ctrl+S", true)
	})
}

func (p *page) duringASave(answer object, choices func()) {
	p.t.Helper()
	p.deleteAt(1)
	p.next("saveDeviceProfile", with(answer, "wait", true))
	clicking(saveButton)(p)
	choices()
	p.release("saveDeviceProfile", 1)
	p.forward(time.Second)
}

func TestLastChoiceForAButtonDuringASave(t *testing.T) {
	const left = " - Map Radio Camera Reset Chat - "
	each(t, map[string]struct {
		first    string
		buttons  string
		onThePad bool
		second   int
	}{
		"a move and then a copy": {moveButton, "Lights" + left + "Lights - - -", false, 8},
		"a copy and then a copy": {copyButton, "Lights" + left + "- Lights - -", true, 9},
	}, func(t *testing.T, c struct {
		first    string
		buttons  string
		onThePad bool
		second   int
	}) {
		p := open(t, screen{})
		p.duringASave(nil, func() {
			p.sendsToThePad(c.first, 5, nil)
			clicking(at(0), copyButton, goal(c.second))(p)
		})
		same(t, "the buttons", p.titlesShown(), c.buttons)
		same(t, "the errors", p.seen().Errors, []string{})
		p.fromNow()
		clicking(saveButton)(p)
		saves := strings.Join(p.saves(), " | ")
		same(t, "Lights is saved on the DisplayPad: "+saves, strings.Contains(saves, "1:5 Lights"), c.onThePad)
		p.bar("in the end", "")
	})
}

func TestSaveWithChoicesThatWait(t *testing.T) {
	alongside(t)
	t.Run("closing during the save of the popup", func(t *testing.T) {
		p := open(t, screen{before: keepStores})
		p.lightsX()
		p.next("saveDeviceProfile", object{"wait": true})
		clicking(popupSave)(p)
		p.put("copy", 1, "displaypad", "desktop")
		p.bar("while both wait", kb7Waits)
		p.closeWindow()
		p.release("saveDeviceProfile", 1)
		p.forward(time.Second)
		p.closed("after the save", false)
		p.bar("after the save", kb7Closing)
	})
	t.Run("Save of the bar", func(t *testing.T) {
		p := open(t, screen{before: keepStores})
		p.lightsX()
		p.next("saveDeviceProfile", object{"wait": true})
		clicking(popupSave)(p)
		p.put("copy", 1, "displaypad", "desktop")
		p.fromNow()
		p.js("void testStores.kb7.save().then(function (ok) { window.savedAll = ok; })", nil)
		p.release("saveDeviceProfile", 1)
		p.forward(time.Second)
		var ok bool
		p.js("window.savedAll === true", &ok)
		same(t, "the save worked", ok, true)
		if saves := p.saves(); len(saves) != 1 || !strings.HasPrefix(saves[0], "displaypad desktop") || !strings.Contains(saves[0], "Horn") {
			t.Errorf("the saves are %q", saves)
		}
		p.bar("in the end", "")
	})
	t.Run("Discard", func(t *testing.T) {
		p := open(t, screen{before: keepStores})
		p.lightsX()
		p.next("saveDeviceProfile", object{"wait": true})
		clicking(popupSave)(p)
		p.put("copy", 1, "displaypad", "desktop")
		p.js("testStores.kb7.discard()", nil)
		p.fromNow()
		p.release("saveDeviceProfile", 1)
		p.forward(time.Second)
		same(t, "the placements", p.asked("placeButton"), []string{})
		p.bar("in the end", "")
	})
}

func TestButtonThatChangedBeforeItWasPlaced(t *testing.T) {
	changed := object{"file": "save.changed"}
	each(t, map[string]struct{ how, says string }{"copy": {copyButton, copyLost}, "move": {moveButton, moveLost}}, func(t *testing.T, c struct{ how, says string }) {
		p := threeButtons(t)
		p.duringASave(changed, func() {
			p.sendsToThePad(c.how, 5, nil)
			p.next("deviceProfile", aProfile("b2", aButton(0, "Lamps", nil), aButton(1, "Horn", nil), aButton(2, "Map", nil)))
		})
		same(t, "the placements", p.asked("placeButton"), []string{})
		if errors := strings.Join(p.seen().Errors, " / "); !strings.Contains(errors, c.says) {
			t.Errorf("the errors are %q, want %q", errors, c.says)
		}
	})
	alongside(t)
	t.Run("dragged during the save", func(t *testing.T) {
		p := open(t, screen{})
		p.duringASave(nil, func() {
			p.sendsToThePad(copyButton, 5, nil)
			p.dragAndDrop(at(0), at(8), still)
		})
		p.placedOnce("copy", `{"device":"displaypad","profile":"desktop","page":1,"position":5}`)
		same(t, "the errors", p.seen().Errors, []string{})
	})
	t.Run("deleted while it is copied", func(t *testing.T) {
		p := open(t, screen{})
		p.sendsToThePad(copyButton, 5, object{"wait": true, "early": true})
		p.deleteAt(0)
		p.release("placeButton", 1)
		p.forward(time.Second)
		same(t, "the errors", p.seen().Errors, []string{copyLost})
	})
}

func TestStatusLightLeftBehind(t *testing.T) {
	alongside(t)
	light := aProfile("b1", aButton(0, "Lights", object{"state": "Radio"}))
	start := func(t *testing.T, elsewhere ...string) *page {
		return open(t, screen{setup: object{"deviceProfile.kb7": object{"states": append([]string{}, elsewhere...)}}, plans: map[string]object{"deviceProfile": with(light, "change", with(light["change"], "states", []string{"Radio"}))}})
	}
	t.Run("on the DisplayPad", func(t *testing.T) {
		for _, how := range []string{copyButton, moveButton} {
			p := start(t)
			p.sendsToThePad(how, 5, nil)
			same(t, "the lines", p.say(".bnote"), "The DisplayPad doesn't have the status light \"Radio\", so that step was left out. / "+dragHint)
		}
	})
	t.Run("in a game profile without it", func(t *testing.T) {
		p := start(t)
		p.dragAndDrop(at(0), keyed("profile:0"), still)
		same(t, "the lines", p.say(".bnote"), "That game profile doesn't have the status light \"Radio\", so that step was left out. / "+dragHint)
	})
	t.Run("in a game profile that has it", func(t *testing.T) {
		p := start(t, "Radio")
		p.dragAndDrop(at(0), keyed("profile:0"), still)
		same(t, "the lines", p.say(".bnote"), dragHint)
	})
}

func TestLongNameOnTheWayToTheKB7(t *testing.T) {
	each(t, map[string]struct{ says, title, line string }{
		"a name":     {"Incoming missile warning\n{value}", "", "The KB7 can't show plugin values, so the button only shows the text before the value there."},
		"no name":    {"{value} left", "", "The KB7 can't show plugin values, so the button has no text there."},
		"without it": {"", "", "The KB7 can't show plugin values, so the button has no text there."},
		"two values": {"Fuel {value} of {value}", "", "The KB7 can't show plugin values, so the button only shows the text before the value there."},
	}, func(t *testing.T, c struct{ says, title, line string }) {
		p := onThePad(t, screen{}, aValue("sc", "speed", c.says))
		p.toTheKB7(moveButton)
		same(t, "the line before the choice", p.say(placeLost), c.line)
	})
}

func TestTextShortenedOnTheWay(t *testing.T) {
	const line = "The text didn't fit on the button, so it was shortened to \"%s\"."
	each(t, map[string]struct{ more, how, says string }{
		"a value that moves": {"Distance left to destination\n{value}", moveButton, "Distance left to"},
		"a value on a copy":  {"Distance left to destination\n{value}", copyButton, "Distance left to"},
		"a value that fits":  {"Speed\n{value}", moveButton, ""},
	}, func(t *testing.T, c struct{ more, how, says string }) {
		p := onThePad(t, screen{}, aValue("sc", "speed", c.more))
		p.toTheKB7(c.how)
		clicking(goal(8))(p)
		want := dragHint
		if c.says != "" {
			want = fmt.Sprintf(line, c.says) + " / " + dragHint
		}
		same(t, "the lines", p.say(".bnote"), want)
	})
	alongside(t)
	t.Run("a text of more lines", func(t *testing.T) {
		p := onThePad(t, screen{}, object{"title": "Open the\ncargo doors of the ship"})
		p.toTheKB7(copyButton)
		clicking(goal(8))(p)
		same(t, "the lines", p.say(".bnote"), fmt.Sprintf(line, "Open the cargo doors of the")+" / "+dragHint)
	})
}

func TestHoldingIsOnAgainAfterAMove(t *testing.T) {
	const again = "You have to hold the button again to run it, because it moved."
	alongside(t)
	t.Run("in the grid", func(t *testing.T) {
		p := onDanger(t, bothDevices["DisplayPad"], ejectAtOnce())
		p.dragAndDrop(at(0), at(3), still)
		same(t, "the lines", p.say(".bnote"), again+" / "+dragHint)
		p.dragAndDrop(at(3), at(0), still)
		same(t, "the lines back at its place", p.say(".bnote"), dragHint)
		p.dragWith(withCtrl, at(0), at(3), still)
		same(t, "the lines after a copy", p.say(".bnote"), dragHint)
	})
	t.Run("the other one of a swap", func(t *testing.T) {
		p := onDanger(t, bothDevices["DisplayPad"], ejectAtOnce())
		p.dragWith(withCtrl, at(0), at(3), still)
		p.dragAndDrop(at(3), at(0), still)
		same(t, "the lines", p.say(".bnote"), again+" / "+dragHint)
	})
	t.Run("to another game profile", func(t *testing.T) {
		p := onDanger(t, bothDevices["KB7"], ejectAtOnce())
		p.dragAndDrop(at(0), keyed("profile:0"), still)
		same(t, "the lines", p.say(".bnote"), again+" / "+dragHint)
	})
}
