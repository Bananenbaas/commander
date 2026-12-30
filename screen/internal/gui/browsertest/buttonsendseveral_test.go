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
		TestCopySeveralToAnotherProfile, TestMoveSeveralOnTheirPage, TestMoveSeveralToAnotherPage, TestMoveSeveralToTheDisplayPad, TestSeveralWithoutRoom,
		TestSeveralValuesOnTheWayToTheKB7, TestPreviewByKeyboard, TestPressOnAPreviewThatChanges, TestSeveralChangedUnderTheDialog, TestDialogForSeveralInALowWindow, TestLayoutOfTheDialogForSeveral,
	)
}

const (
	previewLine = "Choose an empty spot. The preview shows the result."
	swapPreview = "Choose a spot. The preview shows the result."
	theSeven    = "Gear Boost Hail - Lamp - Map - - - - -"
)

func (p *page) sendingSeveral(how string, places ...int) {
	p.t.Helper()
	selecting(places...)(p)
	clicking(how)(p)
	p.placesUp("for several", true)
}

func (p *page) lands() string {
	p.t.Helper()
	return strings.ReplaceAll(p.placesWith("dialog.bmap .bplace.lands"), "to:place:", "")
}

func (p *page) profileUp() {
	p.t.Helper()
	p.setFocus(targetGame)
	p.press("ArrowUp", 0)
	p.forward(time.Second)
}

func TestCopySeveralToAnotherProfile(t *testing.T) {
	each(t, map[string]struct{ how, heading, own, bar string }{
		"copy": {copyButton, "Copy 3 buttons to", "", "Copied 3 buttons to Desktop, page 1. / Undo / Save / Discard"},
		"move": {moveButton, "Move 3 buttons to", " and kb7 1 v1: 1:4 Lamp, 1:6 Map", "Moved 3 buttons to Desktop, page 1. / Undo / Save / Discard"},
	}, func(t *testing.T, c struct{ how, heading, own, bar string }) {
		p := onSeveral(t, bothDevices["KB7"], screen{})
		p.sendingSeveral(c.how, 0, 1, 2)
		same(t, "the heading", p.say(placeDialog+" h2"), c.heading)
		p.focus("in the dialog", "to:profile")
		p.profileUp()
		same(t, "the line", p.goalLine(), previewLine)
		same(t, "the places before one is chosen", p.goals(), "(Gear) (Boost) (Hail) Gear (Lamp) Boost (Map) Hail - - - -")
		p.hover(goal(8))
		same(t, "the places under the pointer", p.goals(), "(Gear) (Boost) (Hail) - (Lamp) - (Map) - Gear Boost Hail -")
		p.hover(goal(9))
		same(t, "where they land", p.lands(), "9 10 11")
		p.fromNow()
		clicking(goal(9))(p)
		p.placesUp("after the choice", false)
		same(t, "the calls", len(p.asked("placeButton")), 1)
		same(t, "the profile shown", p.shownProfile(), "profile:0")
		same(t, "the buttons", p.titlesShown(), "Gear Boost Hail - Lamp - Map - - Gear Boost Hail")
		same(t, "the selection", p.marked(), "9 10 11")
		p.focus("after the choice", "place:9")
		p.bar("after the choice", c.bar)
		p.fromNow()
		clicking(saveButton)(p)
		same(t, "the saves", p.saves(), []string{"kb7 0 v1: 1:0 Gear, 1:1 Boost, 1:2 Hail, 1:4 Lamp, 1:6 Map, 1:9 Gear, 1:10 Boost, 1:11 Hail" + c.own})
		p.bar("after the save", "")
	})
}

