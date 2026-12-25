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
		TestProblemOneLevelDeeper, TestSaveWaitsForAPart, TestPartThatFails, TestMovedButtonAndAnOutsideChange, TestChangeWhileAButtonIsPlaced,
		TestPopupDuringASaveOfTheBar, TestProblemOfAnotherButton, TestReadOvertaken, TestEnterHeldInThePopup, TestOutsideChangeOutOfSight,
	)
}

const (
	anyColor = `[data-key="pop:test:any"]`
	fontFile = `[data-key="pop:test:file"]`

	levelPart = `CommanderButtonParts.look = { create: function (ctx) {
		var open = document.createElement("button"), row = ctx.fields.row("Font", open);
		open.textContent = "Any color";
		open.dataset.key = "pop:test:any";
		open.addEventListener("click", function () {
			ctx.deeper("color", function () {
				var hue = document.createElement("button"), inside = ctx.fields.row("Hue", hue);
				hue.textContent = "Hue";
				hue.dataset.key = "pop:test:hue";
				return { node: inside.node, refresh: function () { inside.say(ctx.errors("color")); }, focus: function () { hue.focus(); }, end: function () {} };
			}, "pop:test:any");
		});
		return { node: row.node, refresh: function () { row.say(ctx.errors("font")); }, focus: function () { open.focus(); }, end: function () {} };
	} }, 0`

	filePart = `CommanderButtonParts.look = { create: function (ctx) {
		var pick = document.createElement("button"), row = ctx.fields.row("Font", pick);
		pick.textContent = "File";
		pick.dataset.key = "pop:test:file";
		pick.addEventListener("click", function () {
			ctx.wait("font", ctx.api.call("importFont", { path: "x" }).then(function (res) {
				if (res.error) { return res.error; }
				ctx.edit("font", function (w) { w.font = res.path; });
			}));
		});
		return { node: row.node, refresh: function () { row.say(ctx.errors("font")); }, focus: function () { pick.focus(); }, end: function () {} };
	} }, 0`
)

func refusedFor(page, position int, field, message string) object {
	return object{"file": "save.failed", "change": object{"errors": []object{{"page": page, "position": position, "field": field, "step": -1, "message": message}}}}
}

func (p *page) shownErrors() []string {
	p.t.Helper()
	var out []string
	p.js(`Array.from(document.querySelectorAll("dialog.bpop .bfield .error")).filter(testPage.shows).map(function (n) { return n.textContent; })`, &out)
	return out
}

func TestProblemOneLevelDeeper(t *testing.T) {
	p := open(t, screen{})
	p.js(levelPart, nil)
	p.lightsX()
	clicking(keyed("pop:step:2"), anyColor)(p)
	p.next("saveDeviceProfile", refusedFor(1, 0, "font", "The font is gone."))
	clicking(popupSave)(p)
	p.popupOpen("after the refused save", true)
	same(t, "the foot one level deeper", p.footSays(), "The font is gone.")
	same(t, "the lines under the fields there", p.shownErrors(), []string{})
	p.focus("after the refused save", "pop:save")
	clicking(popupBack)(p)
	same(t, "the lines under the fields of the step", p.shownErrors(), []string{"The font is gone."})
	same(t, "the foot in the step", p.footSays(), "")
	clicking(anyColor)(p)
	same(t, "the foot after going deeper again", p.footSays(), "The font is gone.")
	p.next("saveDeviceProfile", refusedFor(1, 0, "color", "The color is unknown."))
	clicking(popupSave)(p)
	same(t, "the lines for a field of the level", p.shownErrors(), []string{"The color is unknown."})
	same(t, "the foot for a field of the level", p.footSays(), "")
	p.focus("with a problem in a field of the level", "pop:test:hue")
}

func TestSaveWaitsForAPart(t *testing.T) {
	p := open(t, screen{})
	p.js(filePart, nil)
	clicking(at(0), changeShows, keyed("pop:step:2"))(p)
	p.next("importFont", object{"wait": true})
	p.fromNow()
	clicking(fontFile, popupSave)(p)
	same(t, "the saves before the answer", p.saves(), []string{})
	same(t, "the foot before the answer", p.foot(), "Cancel, Saving blue busy")
	p.popupOpen("before the answer", true)
	p.release("importFont", 1)
	p.forward(time.Second)
	p.popupOpen("after the answer", false)
	asked := p.asked("saveDeviceProfile")
	if len(asked) != 1 || !strings.Contains(asked[0], `"font":"media/fonts/example.ttf"`) {
		t.Errorf("the saves are %q, want one with the font", asked)
	}
	same(t, "the font in the card", p.lines(firstCard)[3], "Font: example")
}

