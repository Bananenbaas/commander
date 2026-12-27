// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"strings"
	"testing"
	"time"
)

func init() {
	comparedTests = append(comparedTests,
		TestDragSeveralOntoAProfile, TestDragSeveralWithoutRoom, TestCarriedWhileDragging, TestSeveralWaitForASave, TestOneOfSeveralIsSentElsewhere, TestSeveralThatChangeMeanwhile,
		TestPasteOnAnotherDevice, TestPasteInAnotherProfile, TestPasteOverAButtonOfAnotherProfile, TestPasteThatIsRefused, TestPasteOfValuesOnTheKB7, TestSeveralDeletedInTheBar,
	)
}

func TestDragSeveralOntoAProfile(t *testing.T) {
	type drag struct {
		on              string
		keys            int
		to              string
		buttons, marked string
		bar, sent       string
	}
	each(t, map[string]drag{
		"move on the KB7": {"KB7", 0, "profile:0", "Gear Boost Hail Gear Lamp Boost Map Hail - - - -", "3 5 7",
			"Moved 3 buttons to Desktop, page 1. / Undo / Save / Discard", "kb7 1 v1: 1:4 Lamp, 1:6 Map"},
		"copy on the KB7": {"KB7", withCtrl, "profile:0", "Gear Boost Hail Gear Lamp Boost Map Hail - - - -", "3 5 7",
			"Copied 3 buttons to Desktop, page 1. / Undo / Save / Discard", ""},
		"move on the DisplayPad": {"DisplayPad", 0, "displaypad:game:desktop", "Gear Boost Hail Gear Lamp Boost Map Hail - - - -", "3 5 7",
			"Moved 3 buttons to Desktop. / Undo / Save / Discard", "displaypad profiles/space-trader.toml v1: 1:4 Lamp, 1:6 Map"},
	}, func(t *testing.T, c drag) {
		p := onSeveral(t, bothDevices[c.on], screen{})
		selecting(0, 1, 2)(p)
		p.dragWith(c.keys, at(1), keyed(c.to), func() {
			var takes bool
			p.js(`document.querySelector(`+text(t, keyed(c.to))+`).classList.contains("drop")`, &takes)
			same(t, "the profile shows that it takes them", takes, true)
		})
		same(t, "the calls", len(p.asked("placeButton")), 1)
		same(t, "the buttons", p.titlesShown(), c.buttons)
		same(t, "the selection", p.marked(), c.marked)
		p.bar("after the drag", c.bar)
		p.fromNow()
		clicking(saveButton)(p)
		if saves := strings.Join(p.saves(), " "); !strings.Contains(saves, c.sent) || strings.Contains(saves, " and ") != (c.sent != "") {
			t.Errorf("the saves are %q, want them with %q", saves, c.sent)
		}
		p.bar("after the save", "")
	})
}

func TestDragSeveralWithoutRoom(t *testing.T) {
	each(t, map[string]struct {
		on, to string
		keys   int
		answer object
		says   string
	}{
		"no page with enough": {"KB7", "profile:0", 0, object{"why": "room", "room": 3}, "Could not move 3 buttons. Desktop has no page with enough empty spots."},
		"no spot at all":      {"KB7", "profile:0", 0, object{"why": "full"}, "Could not move 3 buttons. All spots in that game profile are taken."},
		"one page":            {"DisplayPad", "displaypad:game:desktop", withCtrl, object{"why": "room", "room": 2}, "Could not copy 3 buttons. Desktop has only 2 empty spots."},
	}, func(t *testing.T, c struct {
		on, to string
		keys   int
		answer object
		says   string
	}) {
		p := onSeveral(t, bothDevices[c.on], screen{})
		p.next("placeButton", object{"change": with(c.answer, "ok", false)})
		selecting(0, 1, 2)(p)
		p.dragWith(c.keys, at(1), keyed(c.to), still)
		same(t, "the buttons", p.titlesShown(), theSeven)
		same(t, "the selection", p.marked(), "0 1 2")
		same(t, "the errors under the cards", p.seen().Errors, []string{})
		p.bar("after the drag", c.says)
		clicking(at(4))(p)
		p.bar("after another choice", "")
	})
}

type carriedNow struct {
	Edges int
	Drawn bool
	Count string
}

func (p *page) carried() carriedNow {
	p.t.Helper()
	var out carriedNow
	p.js(`(function (n) {
		var canvas = n && n.querySelector("canvas");
		return !n ? { edges: 0, drawn: false, count: "" } : {
			edges: n.querySelectorAll(".bcarry-edge").length, count: n.querySelector(".bdrag-count").textContent,
			drawn: !!canvas && canvas.getContext("2d").getImageData(0, 0, canvas.width, canvas.height).data.some(function (v, i) { return i % 4 < 3 && v > 100; })
		};
	}(document.querySelector(".bcarry")))`, &out)
	return out
}