func TestMoveSeveralOnTheirPage(t *testing.T) {
	each(t, bothDevices, func(t *testing.T, c onDevice) {
		p := onSeveral(t, c, screen{})
		p.sendingSeveral(moveButton, 0, 1, 2)
		same(t, "the line", p.goalLine(), swapPreview)
		p.hover(goal(6))
		p.hover(goal(4))
		const result = "- Lamp - Gear Boost Hail Map - - - - -"
		same(t, "the preview", strings.NewReplacer("(", "", ")", "").Replace(p.goals()), result)
		p.fromNow()
		clicking(goal(4))(p)
		same(t, "the buttons", p.titlesShown(), result)
		same(t, "the selection", p.marked(), "3 4 5")
		same(t, "the calls", p.asked("placeButton"), []string{})
		p.bar("after the choice", undoWaits)
		p.gridKey("z")
		same(t, "after Undo", p.titlesShown(), theSeven)
		p.bar("after Undo", "")
	})
}

func TestMoveSeveralToAnotherPage(t *testing.T) {
	each(t, map[string]struct{ how, first, says string }{
		"move": {moveButton, "- - - - Lamp - Map - - - - -", "Moved 3 buttons to Space Trader, page 2. / Undo / Save / Discard"},
		"copy": {copyButton, theSeven, "Copied 3 buttons to Space Trader, page 2. / Undo / Save / Discard"},
	}, func(t *testing.T, c struct{ how, first, says string }) {
		p := onSeveral(t, bothDevices["KB7"], screen{})
		p.sendingSeveral(c.how, 0, 1, 2)
		clicking(keyed("to:page:2"))(p)
		same(t, "the line", p.goalLine(), previewLine)
		same(t, "the preview", p.goals(), "Gear Boost Hail - - - - - - - - -")
		clicking(goal(3))(p)
		same(t, "the page shown", p.label(".bplaces"), "Buttons on page 2")
		same(t, "the buttons", p.titlesShown(), "- - - Gear Boost Hail - - - - - -")
		same(t, "the selection", p.marked(), "3 4 5")
		p.bar("after the choice", c.says)
		clicking(keyed("bpage:1"))(p)
		same(t, "the first page", p.titlesShown(), c.first)
		p.bar("on the first page", undoWaits)
		p.setFocus(at(0))
		p.gridKey("z")
		p.bar("after Undo", "")
		clicking(keyed("bpage:2"))(p)
		same(t, "the second page after Undo", p.titlesShown(), "- - - - - - - - - - - -")
		clicking(keyed("bpage:1"))(p)
		same(t, "the first page after Undo", p.titlesShown(), theSeven)
	})
}

func TestMoveSeveralToTheDisplayPad(t *testing.T) {
	p := onSeveral(t, bothDevices["KB7"], screen{}, severalOf(object{"label": "A"}, object{"label": "B"}, object{"state": "Radio"})...)
	p.sendingSeveral(moveButton, 0, 1, 2)
	p.pick(targetDevice, 1)
	same(t, "the line about values", p.say(placeLost), "")
	p.hover(goal(7))
	same(t, "the preview", p.goals(), "(Power) (Shields) (Engines) (Fuel) (Chat) - (Map) Gear Boost Hail - (Desktop)")
	clicking(goal(7))(p)
	same(t, "the buttons that stay", p.titlesShown(), "- - - - Lamp - Map - - - - -")
	p.bar("after the choice", "Moved 3 buttons to Desktop on the DisplayPad. / Undo / Save / Discard")
	same(t, "what was left out", p.say(".bsaid"), "The DisplayPad can't show the KB7's small labels under these buttons, so the labels were left out. / The DisplayPad doesn't have the status light \"Radio\", so that step was left out.")
	clicking(saveButton)(p)
	p.bar("after the save", "")
}

