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
		TestTextThatDoesNotFit, TestSaveOfATextThatDoesNotFit, TestTextThatDoesNotFitInItsFont, TestValueTextThatIsCut, TestPluginWithoutAValue, TestActionGoesWithItsValue,
		TestYesOfAnActionThatWentAway, TestNoSaveAtTheQuestion, TestFieldsOfTheStepsLineUp, TestColumnsOfTheMenu, TestPluginNamedAsABuiltIn,
	)
}

const (
	textTooLong  = "This text doesn't fit on the button. Shorten it."
	valueTooLong = "This text doesn't fit on the button. Shorten the text before or after the value."

	longText = "Toggle landing gear lights"
)

func TestTextThatDoesNotFit(t *testing.T) {
	each(t, bothDevices, func(t *testing.T, c onDevice) {
		p := open(t, screen{})
		p.visitTab(c.page, c.tab)
		clicking(at(8))(p)
		p.write(popupText, longText)
		p.forward(time.Second)
		same(t, "the line at the field", p.shownErrors(), []string{textTooLong})
		same(t, "the field is marked", p.attribute(popupText, "aria-invalid"), "true")
		same(t, "the preview has no error", p.say(popup+" .bpop-stage"), "")
		same(t, "the preview shows a picture", p.visible(popup+" .bpop-stage img"), true)
		same(t, "the foot", p.footSays(), "")
		p.focus("while typing", "pop:text")
		clicking(popupNext)(p)
		same(t, "the line in step 2", p.shownErrors(), []string{textTooLong})
		clicking(popupBack)(p)
		p.retype(popupText, "Gear lights")
		p.forward(time.Second)
		same(t, "the line at a shorter text", p.shownErrors(), []string{})
		same(t, "the mark at a shorter text", p.attribute(popupText, "aria-invalid"), "")
	})
}

func TestSaveOfATextThatDoesNotFit(t *testing.T) {
	each(t, bothDevices, func(t *testing.T, c onDevice) {
		p := open(t, screen{})
		p.visitTab(c.page, c.tab)
		clicking(at(0), changeShows)(p)
		p.retype(popupText, longText)
		clicking(lookStep)(p)
		p.next("saveDeviceProfile", refusedFor(1, 0, "title", textTooLong))
		clicking(popupSave)(p)
		p.popupOpen("after the refusal", true)
		same(t, "the step", p.steps()[0], "What this button shows now")
		p.focus("after the refusal", "pop:text")
		same(t, "the line at the field", p.shownErrors(), []string{textTooLong})
		p.retype(popupText, "Gear lights")
		p.forward(time.Second)
		same(t, "the line at a shorter text", p.shownErrors(), []string{})
		clicking(popupSave)(p)
		p.popupOpen("after the next Save", false)
	})
}

func TestTextThatDoesNotFitInItsFont(t *testing.T) {
	p := open(t, screen{})
	clicking(at(0), changeShows, lookStep)(p)
	same(t, "the line at first", p.shownErrors(), []string{})
	p.next("renderButton", object{"change": object{"cut": true}})
	clicking(textSize("large"))(p)
	same(t, "the line at the font", p.shownErrors(), []string{textTooLong})
	clicking(textSize("small"))(p)
	same(t, "the line at a smaller size", p.shownErrors(), []string{})
}

func TestValueTextThatIsCut(t *testing.T) {
	const line = ".bwords > [role=status]"
	p := onThePad(t, screen{}, aValue("sc", "speed", "Speed\n{value}"))
	clicking(at(0), changeShows, lookStep)(p)
	same(t, "the line at first", p.say(line), "")
	p.write(valueAfter, "and more")
	p.forward(time.Second)
	same(t, "the line at a text that fits", p.say(line), "")
	p.write(valueAfter, " and more")
	p.forward(time.Second)
	same(t, "the line as soon as the button cuts it", p.say(line), valueTooLong)
	same(t, "it shows as an error, as at a normal text", p.attribute(line, "class"), "note error")
	p.focus("while typing", "pop:after")
	p.retype(valueAfter, "")
	p.js(`document.execCommand("selectAll"), document.execCommand("delete")`, nil)
	p.forward(time.Second)
	same(t, "the line at a shorter text", p.say(line), "")
	p.retype(valueName, "The speed of the ship now")
	p.forward(time.Second)
	same(t, "the line at a long name", p.say(line), valueTooLong)
	p.retype(valueName, "Speed")
	p.js(`testAnswers["plugins.values"].values.speed.text = "one hundred and forty-one"`, nil)
	p.forward(time.Second + ms(10))
	same(t, "the line at a longer value", p.say(line), valueTooLong)
	p.js(`testAnswers["plugins.values"].values.speed.text = "9 m/s"`, nil)
	p.forward(time.Second + ms(10))
	same(t, "the line at a shorter value", p.say(line), "")

	p = onThePad(t, screen{}, aValue("sc", "speed", "{value} of {value} in total"))
	clicking(at(0), changeShows, lookStep)(p)
	same(t, "the line at the text as a whole", p.say(line), textTooLong)
}