func TestCarriedWhileDragging(t *testing.T) {
	each(t, map[string]struct {
		places []int
		want   carriedNow
	}{
		"one":   {[]int{0}, carriedNow{}},
		"two":   {[]int{0, 1}, carriedNow{1, true, "2"}},
		"three": {[]int{0, 1, 2}, carriedNow{2, true, "3"}},
		"five":  {[]int{0, 1, 2, 4, 6}, carriedNow{2, true, "5"}},
	}, func(t *testing.T, c struct {
		places []int
		want   carriedNow
	}) {
		p := onSeveral(t, bothDevices["KB7"], screen{})
		selecting(c.places...)(p)
		p.dragAndDrop(at(0), at(3), func() {
			same(t, "what the pointer carries", p.carried(), c.want)
		})
		same(t, "after the drop", p.carried(), carriedNow{})
	})
}

func TestSeveralWaitForASave(t *testing.T) {
	p := onSeveral(t, bothDevices["KB7"], screen{})
	p.deleteAt(6)
	p.next("saveDeviceProfile", object{"wait": true})
	clicking(saveButton)(p)
	selecting(0, 1, 2)(p)
	p.fromNow()
	p.dragAndDrop(at(1), keyed("profile:0"), still)
	same(t, "the calls while the page is saved", p.asked("placeButton"), []string{})
	p.release("saveDeviceProfile", 1)
	p.forward(time.Second)
	same(t, "the calls after the save", len(p.asked("placeButton")), 1)
	p.bar("after the save", "Moved 3 buttons to Desktop, page 1. / Undo / Save / Discard")
}

func TestOneOfSeveralIsSentElsewhere(t *testing.T) {
	p := onSeveral(t, bothDevices["KB7"], screen{})
	p.deleteAt(6)
	p.next("saveDeviceProfile", object{"wait": true})
	clicking(saveButton)(p)
	p.sendingSeveral(moveButton, 0, 1)
	p.profileUp()
	clicking(goal(9))(p)
	clicking(at(0))(p)
	p.fromNow()
	p.dragAndDrop(at(0), keyed("profile:2"), still)
	p.release("saveDeviceProfile", 1)
	p.forward(time.Second)
	same(t, "the errors", p.seen().Errors, []string{})
	clicking(saveButton)(p)
	saves := strings.Join(p.saves(), " ")
	for _, want := range []string{"kb7 1 s1: 1:2 Hail, 1:4 Lamp", "1:4 Lamp, 1:6 Map, 1:10 Boost", "1:3 Gear"} {
		if !strings.Contains(saves, want) {
			t.Errorf("the saves are %q, without %q", saves, want)
		}
	}
	if strings.Contains(saves, "1:9 Gear") || strings.Count(saves, "1:0 Gear") != 2 {
		t.Errorf("Gear went to two places: %q", saves)
	}
}

func TestSeveralThatChangeMeanwhile(t *testing.T) {
	const lost = "Could not move 3 buttons. One of them changed in the meantime."
	p := onSeveral(t, bothDevices["KB7"], screen{})
	selecting(0, 1, 2)(p)
	p.next("placeButton", object{"wait": true})
	p.dragAndDrop(at(1), keyed("profile:0"), still)
	p.next("deviceProfile", aProfile("v2", severalOf(nil, object{"title": "Other"})...))
	p.wake()
	p.release("placeButton", 1)
	p.forward(time.Second)
	same(t, "the errors", p.seen().Errors, []string{lost})
	same(t, "the buttons", p.titlesShown(), "Gear Other Hail - Lamp - Map - - - - -")
	p.bar("after the drag", "")
	p.dragAndDrop(at(1), at(3), func() {
		p.next("deviceProfile", aProfile("v3", severalOf(object{"title": "Again"})...))
		p.wake()
	})
	same(t, "the errors in the grid", p.seen().Errors, []string{lost})
}

func TestPasteOnAnotherDevice(t *testing.T) {
	p := onSeveral(t, bothDevices["KB7"], screen{}, severalOf(object{"label": "A"}, object{"label": "B"})...)
	selecting(0, 1, 4)(p)
	p.gridKey("c")
	p.visitTab("displaypad", "displaypad:buttons")
	p.setFocus(at(0))
	p.press("End", 0)
	p.setFocus(at(5))
	p.fromNow()
	p.press("F10", withShift)
	p.forward(time.Second)
	same(t, "the menu", p.spotActions()[1], "Paste")
	p.press("Escape", 0)
	p.forward(time.Second)
	p.gridKey("v")
	same(t, "the buttons", p.titlesShown(), "Power Shields Engines Fuel Chat Gear Map Boost Lamp - - Desktop")
	same(t, "the selection", p.marked(), "5 7 8")
	p.focus("after Paste", "place:5")
	p.bar("after Paste", undoWaits)
	same(t, "what was left out", p.say(".bsaid"), "The DisplayPad can't show the KB7's small labels under these buttons, so the labels were left out.")
	p.gridKey("z")
	same(t, "after Undo", p.titlesShown(), "Power Shields Engines Fuel Chat - Map - - - - Desktop")
	p.bar("after Undo", "")
	same(t, "the saves", p.savesAsked(), "")
}