func TestSeveralWithoutRoom(t *testing.T) {
	p := onSeveral(t, bothDevices["KB7"], screen{})
	p.sendingSeveral(copyButton, 0, 1, 2)
	p.next("deviceProfile", fullKB7("1:3", "1:5", "2:7"))
	p.profileUp()
	same(t, "the line", p.goalLine(), "This page has only 2 empty spots. Choose another page or game profile.")
	same(t, "where they land", p.lands(), "")
	clicking(keyed("to:page:2"))(p)
	same(t, "the line on page 2", p.goalLine(), "This page has only 1 empty spot. Choose another page or game profile.")
	clicking(keyed("to:page:3"))(p)
	same(t, "the line on page 3", p.goalLine(), "This page has no empty spots. Choose another page or game profile.")
	if places := p.goals(); strings.Count(places, "(") != 11 {
		t.Errorf("the places are %q", places)
	}
}

func valuesOnThePad() []object {
	return severalOf(
		object{"plugin": "sc", "pluginValue": "speed", "pluginText": "Speed {value}", "title": ""},
		object{"plugin": "sc", "pluginValue": "speed", "pluginText": "{value}", "title": "", "steps": []object{}},
	)
}

func TestSeveralValuesOnTheWayToTheKB7(t *testing.T) {
	p := onSeveral(t, bothDevices["DisplayPad"], screen{}, valuesOnThePad()...)
	p.sendingSeveral(moveButton, 0, 1, 2)
	same(t, "the line for its own device", p.say(placeLost), "")
	p.setFocus(targetDevice)
	p.press("Home", 0)
	p.forward(time.Second)
	same(t, "the line", p.goalLine(), previewLine)
	same(t, "what is left out", p.say(placeLost), "The KB7 can't show plugin values, so that button shows only its name and icon. One button only shows a plugin value, so it stays where it is.")
	if places := p.goals(); !strings.Contains(places, " Speed ") {
		t.Errorf("the preview doesn't show the name: %q", places)
	}
	clicking(goal(8))(p)
	p.bar("after the choice", "Moved 2 buttons to Desktop on the KB7, page 1. / Undo / Save / Discard")
	same(t, "what stays", p.titlesShown(), "- button without text - - Lamp - Map - - - - -")
	same(t, "the line under the cards", p.say(".bsaid"), "The KB7 can't show plugin values, so one button that only shows a value stayed where it was.")
	clicking(saveButton)(p)
	p.bar("after the save", "")
}

func TestPreviewByKeyboard(t *testing.T) {
	p := onSeveral(t, bothDevices["KB7"], screen{})
	p.sendingSeveral(copyButton, 0, 1)
	p.setFocus(goal(3))
	same(t, "the preview at the first place", p.lands(), "3 5")
	p.press("ArrowDown", 0)
	p.press("ArrowRight", 0)
	p.forward(time.Second)
	p.focus("after the arrow keys", "to:place:8")
	same(t, "the preview at the next place", p.lands(), "8 9")
	p.press("Enter", 0)
	p.forward(time.Second)
	same(t, "the selection", p.marked(), "8 9")
	p.focus("after Enter", "place:8")
}

func TestPressOnAPreviewThatChanges(t *testing.T) {
	const watch = `(function () {
		window.testRedraws = 0;
		new MutationObserver(function (all) { window.testRedraws += all.length; }).observe(document.querySelector("dialog.bmap .bplaces"), { subtree: true, childList: true, attributes: true, characterData: true, attributeFilter: ["disabled", "hidden", "src", "class"] });
	}())`
	p := onSeveral(t, bothDevices["KB7"], screen{})
	p.sendingSeveral(copyButton, 0, 1)
	spot := p.middle(goal(9))
	p.mouse("Moved", spot, 0)
	p.forward(time.Second)
	p.js("void "+watch, nil)
	p.mouse("Pressed", spot, 1)
	p.next("deviceProfile", aProfile("v2", append(severalOf(), aButton(8, "New", nil))...))
	p.wake()
	var redraws int
	p.js("window.testRedraws", &redraws)
	same(t, "the redraws while the mouse button is down", redraws, 0)
	p.mouse("Released", spot, 1)
	p.forward(time.Second)
	p.placesUp("after the click", false)
	same(t, "the buttons", p.titlesShown(), "Gear Boost Hail - Lamp - Map - New Gear Boost -")

	p.sendingSeveral(copyButton, 0, 1)
	spot = p.middle(goal(3))
	p.mouse("Pressed", spot, 1)
	p.next("deviceProfile", aProfile("v3", append(severalOf(), aButton(5, "Late", nil), aButton(8, "New", nil))...))
	p.wake()
	p.mouse("Released", p.middle(placeDialog+" h2"), 1)
	p.forward(time.Second)
	p.placesUp("after letting go beside the grid", true)
	if places := p.goals(); !strings.Contains(places, "(Late)") {
		t.Errorf("the grid still shows %q", places)
	}
}