func TestPluginWithoutAValue(t *testing.T) {
	alongside(t)
	t.Run("Change", func(t *testing.T) {
		p := onThePad(t, screen{}, object{})
		clicking(at(0), changeShows, kindPlugin)(p)
		same(t, "the kinds", p.tiles(), "Text, Plugin now, Picture")
		same(t, "the foot", p.foot(), "Cancel, Save blue off")
		p.fromNow()
		p.press("s", withCtrl)
		p.forward(time.Second)
		p.popupOpen("after Ctrl+S", true)
		clicking(kindText)(p)
		same(t, "the foot at Text", p.foot(), "Cancel, Save blue")
		clicking(kindPlugin, lookStep)(p)
		same(t, "the foot in step 2", p.foot(), "Cancel, Save blue")
		same(t, "the name of a value", p.visible(valueName), false)
		clicking(keyed("pop:step:1"))(p)
		same(t, "the kinds back in step 1", p.tiles(), "Text now, Plugin, Picture")
		same(t, "the saves", p.savesAsked(), "")
		clicking(kindPlugin)(p)
		p.valueOf("Flight", "speed")
		same(t, "the foot with a value", p.foot(), "Cancel, Save blue")
		clicking(popupSave)(p)
		p.savedButton(0, object{"plugin": "sc", "pluginValue": "speed"})
	})
	t.Run("a picture that is chosen", func(t *testing.T) {
		p := onThePad(t, screen{}, object{})
		clicking(at(0), changeShows)(p)
		p.next("__pickPicture", object{"wait": true})
		clicking(kindPicture)(p)
		same(t, "the foot while the file dialog is open", p.foot(), "Cancel, Save blue")
	})
}

func TestActionGoesWithItsValue(t *testing.T) {
	lights := with(aValue("sc", "ship_lights", "Ship lights\n{value}"), "steps", runsAction("ship_lights_toggle")["steps"])
	p := onThePad(t, screen{}, lights)
	clicking(at(0), changeShows)(p)
	same(t, "the line at first", p.pressSays(), lightsRun)
	p.valueOf("Ship", "doors")
	same(t, "the steps", p.inWork("b.steps"), `[{"plugin":"sc","action":"doors_toggle"}]`)
	same(t, "the line with another value", p.pressSays(), "Pressing this button runs Doors: toggle.")
	p.valueOf("Flight", "speed")
	same(t, "the line with a third value", p.pressSays(), doesNothing)
	p.valueOf("Ship", "ship_lights")
	same(t, "the line with the first value again", p.pressSays(), lightsRun)

	p = onThePad(t, screen{}, with(lights, "steps", []object{pressing("A")}))
	clicking(at(0), changeShows)(p)
	p.valueOf("Ship", "doors")
	same(t, "the line at a button that presses keys", p.pressSays(), ownStepStays)
}

func TestYesOfAnActionThatWentAway(t *testing.T) {
	alongside(t)
	entry := func(id, group string) object { return object{"id": id, "name": strings.ToUpper(id), "group": group} }
	game := func(danger bool) object {
		first := entry("x", "G")
		if danger {
			first = with(first, "confirm", true)
		}
		return aPlugin("sc", "Game", []object{entry("x", "G"), entry("y", "G")}, []object{first, entry("y", "G")})
	}
	yes := func(t *testing.T) *page {
		p := onThePad(t, screen{setup: withPlugins(game(false))}, nil)
		clicking(at(8), kindPlugin)(p)
		p.valueOf("G", "x")
		clicking(popupNext, popupNext)(p)
		p.pluginsBecome(game(true))
		same(t, "when it runs once it is dangerous", p.runsNow(), heldFor+"1.5 s")
		clicking(atPress, yesDanger)(p)
		same(t, "the yes", p.inWork("b.confirmOff.actions"), `[{"plugin":"sc","action":"x"}]`)
		clicking(popupBack, popupBack)(p)
		return p
	}
	t.Run("through another value", func(t *testing.T) {
		p := yes(t)
		p.valueOf("G", "y")
		same(t, "the button with the other action", p.inWork("[b.steps, b.confirmOff || null]"), `[[{"plugin":"sc","action":"y"}],null]`)
		clicking(popupNext, popupNext, ofStep("action", 0), scGroup("G"), scLine("x"))(p)
		same(t, "when it runs with the first action again", p.runsNow(), heldFor+"1.5 s")
		clicking(atPress)(p)
		same(t, "it asks again", p.visible(askDanger), true)
	})
	t.Run("through a text", func(t *testing.T) {
		p := yes(t)
		clicking(kindText)(p)
		same(t, "the button without the action", p.inWork("[b.steps, b.confirmOff || null]"), "[[],null]")
		clicking(kindPlugin, popupNext, popupNext)(p)
		same(t, "when it runs with the action again", p.runsNow(), heldFor+"1.5 s")
	})
}