func TestPartThatFails(t *testing.T) {
	each(t, map[string]struct {
		answer object
		says   string
	}{
		"refused":       {object{"change": object{"error": "The font is broken."}}, "The font is broken."},
		"a broken call": {object{"error": "importFont: something broke"}, "Could not use this file. Something broke."},
	}, func(t *testing.T, c struct {
		answer object
		says   string
	}) {
		p := open(t, screen{})
		p.js(filePart, nil)
		clicking(at(0), changeShows, keyed("pop:step:2"))(p)
		p.next("importFont", c.answer)
		clicking(fontFile)(p)
		same(t, "the line under the field", p.shownErrors(), []string{c.says})
		same(t, "the foot", p.footSays(), "")

		c.answer["wait"] = true
		p.next("importFont", c.answer)
		p.fromNow()
		clicking(fontFile, popupSave)(p)
		p.release("importFont", 1)
		p.forward(time.Second)
		p.popupOpen("after a choice that failed during the save", true)
		same(t, "the saves", p.saves(), []string{})
		same(t, "the line under the field after Save", p.shownErrors(), []string{c.says})
		same(t, "the foot after Save", p.foot(), "Cancel, Save blue")

		p.next("importFont", c.answer)
		clicking(fontFile, keyed("pop:step:1"))(p)
		p.release("importFont", 1)
		p.forward(time.Second)
		same(t, "the foot in another step", p.footSays(), c.says)
		clicking(popupSave)(p)
		p.popupOpen("after the next save", false)
	})
}

func TestMovedButtonAndAnOutsideChange(t *testing.T) {
	alongside(t)
	moved := []string{"kb7 1 b2: 1:1 Horn, 1:2 Map, 1:8 LightsX"}
	t.Run("while the popup is open", func(t *testing.T) {
		p := threeButtons(t)
		p.dragAndDrop(at(0), at(8), still)
		clicking(at(8), changeShows)(p)
		p.write(popupText, "X")
		p.next("deviceProfile", outside(0, "Lamps"))
		p.wake()
		p.fromNow()
		clicking(popupSave)(p)
		same(t, "the saves before the next click", p.saves(), []string{})
		same(t, "the foot", p.footSays(), outsideInPopup)
		clicking(popupSave)(p)
		same(t, "the saves", p.saves(), moved)
		p.popupOpen("after the next click", false)
	})
	t.Run("before the popup is opened", func(t *testing.T) {
		p := threeButtons(t)
		p.dragAndDrop(at(0), at(8), still)
		p.next("deviceProfile", outside(0, "Lamps"))
		p.wake()
		same(t, "the lines on the page", p.say(".bnote"), outsideLine+" / "+dragHint)
		clicking(at(8), changeShows)(p)
		p.write(popupText, "X")
		p.fromNow()
		clicking(popupSave)(p)
		same(t, "the saves", p.saves(), moved)
	})
}

func TestChangeWhileAButtonIsPlaced(t *testing.T) {
	alongside(t)
	t.Run("onto another profile", func(t *testing.T) {
		p := open(t, screen{})
		p.next("placeButton", object{"wait": true})
		p.dragAndDrop(at(0), keyed("profile:0"), still)
		clicking(changeShows, changeShows)(p)
		p.popupOpen("before it is placed", false)
		p.release("placeButton", 1)
		p.forward(time.Second)
		p.popupOpen("once it is placed", true)
		same(t, "the text", p.value(popupText), "Lights")
		p.write(popupText, "X")
		p.fromNow()
		clicking(popupSave)(p)
		same(t, "the saves", p.saves(), []string{"kb7 0 b1: 1:0 Lights, 1:1 Horn, 1:2 Map, 1:3 Radio, 1:4 Camera, 1:5 Reset, 1:6 Chat, 1:7 LightsX, 2:0 Notes, 2:1 Record and kb7 1 b1: 1:1 Horn, " + otherButtons})
		p.popupOpen("after the save", false)
	})
	t.Run("another button onto another profile", func(t *testing.T) {
		p := open(t, screen{})
		p.next("placeButton", object{"wait": true})
		p.dragAndDrop(at(0), keyed("profile:0"), still)
		clicking(at(1), changeShows)(p)
		p.release("placeButton", 1)
		p.forward(time.Second)
		p.popupOpen("once the page shows the other profile", false)
		same(t, "the chosen button", p.chosen(), "Row 3, column 2: Lights")
	})
	t.Run("onto another device", func(t *testing.T) {
		p := open(t, screen{before: keepStores})
		p.next("placeButton", object{"wait": true})
		p.put("move", 0, "displaypad", "desktop")
		clicking(changeShows)(p)
		p.release("placeButton", 1)
		p.forward(time.Second)
		p.popupOpen("once it is gone", false)
		same(t, "the buttons", p.titlesShown(), "- Horn Map Radio Camera Reset Chat - - - - -")
		clicking(changeShows)(p)
		p.popupOpen("after the next click", true)
	})
	t.Run("and that fails", func(t *testing.T) {
		p := open(t, screen{})
		p.next("placeButton", object{"wait": true, "error": "placeButton: something broke"})
		p.dragAndDrop(at(0), keyed("profile:0"), still)
		clicking(changeShows)(p)
		p.release("placeButton", 1)
		p.forward(time.Second)
		p.popupOpen("after the failure", true)
		same(t, "the text", p.value(popupText), "Lights")
	})
}