func TestSeveralChangedUnderTheDialog(t *testing.T) {
	p := onSeveral(t, bothDevices["KB7"], screen{})
	p.sendingSeveral(copyButton, 0, 1)
	p.next("deviceProfile", aProfile("v2", severalOf(nil, nil, nil, object{"title": "Lamps"})...))
	p.wake()
	p.placesUp("after another button changed", true)
	p.next("deviceProfile", aProfile("v3", severalOf(nil, object{"title": "Other"})...))
	p.wake()
	p.placesUp("after one of them changed", false)
}

func TestDialogForSeveralInALowWindow(t *testing.T) {
	each(t, bothDevices, func(t *testing.T, c onDevice) {
		for _, size := range frameSizes {
			p := onSeveral(t, c, screen{width: size.width, height: size.height}, valuesOnThePad()...)
			p.sendingSeveral(copyButton, 0, 1, 2)
			for down := range 2 {
				p.setFocus(targetDevice)
				p.press("Home", 0)
				p.pick(targetDevice, down)
				where := fmt.Sprintf("%s %d, device %d: ", c.page, size.width, down+1)
				box, cancel, last := p.side(placeDialog), p.side(targetCancel), p.side(goal(11))
				if box.Top < 0 || box.Bottom > float64(size.height) || cancel.Bottom > box.Bottom || last.Bottom > cancel.Top {
					t.Errorf("%sthe dialog stands from %.0f to %.0f, the last place ends at %.0f and Cancel at %.0f", where, box.Top, box.Bottom, last.Bottom, cancel.Bottom)
				}
				if last.Bottom-last.Top < 24 {
					t.Errorf("%sa place is %.0f px high", where, last.Bottom-last.Top)
				}
			}
		}
	})
}

func TestLayoutOfTheDialogForSeveral(t *testing.T) {
	alongside(t)
	toTheKB7 := func(p *page) {
		p.setFocus(targetDevice)
		p.press("End", 0)
		p.press("Home", 0)
		p.forward(time.Second)
	}
	cases := map[string]func(*page){
		"copy": func(p *page) { p.sendingSeveral(copyButton, 0, 1, 2) },
		"move": func(p *page) { p.sendingSeveral(moveButton, 0, 1, 2) },
		"values": func(p *page) {
			p.sendingSeveral(copyButton, 0, 1, 2)
			toTheKB7(p)
		},
		"no room": func(p *page) {
			p.sendingSeveral(copyButton, 0, 1, 2)
			p.next("deviceProfile", fullKB7("1:3"))
			p.next("deviceProfile", fullKB7("1:3"))
			toTheKB7(p)
			p.profileUp()
		},
	}
	for name, do := range byName(cases) {
		for _, theme := range themes {
			for on, c := range byName(bothDevices) {
				t.Run(name+" "+on+" "+theme, func(t *testing.T) {
					t.Parallel()
					p := onSeveral(t, c, screen{theme: theme, named: true}, valuesOnThePad()...)
					do(p)
					for _, size := range frameSizes {
						p.resize(size.width, size.height)
						p.layout(t, fmt.Sprintf("several places %s %s %s %d", name, on, theme, size.width))
					}
				})
			}
		}
	}
}