func TestNoSaveAtTheQuestion(t *testing.T) {
	each(t, bothDevices, func(t *testing.T, c onDevice) {
		p := onDanger(t, c, with(runsAction("eject", "self_destruct"), "confirmMs", 1500))
		clicking(at(0), changeDoes)(p)
		same(t, "the foot at first", p.foot(), "Cancel, Save blue")
		clicking(atPress)(p)
		same(t, "the foot at the question", p.foot(), "Cancel, Back")
		p.fromNow()
		p.press("s", withCtrl)
		p.forward(time.Second)
		same(t, "the question after Ctrl+S", p.visible(askDanger), true)
		same(t, "the saves", p.savesAsked(), "")
		clicking(popupBack)(p)
		same(t, "the foot after Back", p.foot(), "Cancel, Save blue")
		clicking(atPress, yesDanger)(p)
		same(t, "the foot after the answer", p.foot(), "Cancel, Save blue")
	})
	t.Run("a new button", func(t *testing.T) {
		p := onDanger(t, bothDevices["DisplayPad"], nil)
		clicking(at(8), popupNext, popupNext, scGroup("Danger zone"), scLine("eject"), atPress)(p)
		same(t, "the foot at the question", p.foot(), "Cancel, Back")
	})
}

func TestFieldsOfTheStepsLineUp(t *testing.T) {
	steps := append(runsAction("doors_open", "eject", "self_destruct")["steps"].([]object), object{"run": "a.exe", "args": []string{}}, object{"open": "https://example.invalid"})
	for name, c := range byName(bothDevices) {
		p := onDanger(t, c, object{"steps": steps, "confirmMs": 1500})
		clicking(at(0), changeDoes)(p)
		for _, size := range []struct{ width, height int }{{1150, 950}, {900, 600}} {
			p.resize(size.width, size.height)
			first := p.side(ofStep("action", 0))
			for _, field := range []string{ofStep("choice", 0), ofStep("action", 1), ofStep("action", 2), ofStep("program", 3), ofStep("arguments", 3), ofStep("target", 4)} {
				near(t, fmt.Sprint(name, " at ", size.width, ", the left edge of ", field), p.side(field).Left, first.Left)
			}
			for _, field := range []string{ofStep("choice", 0), ofStep("action", 1), ofStep("action", 2), ofStep("arguments", 3), ofStep("target", 4)} {
				near(t, fmt.Sprint(name, " at ", size.width, ", the right edge of ", field), p.side(field).Right, first.Right)
			}
			names := p.side(stepRow + ":nth-child(1) .bsteprow-name")
			near(t, fmt.Sprint(name, " at ", size.width, ", the name of the step"), names.Left, first.Left)
		}
	}
}

func TestColumnsOfTheMenu(t *testing.T) {
	p := onThePad(t, screen{setup: withPlugins(thePlugin(), with(smallPlugin(), "actions", []object{}))}, nil)
	clicking(at(8), kindPlugin)(p)
	p.unfold("sc", "music")
	for _, size := range []struct{ width, height int }{{1150, 950}, {900, 600}} {
		p.resize(size.width, size.height)
		var at []float64
		p.js(`(function () {
			var text = document.createRange();
			function left(n) { text.selectNodeContents(n); return text.getBoundingClientRect().left; }
			var groups = Array.from(document.querySelectorAll(".bfind-columns .bfind-group > .bfind-cut:first-child")).map(left);
			return [Math.max.apply(null, groups), left(document.querySelector(".bfind-line .bfind-value")), left(document.querySelectorAll(".bfind-says")[1])];
		}())`, &at)
		near(t, fmt.Sprint("at ", size.width, ", the values under the second column of groups"), at[1], at[0])
		near(t, fmt.Sprint("at ", size.width, ", the caption over the values"), at[2], at[0])
	}
}

func TestPluginNamedAsABuiltIn(t *testing.T) {
	names := []string{"constructor", "__proto__", "toString"}
	list := []object{}
	for _, name := range names {
		list = append(list, aPlugin(name, "Plugin "+name, []object{{"id": "constructor", "name": "Odd one", "symbol": true}, {"id": "valueOf", "name": "Even one", "symbol": true}}, []object{}))
	}
	p := open(t, screen{setup: withPlugins(append(list, thePlugin())...)})
	p.lookOf(0)
	clicking(moreIcons)(p)
	p.unfold(append(names, "sc")...)
	shown := p.iconsShown()
	for i, name := range names {
		same(t, "the icons of "+name, shown[i+1], "Plugin "+name+": Odd one, Even one")
	}
	same(t, "the groups of the plugin after them", strings.HasPrefix(shown[4], "SC Link (unofficial): Flight 8, "), true)
}