func TestPopupDuringASaveOfTheBar(t *testing.T) {
	alongside(t)
	begin := func(t *testing.T) *page {
		p := threeButtons(t)
		p.dragAndDrop(at(0), at(8), still)
		p.next("saveDeviceProfile", object{"wait": true})
		clicking(saveButton, at(8), changeShows)(p)
		p.write(popupText, "X")
		return p
	}
	t.Run("that works", func(t *testing.T) {
		p := begin(t)
		tidied := aProfile("s1", aButton(1, "Horn", nil), aButton(2, "Map", nil), aButton(8, "Lights", object{"color": "#FF9A3D"}))
		p.next("deviceProfile", tidied)
		p.release("saveDeviceProfile", 1)
		p.forward(time.Second)
		p.fromNow()
		clicking(popupSave)(p)
		same(t, "the saves", p.saves(), []string{"kb7 1 s1: 1:1 Horn, 1:2 Map, 1:8 LightsX"})
		p.popupOpen("after the save", false)
		p.bar("after the save", "")
	})
	t.Run("that fails", func(t *testing.T) {
		p := threeButtons(t)
		p.dragAndDrop(at(0), at(8), still)
		p.next("saveDeviceProfile", object{"wait": true, "file": "save.failed"})
		clicking(saveButton, at(8), changeShows)(p)
		p.write(popupText, "X")
		p.release("saveDeviceProfile", 1)
		p.forward(time.Second)
		p.fromNow()
		clicking(popupSave)(p)
		same(t, "the saves", p.saves(), []string{"kb7 1 b1: 1:1 Horn, 1:2 Map, 1:8 LightsX"})
		p.popupOpen("after the save", false)
	})
	t.Run("and an outside change after it", func(t *testing.T) {
		p := begin(t)
		p.release("saveDeviceProfile", 1)
		p.forward(time.Second)
		p.next("deviceProfile", aProfile("b2", aButton(1, "Horn", nil), aButton(8, "Lamps", nil)))
		p.wake()
		p.fromNow()
		clicking(popupSave)(p)
		same(t, "the saves", p.saves(), []string{})
		same(t, "the foot", p.footSays(), outsideInPopup)
	})
}

func TestProblemOfAnotherButton(t *testing.T) {
	alongside(t)
	const noKeys = "Add the keys for this step."
	for _, size := range []struct{ width, height int }{{1150, 950}, {900, 600}} {
		t.Run(fmt.Sprint(size.width), func(t *testing.T) {
			p := open(t, screen{width: size.width, height: size.height})
			p.next("saveDeviceProfile", refusedFor(2, 1, "action", noKeys))
			p.lightsX()
			clicking(popupSave)(p)
			same(t, "the foot", p.footSays(), "Could not save. Fix the problem on one of your buttons first.")
			same(t, "the page behind the popup", p.label(".bplaces"), "Buttons on page 1")
			clicking(popupCancel)(p)
			same(t, "the page after Cancel", p.label(".bplaces"), "Buttons on page 2")
			same(t, "the chosen button", p.chosen(), "Row 1, column 2: Record. "+noKeys)
			same(t, "the mark in the grid", p.flagged(), "place:1")
			same(t, "the errors", p.seen().Errors, []string{noKeys})
			p.focus("after Cancel", "place:1")
			if line := p.side(secondCard + " .error"); line.Bottom > float64(size.height)-15.5 {
				t.Errorf("the problem ends at %.0f, in a window of %d", line.Bottom, size.height)
			}
			clicking(at(0), changeShows, popupCancel)(p)
			same(t, "the chosen button after Cancel without a save", p.chosen(), "Row 1, column 1: Notes")
			p.focus("after Cancel without a save", "change:shows")
		})
	}
}