func TestPasteInAnotherProfile(t *testing.T) {
	p := onSeveral(t, bothDevices["KB7"], screen{}, severalOf(object{"state": "Radio"})...)
	selecting(0, 1)(p)
	p.gridKey("c")
	p.next("deviceProfile", object{"change": object{"version": "x1", "states": []string{}, "buttons": []object{aButton(0, "Old", nil)}}})
	clicking(keyed("profile:0"))(p)
	p.setFocus(at(0))
	p.gridKey("ArrowDown")
	p.fromNow()
	p.gridKey("v")
	same(t, "the buttons", p.titlesShown(), "Old - - Gear Boost - - - - - - -")
	same(t, "the calls", len(p.asked("placeButton")), 1)
	same(t, "what was left out", p.say(".bsaid"), "That game profile doesn't have the status light \"Radio\", so that step was left out.")
	p.bar("after Paste", undoWaits)
	clicking(saveButton)(p)
	var states []string
	p.js(`standIn.calls.filter(function (c) { return c.call === "saveDeviceProfile"; }).pop().args.buttons.map(function (b) { return b.state; })`, &states)
	same(t, "the status lights that are saved", states, []string{"", "", ""})
}

func TestPasteOverAButtonOfAnotherProfile(t *testing.T) {
	p := onSeveral(t, bothDevices["KB7"], screen{})
	clicking(at(0))(p)
	p.gridKey("c")
	clicking(keyed("profile:0"), at(4))(p)
	p.gridKey("v")
	same(t, "the buttons", p.titlesShown(), "Gear Boost Hail - Gear - Map - - - - -")
	p.gridKey("z")
	same(t, "after Undo", p.titlesShown(), theSeven)
}

func TestPasteThatIsRefused(t *testing.T) {
	each(t, map[string]struct {
		places []int
		answer object
		says   string
	}{
		"a file outside":              {[]int{0, 1}, object{"why": "file", "says": "The picture is outside the folder."}, "Could not paste 2 buttons. The picture is outside the folder."},
		"one without a step":          {[]int{0}, object{"why": "step", "name": "Gear"}, "Could not paste the button. Add at least one step first."},
		"several, one without a step": {[]int{0, 1}, object{"why": "step", "name": "Boost"}, "Could not paste 2 buttons. Boost has no steps. Add at least one first."},
		"a spot taken meanwhile":      {[]int{0, 1}, object{"why": "taken"}, "Could not paste 2 buttons. The spot you chose is taken."},
	}, func(t *testing.T, c struct {
		places []int
		answer object
		says   string
	}) {
		p := onSeveral(t, bothDevices["KB7"], screen{})
		selecting(c.places...)(p)
		p.gridKey("c")
		clicking(keyed("profile:0"))(p)
		p.setFocus(at(0))
		p.next("placeButton", object{"change": with(c.answer, "ok", false)})
		p.gridKey("v")
		p.bar("after Paste", c.says)
		same(t, "the buttons", p.titlesShown(), theSeven)
		same(t, "the errors under the cards", p.seen().Errors, []string{})
	})
}

func TestPasteOfValuesOnTheKB7(t *testing.T) {
	paste := func(t *testing.T, places ...int) *page {
		p := onSeveral(t, bothDevices["DisplayPad"], screen{}, valuesOnThePad()...)
		selecting(places...)(p)
		p.gridKey("c")
		p.visitTab("kb7", "buttons")
		p.setFocus(at(0))
		p.gridKey("ArrowDown")
		p.gridKey("v")
		return p
	}
	t.Run("with steps and without", func(t *testing.T) {
		p := paste(t, 0, 1, 2)
		same(t, "the lines", p.say(".bsaid"), "The KB7 can't show plugin values, so that button shows only its name and icon. / The KB7 can't show plugin values, so one button that only shows a value was left out.")
		same(t, "the selected ones", len(strings.Fields(p.marked())), 2)
	})
	t.Run("one", func(t *testing.T) {
		p := paste(t, 0)
		same(t, "the line", p.say(".bsaid"), valueStays)
	})
	t.Run("only without steps", func(t *testing.T) {
		p := paste(t, 1)
		p.bar("after Paste", valueNoStep)
	})
}

func TestSeveralDeletedInTheBar(t *testing.T) {
	p := onSeveral(t, bothDevices["KB7"], screen{})
	selecting(0, 1, 2)(p)
	clicking(deleteButton)(p)
	p.bar("after Delete", "Deleted 3 buttons. / Undo / Save / Discard")
	p.gridKey("z")
	p.bar("after Undo", "")
	p.deleteAt(0)
	p.bar("after one is deleted", undoWaits)
}