func TestReadOvertaken(t *testing.T) {
	alongside(t)
	late := func(p *page, position int) {
		first := outside(position, "Chart")
		first["wait"] = true
		p.next("deviceProfile", first)
		p.next("deviceProfile", outside(position, "Chart"))
	}
	t.Run("in the popup", func(t *testing.T) {
		p := threeButtons(t)
		p.next("saveDeviceProfile", object{"file": "save.changed"})
		p.lightsX()
		late(p, 2)
		p.fromNow()
		clicking(popupSave)(p)
		p.wake()
		p.release("deviceProfile", 1)
		p.forward(time.Second)
		same(t, "the saves", p.saves(), []string{"kb7 1 b1: 1:0 LightsX, 1:1 Horn, 1:2 Map", "kb7 1 b2: 1:0 LightsX, 1:1 Horn, 1:2 Chart"})
		p.popupOpen("after the save", false)
	})
	t.Run("in the bar", func(t *testing.T) {
		p := threeButtons(t)
		p.deleteAt(1)
		p.next("saveDeviceProfile", object{"file": "save.changed"})
		late(p, 2)
		p.fromNow()
		clicking(saveButton)(p)
		p.wake()
		p.release("deviceProfile", 1)
		p.forward(time.Second)
		same(t, "the saves", p.saves(), []string{"kb7 1 b1: 1:0 Lights, 1:2 Map", "kb7 1 b2: 1:0 Lights, 1:2 Chart"})
		p.bar("after the save", "")
	})
}

func (p *page) holdEnter() {
	p.t.Helper()
	for _, again := range []bool{false, true, true} {
		p.do("Input.dispatchKeyEvent", object{"type": "keyDown", "key": "Enter", "code": "Enter", "text": "\r", "windowsVirtualKeyCode": 13, "autoRepeat": again})
		p.forward(500 * time.Millisecond)
	}
	p.do("Input.dispatchKeyEvent", object{"type": "keyUp", "key": "Enter", "code": "Enter", "windowsVirtualKeyCode": 13})
	p.forward(time.Second)
}

func TestEnterHeldInThePopup(t *testing.T) {
	each(t, map[string]struct {
		open func(*page)
		back string
	}{
		"opened with Change":                {clicking(at(0), changeShows), "change:shows"},
		"opened on a button":                {func(p *page) { p.setFocus(at(0)); p.press("Enter", 0) }, "place:0"},
		"opened with an Enter that is held": {func(p *page) { p.setFocus(at(0)); p.holdEnter() }, "place:0"},
	}, func(t *testing.T, c struct {
		open func(*page)
		back string
	}) {
		p := open(t, screen{})
		p.fromNow()
		c.open(p)
		p.popupOpen("before Enter", true)
		p.write(popupText, "X")
		p.holdEnter()
		p.popupOpen("while Enter is held", false)
		p.focus("while Enter is held", c.back)
		same(t, "the saves", p.saves(), []string{lightsSaved})
		p.press("Enter", 0)
		p.forward(time.Second)
		p.popupOpen("after the next Enter", true)
	})
}

func TestOutsideChangeOutOfSight(t *testing.T) {
	each(t, map[string]struct{ away, back string }{
		"behind the popup": {changeShows, popupCancel},
		"on another tab":   {keyed("tab:lighting"), keyed("tab:buttons")},
	}, func(t *testing.T, c struct{ away, back string }) {
		p := threeButtons(t)
		p.deleteAt(1)
		clicking(at(0), c.away)(p)
		p.next("deviceProfile", outside(1, "Siren"))
		p.wake()
		clicking(c.back)(p)
		p.clearOfTheBar("the line about the outside change", ".bnote .warm")
		p.setFocus(at(0))
		top := p.side(at(0)).Top
		p.wake()
		same(t, "the top of the first place after another state", p.side(at(0)).Top, top)
	})
}
