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
		TestValueOnAButton, TestValueByKeyboard, TestAnotherValue, TestNoValuesOnTheKB7, TestWhatTheUserChoseStays, TestNameOfASavedValue, TestIconOfAValue, TestIconOfAValueThatFails, TestLastIconWithAValue,
		TestActionOfAValue, TestActionsThatComeAlong, TestBackToATextOrAPicture, TestTextWithoutAStep, TestNameAndTextAfter, TestLongestTextOfAValue, TestNoMoreLettersFit, TestWholeTextOfAValue,
		TestValueNow, TestValueOfAPluginThatIsOff, TestPluginChangesWhileThePopupIsOpen,
		TestActionInItsRow, TestActionOfAPluginThatIsOff, TestFirstActionBringsItsIcon, TestPluginFieldsForAScreenReader, TestPluginFieldsInAContrastTheme, TestLayoutOfPluginValues,
	)
}

const (
	kindPlugin = `[data-key="pop:kind:plugin"]`
	valueField = `[data-key="pop:value"]`
	valueName  = `[data-key="pop:name"]`
	valueAfter = `[data-key="pop:after"]`
	valueWhole = `[data-key="pop:whole"]`
	drawnAs    = `[b.pluginText, b.symbol, b.titleX]`
	chosenAs   = `[b.plugin, b.pluginValue, b.pluginText]`
)

func scLine(id string) string  { return keyed("pop:line:sc:" + id) }
func scGroup(id string) string { return keyed("pop:group:sc:" + id) }

func onThePad(t *testing.T, s screen, more object) *page {
	t.Helper()
	if s.setup == nil {
		s.setup = withPlugins(thePlugin())
	}
	if s.width == 0 {
		s.width, s.height = 1150, 950
	}
	p := open(t, s)
	p.js(keepWork, nil)
	if more != nil {
		p.next("deviceProfile", aProfile("v1", aButton(0, "Lights", more)))
	}
	p.visitTab("displaypad", "displaypad:buttons")
	return p
}

func aValue(plugin, id, says string) object {
	return object{"title": "", "plugin": plugin, "pluginValue": id, "pluginText": says}
}

func (p *page) valueOf(group, id string) {
	p.t.Helper()
	if !p.visible(menuSearch) {
		clicking(valueField)(p)
	}
	if p.visible(menuAll) {
		clicking(menuAll)(p)
	}
	clicking(scGroup(group), scLine(id))(p)
}

func (p *page) askedFor(what string) []string {
	p.t.Helper()
	out := []string{}
	for _, call := range p.asked("plugins") {
		if strings.HasPrefix(call, `plugins {"`+what+`"`) {
			out = append(out, call)
		}
	}
	return out
}

func (p *page) field(selector string) string { p.t.Helper(); return p.say(selector) }

func (p *page) drawnLarge() int {
	p.t.Helper()
	return strings.Count(strings.Join(p.asked("renderButton"), " "), `"large":true`)
}

func (p *page) lastDrawn() string {
	p.t.Helper()
	all := p.asked("renderButton")
	if len(all) == 0 {
		return ""
	}
	return all[len(all)-1]
}

func TestValueOnAButton(t *testing.T) {
	p := onThePad(t, screen{}, nil)
	clicking(at(8))(p)
	same(t, "the kinds", p.tiles(), "Text now, Plugin, Picture")
	clicking(kindPlugin)(p)
	same(t, "the kinds after Plugin", p.tiles(), "Text, Plugin now, Picture")
	p.focus("in the menu", "pop:search")
	same(t, "the first group", p.offers()[0], "Flight | 13")
	same(t, "the button before a value is chosen", p.inWork(chosenAs), `["","",""]`)
	p.fromNow()
	clicking(scGroup("Flight"), scLine("speed"))(p)
	same(t, "the button", p.inWork(chosenAs), `["sc","speed","Speed\n{value}"]`)
	if got := p.lastDrawn(); !strings.Contains(got, `"pluginText":"Speed\n{value}"`) || !strings.Contains(got, `"large":true`) {
		t.Errorf("the preview is drawn as %s", got)
	}
	same(t, "the menu after the choice", p.visible(menuSearch), false)
	same(t, "the field", p.field(valueField), "Speed / 141 m/s")
	same(t, "the label", p.say(".bvalue"), "From the plugin / Speed / 141 m/s / "+doesNothing)
	p.focus("after the choice", "pop:value")
	same(t, "the kinds after the choice", p.tiles(), "Text, Plugin now, Picture")
	clicking(popupNext)(p)
	p.focus("in step 2", "pop:name")
	same(t, "the name", p.value(valueName), "Speed")
	same(t, "the text after", p.value(valueAfter), "")
	clicking(popupNext, addable("wait"))(p)
	p.fromNow()
	clicking(popupSave)(p)
	p.popupOpen("after Save", false)
	p.savedButton(8, object{"title": "", "plugin": "sc", "pluginValue": "speed", "pluginText": "Speed\n{value}", "symbol": "media/symbols/sc-speed.png", "steps": []object{{"waitMs": 100}}})
	same(t, "what it shows", p.lines(firstCard)[:2], []string{"Plugin: Speed", "Icon: Speed"})
}

func TestValueByKeyboard(t *testing.T) {
	p := onThePad(t, screen{}, object{})
	clicking(at(0), changeShows)(p)
	p.setFocus(keyed("pop:kind:text"))
	p.press("ArrowRight", 0)
	p.press("Enter", 0)
	p.forward(time.Second)
	p.focus("after Plugin", "pop:search")
	p.do("Input.insertText", object{"text": "g force"})
	p.forward(0)
	p.press("Enter", 0)
	p.forward(time.Second)
	p.focus("after Enter", "pop:value")
	same(t, "the field", p.field(valueField), "G-force / 1.1 G")
	p.press("ArrowDown", 0)
	p.focus("ArrowDown opens the menu", "pop:search")
	p.press("Escape", 0)
	p.focus("after Escape", "pop:value")
	p.press("Enter", 0)
	p.focus("Enter opens it too", "pop:search")
	p.do("Input.insertText", object{"text": "heading"})
	p.forward(0)
	p.press("Enter", 0)
	p.focus("after another one", "pop:value")
	p.fromNow()
	p.press("s", withCtrl)
	p.forward(time.Second)
	p.savedButton(0, object{"pluginValue": "heading", "pluginText": "Heading\n{value}", "steps": []object{pressing("A")}})
}

func TestAnotherValue(t *testing.T) {
	p := onThePad(t, screen{}, nil)
	clicking(at(8), kindPlugin)(p)
	p.valueOf("Flight", "speed")
	clicking(valueField)(p)
	same(t, "the groups", p.offers()[0], "Flight | 13 chosen")
	same(t, "the foot one level deeper", p.foot(), "Cancel, Back, Next blue off")
	clicking(scGroup("Flight"))(p)
	same(t, "the chosen line", p.offers()[0], "Speed | 141 m/s chosen now")
	p.press("Escape", 0)
	p.press("Escape", 0)
	p.focus("after Escape", "pop:value")
	same(t, "the button after Escape", p.inWork(chosenAs), `["sc","speed","Speed\n{value}"]`)
	p.valueOf("Shields, hull, and fuel", "hydrogen_fuel")
	p.focus("after another value", "pop:value")
	same(t, "the button", p.inWork(chosenAs), `["sc","hydrogen_fuel","Hydrogen fuel\n{value}"]`)
	same(t, "the field", p.field(valueField), "Hydrogen fuel / 68%")
	p.pluginsBecome(thePlugin(), smallPlugin())
	clicking(valueField)(p)
	p.fromNow()
	clicking(foldOf("music"), keyed("pop:line:music:track"))(p)
	same(t, "a value of another plugin", p.inWork(chosenAs), `["music","track","Track\n{value}"]`)
	same(t, "the calls that save", p.savesAsked(), "")
}

func TestNoValuesOnTheKB7(t *testing.T) {
	p := open(t, screen{setup: withPlugins(thePlugin())})
	clicking(at(8))(p)
	same(t, "the kinds", p.tiles(), "Text now, Plugin, Picture")
	p.write(popupText, "Hello")
	clicking(popupNext)(p)
	p.focus("in step 2", "pop:icon:none")
	same(t, "the name", p.visible(valueName), false)
}

func TestWhatTheUserChoseStays(t *testing.T) {
	p := onThePad(t, screen{}, nil)
	clicking(at(8), kindPlugin)(p)
	p.valueOf("Flight", "speed")
	clicking(popupNext)(p)
	p.retype(valueName, "Velocity")
	p.retype(valueAfter, "now")
	clicking(icon("folder"), icon("mic"), popupBack)(p)
	p.valueOf("Shields, hull, and fuel", "hull")
	same(t, "after another value", p.inWork(drawnAs), `["Velocity\n{value} now","media/symbols/mic.png",null]`)
	clicking(popupNext, icon("none"), popupBack)(p)
	p.valueOf("Flight", "speed")
	same(t, "after None", p.inWork(`b.symbol`), `""`)
	clicking(popupNext)(p)
	p.retype(valueName, "")
	p.setFocus(valueName)
	p.js(`document.execCommand("selectAll"), document.execCommand("delete")`, nil)
	same(t, "without a name", p.inWork(`b.pluginText`), `"{value} now"`)
	clicking(popupBack)(p)
	p.valueOf("Flight", "heading")
	same(t, "the name stays away", p.inWork(`b.pluginText`), `"{value} now"`)
}

func TestNameOfASavedValue(t *testing.T) {
	each(t, map[string]struct{ says, icon, want string }{
		"its own name and icon":    {"Speed\n{value}", "media/symbols/sc-speed.png", `["Hull\n{value}","media/symbols/sc-hull.png",null]`},
		"its own name on one line": {"Speed: {value}", "", `["Speed: {value}","media/symbols/sc-hull.png",null]`},
		"its own name with a text": {"Speed {value} now", "", `["Hull {value} now","media/symbols/sc-hull.png",null]`},
		"another name and icon":    {"Fast\n{value}", "media/symbols/mic.png", `["Fast\n{value}","media/symbols/sc-hull.png",null]`},
		"without a name":           {"", "", `["","media/symbols/sc-hull.png",null]`},
		"two values":               {"{value} of {value}", "", `["{value} of {value}","media/symbols/sc-hull.png",null]`},
	}, func(t *testing.T, c struct{ says, icon, want string }) {
		p := onThePad(t, screen{}, with(aValue("sc", "speed", c.says), "symbol", c.icon))
		clicking(at(0), changeShows)(p)
		p.valueOf("Shields, hull, and fuel", "hull")
		same(t, "after another value", p.inWork(drawnAs), c.want)
	})
}

func TestIconOfAValue(t *testing.T) {
	p := onThePad(t, screen{}, nil)
	clicking(at(8), kindPlugin)(p)
	p.fromNow()
	p.valueOf("Flight", "speed")
	same(t, "the call", p.asked("importPicture"), []string{`importPicture {"plugin":"sc","id":"speed","kind":"symbol"}`})
	same(t, "with an icon", p.inWork(drawnAs), `["Speed\n{value}","media/symbols/sc-speed.png",null]`)
	p.fromNow()
	p.valueOf("Quantum travel", "quantum_destination")
	same(t, "the calls for a value without an icon", p.asked("importPicture"), []string{})
	same(t, "without an icon", p.inWork(drawnAs), `["Quantum destination\n{value}","",0.5]`)
	p.valueOf("Flight", "speed")
	same(t, "with the icon again", p.inWork(drawnAs), `["Speed\n{value}","media/symbols/sc-speed.png",null]`)
	clicking(popupNext)(p)
	same(t, "the icons", strings.HasPrefix(p.tilesOf("Icon"), "None, Speed now, "), true)

	p = onThePad(t, screen{}, with(aValue("sc", "speed", "Speed\n{value}"), "symbol", "media/symbols/sc-speed.png"))
	clicking(at(0), changeShows)(p)
	p.valueOf("Quantum travel", "quantum_destination")
	same(t, "a saved one without its icon", p.inWork(drawnAs), `["Quantum destination\n{value}","",0.5]`)
}

func TestIconOfAValueThatFails(t *testing.T) {
	p := onThePad(t, screen{}, object{})
	clicking(at(0), changeShows, kindPlugin)(p)
	p.next("importPicture", object{"error": "importPicture: The drive is full."})
	p.valueOf("Flight", "speed")
	same(t, "the foot", p.footSays(), "Could not read the icons of SC Link (unofficial). The drive is full.")
	same(t, "the button", p.inWork(drawnAs), `["Speed\n{value}","",null]`)
	p.fromNow()
	clicking(popupSave)(p)
	p.popupOpen("after Save", false)
	p.savedButton(0, object{"pluginValue": "speed", "symbol": ""})
}

func TestLastIconWithAValue(t *testing.T) {
	alongside(t)
	held := object{"wait": true}
	t.Run("another value", func(t *testing.T) {
		p := onThePad(t, screen{}, nil)
		clicking(at(8), kindPlugin)(p)
		p.next("importPicture", held)
		p.valueOf("Flight", "speed")
		p.valueOf("Flight", "heading")
		p.release("importPicture", 1)
		p.forward(time.Second)
		same(t, "the icon", p.inWork(`b.symbol`), `"media/symbols/sc-heading.png"`)
	})
	t.Run("a text", func(t *testing.T) {
		p := onThePad(t, screen{}, object{})
		clicking(at(0), changeShows, kindPlugin)(p)
		p.next("importPicture", held)
		p.valueOf("Flight", "speed")
		clicking(kindText)(p)
		p.fromNow()
		clicking(popupSave)(p)
		p.release("importPicture", 1)
		p.forward(time.Second)
		p.popupOpen("after the answer", false)
		p.savedButton(0, object{"title": "Lights", "symbol": "", "plugin": ""})
	})
	t.Run("an icon the user chose", func(t *testing.T) {
		p := onThePad(t, screen{}, nil)
		clicking(at(8), kindPlugin)(p)
		p.valueOf("Flight", "speed")
		clicking(popupNext)(p)
		p.next("useSymbol", held)
		clicking(icon("mic"), popupBack)(p)
		p.valueOf("Flight", "heading")
		p.release("useSymbol", 1)
		p.forward(time.Second)
		same(t, "the icon", p.inWork(`b.symbol`), `"media/symbols/mic.png"`)
	})
	t.Run("a file the user chose", func(t *testing.T) {
		p := onThePad(t, screen{}, nil)
		clicking(at(8), kindPlugin)(p)
		p.valueOf("Flight", "speed")
		clicking(popupNext, moreIcons)(p)
		p.next("__pickPicture", object{"change": object{"path": `C:\Pictures\mine.png`}})
		p.next("importPicture", object{"wait": true, "change": object{"path": "media/symbols/mine.png"}})
		clicking(iconFile, popupBack, popupBack)(p)
		p.valueOf("Flight", "heading")
		p.release("importPicture", 1)
		p.forward(time.Second)
		same(t, "the icon", p.inWork(`b.symbol`), `"media/symbols/mine.png"`)
	})
}

const lightsRun = "Pressing this button runs Ship lights: toggle."

func TestActionOfAValue(t *testing.T) {
	const toggles = `[{"plugin":"sc","action":"ship_lights_toggle"}]`
	p := onThePad(t, screen{}, nil)
	clicking(at(8), kindPlugin)(p)
	p.valueOf("Ship", "ship_lights")
	same(t, "the steps", p.inWork("b.steps"), toggles)
	same(t, "the line that says so", p.pressSays(), lightsRun)
	clicking(popupNext, popupNext)(p)
	same(t, "the step", p.stepRows(), []string{"Plugin action | Action, Option | remove"})
	same(t, "the line in step 3", p.namesIn(".bdoes > .note"), []string{"Added because you chose Ship lights."})
	clicking(popupBack, popupBack)(p)
	p.valueOf("Flight", "speed")
	same(t, "the steps with another value", p.inWork("b.steps"), `[]`)
	same(t, "the line with another value", p.pressSays(), doesNothing)
	p.valueOf("Ship", "doors")
	same(t, "the steps with a third value", p.inWork("b.steps"), `[{"plugin":"sc","action":"doors_toggle"}]`)
	clicking(popupNext, popupNext, addStep, addable("wait"))(p)
	same(t, "the line after another step", p.namesIn(".bdoes > .note"), []string{})
	clicking(popupBack, popupBack)(p)
	same(t, "the line in step 1 after that", p.pressSays(), ownStepsStay)
	p.valueOf("Ship", "ship_lights")
	same(t, "the steps the user has made stay", p.inWork("b.steps"), `[{"plugin":"sc","action":"doors_toggle"},{"waitMs":100}]`)
}

func TestActionsThatComeAlong(t *testing.T) {
	value := func(name, group string) object { return object{"id": idOf(name), "name": name, "group": group} }
	danger := func(o object) object { return with(o, "confirm", true) }
	set := func(name, group, choice string) object {
		return object{"id": idOf(name + choice), "name": name + ": " + choice, "group": group, "set": name, "choice": choice}
	}
	values := []object{value("Horn", "Ship"), value("Eject", "Ship"), value("Mode", "Ship"), value("Lamp", "Ship"), value("Map", "Ship"), value("Siren", "Ship")}
	actions := []object{
		{"id": "sound", "name": "Horn", "group": "Ship"}, danger(value("Eject", "Ship")), set("Mode", "Ship", "Guns"), set("Mode", "Ship", "Mining"),
		set("Lamp", "Ship", "On"), set("Lamp", "Ship", "Toggle"), value("Map", "Cabin"), danger(set("Siren", "Ship", "Toggle")), set("Siren", "Ship", "Off"),
	}
	p := onThePad(t, screen{setup: withPlugins(aPlugin("sc", "Game", values, actions))}, nil)
	clicking(at(8), kindPlugin)(p)
	for _, c := range []struct{ value, choice, want string }{
		{"horn", "", `[[{"plugin":"sc","action":"sound"}],0]`}, {"eject", "", `[[{"plugin":"sc","action":"eject"}],1500]`}, {"lamp", "", `[[{"plugin":"sc","action":"lamptoggle"}],0]`},
		{"mode", "modeguns", `[[{"plugin":"sc","action":"modeguns"}],0]`}, {"map", "", `[[],0]`}, {"siren", "", `[[{"plugin":"sc","action":"sirentoggle"}],1500]`},
	} {
		p.valueOf("Ship", c.value)
		if c.choice != "" {
			clicking(choiceOf(c.choice))(p)
		}
		same(t, "the steps with "+c.value, p.inWork("[b.steps, b.confirmMs]"), c.want)
	}
	clicking(popupCancel, at(0), changeShows, kindPlugin)(p)
	p.valueOf("Ship", "horn")
	same(t, "a button that has a step", p.inWork("b.steps"), `[{"keys":["U"]}]`)
	same(t, "the line at a button that has a step", p.pressSays(), ownStepStays)
}

func TestBackToATextOrAPicture(t *testing.T) {
	alongside(t)
	was := object{"steps": []object{}, "plugin": "", "titleX": 0.5, "titleY": 0.5}
	t.Run("a text that was there", func(t *testing.T) {
		p := onThePad(t, screen{}, was)
		clicking(at(0), changeShows)(p)
		before := p.inWork("b")
		clicking(kindPlugin)(p)
		p.valueOf("Ship", "ship_lights")
		clicking(kindText)(p)
		same(t, "the text", p.value(popupText), "Lights")
		same(t, "the button is as it was", p.inWork("b"), before)
		clicking(kindPlugin)(p)
		p.focus("back at the value", "pop:value")
		same(t, "the value is still there", p.inWork(chosenAs), `["sc","ship_lights","Ship lights\n{value}"]`)
		same(t, "its action is there again", p.pressSays(), lightsRun)
		p.valueOf("Flight", "speed")
		clicking(kindText)(p)
		same(t, "the button after a value with an icon", p.inWork("b"), before)
		clicking(kindPlugin)(p)
		same(t, "the icon is there again", p.inWork(drawnAs), `["Speed\n{value}","media/symbols/sc-speed.png",null]`)
	})
	t.Run("without a text", func(t *testing.T) {
		p := onThePad(t, screen{}, nil)
		clicking(at(8), kindPlugin)(p)
		p.valueOf("Flight", "speed")
		clicking(kindText)(p)
		same(t, "the text", p.value(popupText), "Speed")
		same(t, "the button", p.inWork("[b.title, b.plugin, b.symbol]"), `["Speed","",""]`)
		clicking(kindPlugin)(p)
		p.valueOf("Flight", "altitude_above_sea_level")
		clicking(kindText)(p)
		same(t, "the text of another value fits", p.value(popupText), "Altitude above sea")
		clicking(kindPlugin, popupNext)(p)
		p.retype(valueName, "Height")
		clicking(keyed("pop:step:1"), kindText)(p)
		same(t, "the text after another name", p.value(popupText), "Height")
		p.retype(popupText, "Mine")
		clicking(kindPlugin)(p)
		p.valueOf("Flight", "heading")
		clicking(kindText)(p)
		same(t, "a text that was typed", p.value(popupText), "Mine")
	})
	t.Run("a picture", func(t *testing.T) {
		p := onThePad(t, screen{}, was)
		clicking(at(0), changeShows, kindPlugin)(p)
		p.valueOf("Ship", "ship_lights")
		p.picks("a.png")
		clicking(kindPicture)(p)
		same(t, "the button", p.inWork("[b.picture, b.plugin, b.symbol, b.steps]"), `["media/pictures/example.png","","",[]]`)
		clicking(kindPlugin)(p)
		same(t, "the value again", p.inWork("[b.picture, b.plugin, b.steps]"), `["","sc",[{"plugin":"sc","action":"ship_lights_toggle"}]]`)
	})
	t.Run("saved", func(t *testing.T) {
		p := onThePad(t, screen{}, aValue("sc", "speed", "Speed\n{value}"))
		clicking(at(0), changeShows, kindText)(p)
		same(t, "the text", p.value(popupText), "Speed")
		p.fromNow()
		clicking(popupSave)(p)
		p.savedButton(0, object{"title": "Speed", "plugin": "", "pluginValue": "", "pluginText": ""})
	})
}

func TestTextWithoutAStep(t *testing.T) {
	p := onThePad(t, screen{}, with(aValue("sc", "speed", "Speed\n{value}"), "steps", []object{}))
	clicking(at(0), changeShows)(p)
	same(t, "the steps", p.steps(), []string{"What this button shows now", "How this button looks", "What this button does"})
	same(t, "the foot", p.foot(), "Cancel, Save blue")
	clicking(kindText)(p)
	p.fromNow()
	clicking(popupSave)(p)
	same(t, "the saves without a step", p.savesAsked(), "")
	same(t, "the steps after Save", p.steps()[2], "What this button does now")
	same(t, "the foot after Save", p.footSays(), "Add at least one step.")
	clicking(addable("wait"), popupSave)(p)
	p.popupOpen("after a step", false)
	p.savedButton(0, object{"title": "Speed", "plugin": "", "steps": []object{{"waitMs": 100}}})
	clicking(changeShows)(p)
	same(t, "the steps of a button that has one", len(p.steps()), 2)
}

func TestNameAndTextAfter(t *testing.T) {
	each(t, map[string]struct{ says, name, after, want string }{
		"a line between":        {"Fuel\n{value}", "Tank", "", "Tank\n{value}"},
		"a space between":       {"Fuel {value} left", "Tank", "in it", "Tank {value} in it"},
		"more between":          {"Fuel:  {value}%", "Tank:", "%%", "Tank:  {value}%%"},
		"nothing yet":           {"{value}", "Tank", "left", "Tank\n{value} left"},
		"only a text after":     {"{value} %", "", "left", "{value} left"},
		"the value on its line": {"{value}\nleft", "Tank", "right", "Tank\n{value}\nright"},
	}, func(t *testing.T, c struct{ says, name, after, want string }) {
		p := onThePad(t, screen{}, aValue("sc", "hydrogen_fuel", c.says))
		clicking(at(0), changeShows, lookStep)(p)
		var unlabeled []string
		p.js("testLayout.unlabeled()", &unlabeled)
		same(t, "the fields without a label", unlabeled, []string{})
		same(t, "the labels", strings.Join(p.namesIn(".bwords .label-caps"), ", "), "Text before the value, Text after the value")
		if c.name != "" {
			p.retype(valueName, c.name)
		}
		if c.after != "" {
			p.retype(valueAfter, c.after)
		}
		p.fromNow()
		clicking(popupSave)(p)
		p.savedButton(0, object{"pluginText": c.want, "pluginValue": "hydrogen_fuel"})
	})
}

func TestLongestTextOfAValue(t *testing.T) {
	long := strings.TrimSpace(strings.Repeat("Quantum ", 8))
	p := onThePad(t, screen{setup: withPlugins(aPlugin("sc", "Game", []object{{"id": "long", "name": long, "group": "G"}}, []object{}))}, nil)
	clicking(at(8), kindPlugin)(p)
	p.valueOf("G", "long")
	same(t, "the name that comes along", p.inWork("b.pluginText"), text(t, long[:55]+"\n{value}"))
	clicking(popupNext)(p)
	p.retype(valueName, "Tank")
	p.setFocus(valueAfter)
	p.js(`document.execCommand("insertText", false, "`+strings.Repeat("x", 80)+`")`, nil)
	var most int
	p.js(`testCtx.button().pluginText.length`, &most)
	same(t, "the longest text", most, 64)
}

func TestNoMoreLettersFit(t *testing.T) {
	const (
		twoFields = valueTooLong
		oneField  = textTooLong
		saysFull  = ".bwords > [role=status]"
	)
	long := strings.Repeat("Long name ", 5) + "123456"
	each(t, map[string]struct{ says, field, more, line string }{
		"a text after a long name": {long + "\n{value}", valueAfter, "m", twoFields},
		"a longer name":            {long + "\n{value}", valueName, "m", twoFields},
		"a text that is pasted":    {"Speed\n{value}", valueAfter, strings.Repeat("x", 80), twoFields},
		"one letter more":          {"Speed\n{value}", valueAfter, "m", ""},
		"the text as a whole":      {"{value} of {value} " + strings.Repeat("x", 45), valueWhole, "m", oneField},
	}, func(t *testing.T, c struct{ says, field, more, line string }) {
		p := onThePad(t, screen{}, aValue("sc", "speed", c.says))
		p.js(`testAnswers["plugins.values"].values.speed = { picture: true }, 0`, nil)
		clicking(at(0), changeShows, lookStep)(p)
		same(t, "the line at first", p.say(saysFull), "")
		p.setFocus(c.field)
		p.press("End", 0)
		p.do("Input.insertText", object{"text": c.more})
		p.forward(time.Second)
		same(t, "the line after more letters", p.say(saysFull), c.line)
		if c.line == "" {
			return
		}
		p.press("Backspace", 0)
		p.setFocus(lookStep)
		p.forward(time.Second)
		if c.field == valueAfter && strings.HasPrefix(c.says, long) {
			same(t, "the line as long as nothing is shorter", p.say(saysFull), c.line)
			p.retype(valueName, "Speed")
		}
		same(t, "the line after it is shorter", p.say(saysFull), "")
	})
}

func TestWholeTextOfAValue(t *testing.T) {
	const hint = "{value} is replaced by the plugin's value."
	p := onThePad(t, screen{}, aValue("sc", "hydrogen_fuel", "{value} of {value}"))
	clicking(at(0), changeShows, lookStep)(p)
	p.focus("in step 2", "pop:whole")
	same(t, "the fields", p.say(".bwords"), "Text with the plugin's value / "+hint)
	same(t, "the hint for a screen reader", p.attribute(valueWhole, "aria-describedby") != "", true)
	same(t, "the text", p.value(valueWhole), "{value} of {value}")
	p.retype(valueWhole, "{value} or {value}")
	p.fromNow()
	clicking(popupSave)(p)
	p.savedButton(0, object{"pluginText": "{value} or {value}"})

	p = onThePad(t, screen{}, aValue("sc", "hydrogen_fuel", "Fuel\nleft {value}"))
	clicking(at(0), changeShows, lookStep)(p)
	same(t, "a text on two lines", p.value(valueWhole), "Fuel\nleft {value}")
	p.fromNow()
	clicking(popupSave)(p)
	p.savedButton(0, object{"pluginText": "Fuel\nleft {value}"})
}

func TestValueNow(t *testing.T) {
	p := onThePad(t, screen{}, aValue("sc", "speed", "Speed\n{value}"))
	clicking(at(0), changeShows)(p)
	same(t, "the value", p.field(valueField), "Speed / 141 m/s")
	p.js(`testAnswers["plugins.values"].values.speed.text = "9 m/s"`, nil)
	p.fromNow()
	p.forward(time.Second + ms(10))
	same(t, "another value", p.field(valueField), "Speed / 9 m/s")
	same(t, "the preview is drawn again", p.drawnLarge(), 1)
	p.focus("after another value", "pop:value")
	p.fromNow()
	p.forward(3 * time.Second)
	same(t, "the calls in three seconds", len(p.askedFor("values")), 3)
	same(t, "the preview of the same value", p.asked("renderButton"), []string{})
	clicking(lookStep)(p)
	p.js(`testAnswers["plugins.values"].values.speed.text = "8 m/s"`, nil)
	p.fromNow()
	p.forward(time.Second + ms(10))
	same(t, "the preview in step 2", p.drawnLarge(), 1)
	p.next("plugins", object{"error": "plugins: The connection is gone."})
	p.forward(time.Second)
	same(t, "the foot when the values can't be read", p.footSays(), "Could not read the values of SC Link (unofficial). The connection is gone.")
	p.forward(time.Second)
	same(t, "the foot after that", p.footSays(), "")
	clicking(popupCancel)(p)
	p.fromNow()
	p.forward(5 * time.Second)
	same(t, "the calls after it closed, for the page", len(p.askedFor("values")), 5)
}

func TestValueOfAPluginThatIsOff(t *testing.T) {
	const off = "SC Link (unofficial) isn't running. Turn it on in Settings, under Plugins."
	unread := switchedOff(aPlugin("sc", "SC Link (unofficial)", []object{}, []object{}))
	each(t, map[string]struct {
		plugins      []object
		value        object
		field, notes string
	}{
		"off":                       {[]object{switchedOff(thePlugin())}, aValue("sc", "speed", "Speed\n{value}"), "Speed", off},
		"off since the start":       {[]object{unread}, aValue("sc", "speed", "Speed\n{value}"), "speed", off},
		"stopped":                   {[]object{with(thePlugin(), "status", "Stopped")}, aValue("sc", "speed", "Speed\n{value}"), "Speed", "SC Link (unofficial) isn't running. See why in Settings, under Plugins."},
		"off, as its files changed": {[]object{turnedOff(thePlugin(), "changed", "v2")}, aValue("sc", "speed", "Speed\n{value}"), "Speed", "SC Link (unofficial)" + changedSays},
		"off, as it was seen":       {[]object{turnedOff(unread, "changed", "")}, aValue("sc", "speed", "Speed\n{value}"), "speed", "SC Link (unofficial)" + changedSays},
		"off, as it asks again":     {[]object{turnedOff(thePlugin(), "asks", "v2")}, aValue("sc", "speed", "Speed\n{value}"), "Speed", "SC Link (unofficial)" + asksSays},
		"gone":                      {[]object{smallPlugin()}, aValue("sc", "speed", "Speed\n{value}"), "speed", `Commander can't find the plugin "sc". Put its folder back, or choose another value.`},
		"the value is not there":    {[]object{thePlugin()}, aValue("sc", "warp", "Warp\n{value}"), "warp", "SC Link (unofficial) doesn't offer this value. Choose another one."},
		"no plugins at all":         {[]object{}, aValue("sc", "speed", "{value}"), "speed", `Commander can't find the plugin "sc". Put its folder back, or choose another value.`},
		"nothing is wrong with it":  {[]object{thePlugin()}, aValue("sc", "speed", "{value}"), "Speed / 141 m/s", ""},
	}, func(t *testing.T, c struct {
		plugins      []object
		value        object
		field, notes string
	}) {
		more := with(c.value, "steps", []object{{"plugin": "sc", "action": "warp"}})
		p := onThePad(t, screen{setup: withPlugins(c.plugins...)}, more)
		clicking(at(0), changeShows)(p)
		same(t, "the kinds", p.tiles(), "Text, Plugin now, Picture")
		same(t, "the field", p.field(valueField), c.field)
		same(t, "the note", strings.Join(p.namesIn(".bvalue .note"), " / "), c.notes)
		p.fromNow()
		clicking(popupSave)(p)
		p.popupOpen("after Save", false)
		p.savedButton(0, more)
	})
}

func (p *page) pluginsBecome(plugins ...object) {
	p.t.Helper()
	p.js(`testCtx.plugins = (function (list) { return function () { return list; }; }(`+text(p.t, plugins)+`)), 0`, nil)
	p.forward(time.Second + ms(10))
}

func TestPluginChangesWhileThePopupIsOpen(t *testing.T) {
	fewer := with(thePlugin(), "values", offered("# Flight\nHeading|247°", false))
	p := onThePad(t, screen{}, aValue("sc", "speed", "Speed\n{value}"))
	clicking(at(0), changeShows)(p)
	p.setFocus(valueField)
	p.pluginsBecome(fewer)
	same(t, "a value that is gone keeps its name", p.field(valueField), "Speed")
	same(t, "the note", p.namesIn(".bvalue .note"), []string{"SC Link (unofficial) doesn't offer this value. Choose another one.", ownStepStays})
	p.focus("after the change", "pop:value")
	clicking(valueField)(p)
	same(t, "what the menu offers", p.offers()[0], "Flight | 6")
	p.fromNow()
	p.press("Escape", 0)
	p.pluginsBecome(switchedOff(thePlugin()))
	same(t, "the note of a plugin that went off", p.namesIn(".bvalue .note"), []string{"SC Link (unofficial) isn't running. Turn it on in Settings, under Plugins.", ownStepStays})
	same(t, "the preview is drawn again", p.drawnLarge(), 1)
	p.pluginsBecome(thePlugin())
	same(t, "the note when it runs again", p.namesIn(".bvalue .note"), []string{ownStepStays})
	same(t, "the field when it runs again", p.field(valueField), "Speed / 141 m/s")
	p.fromNow()
	clicking(popupSave)(p)
	p.savedButton(0, object{"pluginValue": "speed", "pluginText": "Speed\n{value}"})
}

func TestActionInItsRow(t *testing.T) {
	each(t, bothDevices, func(t *testing.T, c onDevice) {
		action, does := ofStep("action", 0), ofStep("choice", 0)
		p := open(t, screen{width: 1150, height: 950, setup: withPlugins(thePlugin())})
		p.js(keepWork, nil)
		p.next("deviceProfile", aProfile("a1", aButton(0, "Lights", object{"steps": []object{{"plugin": "sc", "action": "ship_lights_off"}}})))
		if c.page == "kb7" {
			p.wake()
		}
		p.visitTab(c.page, c.tab)
		clicking(at(0), changeDoes)(p)
		same(t, "the step", p.stepRows(), []string{"Plugin action | Action, Option | remove"})
		p.focus("at the start", "pop:action:0")
		same(t, "the action", p.field(action), "Ship lights")
		var choices []string
		p.js("Array.from(document.querySelector("+text(t, does)+").options).map(function (n) { return n.textContent; })", &choices)
		same(t, "its choices", choices, []string{"Toggle", "On", "Off"})
		same(t, "the choice", p.value(does), "ship_lights_off")
		p.setFocus(does)
		p.press("ArrowUp", 0)
		same(t, "after another choice", p.inWork("b.steps[0].action"), `"ship_lights_on"`)
		p.focus("after another choice", "pop:choice:0")
		clicking(action)(p)
		p.focus("in the menu", "pop:search")
		same(t, "Commander's own steps stay out", p.visible(addable("keys")), false)
		clicking(scGroup("Ship"))(p)
		same(t, "the chosen line", p.offers()[0], "Ship lights | Toggle, On, Off chosen now")
		p.press("Escape", 0)
		p.press("Escape", 0)
		p.focus("after Escape", "pop:action:0")
		p.press("ArrowDown", 0)
		p.searchFor("ask to land")
		p.press("Enter", 0)
		p.focus("after another action", "pop:action:0")
		same(t, "a line without choices", p.stepRows(), []string{"Plugin action | Action | remove"})
		same(t, "the action after that", p.field(action), "Ask to land")
		clicking(action, scGroup("Ship"), scLine("ship_lights_toggle"))(p)
		p.setFocus(does)
		p.press("End", 0)
		p.fromNow()
		clicking(popupSave)(p)
		p.savedButton(0, object{"title": "Lights", "symbol": "", "steps": []object{{"plugin": "sc", "action": "ship_lights_off"}}})
	})
}

func TestActionOfAPluginThatIsOff(t *testing.T) {
	const gone = `Commander can't find the plugin "gone". Put its folder back, or choose another action.`
	steps := []object{{"plugin": "sc", "action": "ship_lights_off"}, {"plugin": "gone", "action": "horn"}, {"plugin": "music", "action": "shuffle"}}
	p := onThePad(t, screen{setup: withPlugins(switchedOff(thePlugin()), smallPlugin())}, object{"steps": steps})
	clicking(at(0), changeDoes)(p)
	same(t, "the actions", []string{p.field(ofStep("action", 0)), p.field(ofStep("action", 1)), p.field(ofStep("action", 2))}, []string{"Ship lights", "horn", "shuffle"})
	same(t, "the notes", p.namesIn(".bsteprow .note"), []string{"SC Link (unofficial) isn't running. Turn it on in Settings, under Plugins.", gone, "Music doesn't offer this action. Choose another one."})
	p.pluginsBecome(turnedOff(thePlugin(), "changed", "v2"), smallPlugin())
	same(t, "the note once its files changed", p.namesIn(".bsteprow .note")[0], "SC Link (unofficial) is off because its files changed. If you trust the new files, turn it on again in Settings, under Plugins.")
	p.pluginsBecome(turnedOff(thePlugin(), "asks", "v2"), smallPlugin())
	same(t, "the note when it asks again", p.namesIn(".bsteprow .note")[0], "SC Link (unofficial) is off because Commander needs your permission to run it. If you trust it, turn it on again in Settings, under Plugins.")
	p.pluginsBecome(thePlugin(), smallPlugin())
	same(t, "the notes when it runs", len(p.namesIn(".bsteprow .note")), 2)
	p.fromNow()
	clicking(popupSave)(p)
	p.savedButton(0, object{"steps": steps})
}

func TestFirstActionBringsItsIcon(t *testing.T) {
	const with = `[b.title, b.symbol, b.titleX]`
	p := onThePad(t, screen{}, nil)
	clicking(at(8), popupNext, popupNext)(p)
	p.fromNow()
	clicking(scGroup("Ship"), scLine("ship_lights_toggle"))(p)
	same(t, "the call", p.asked("importPicture"), []string{`importPicture {"plugin":"sc","id":"ship_lights_toggle","kind":"symbol"}`})
	same(t, "with an icon", p.inWork(with), `["Ship lights","media/symbols/sc-ship_lights_toggle.png",null]`)
	clicking(addStep, scGroup("Flight"), scLine("autoland"))(p)
	same(t, "after another step", p.inWork(with), `["Ship lights","media/symbols/sc-ship_lights_toggle.png",null]`)
	p.setFocus(ofStep("action", 0))
	p.forward(0)
	clicking(ofStep("remove", 0))(p)
	same(t, "when the first step is gone", p.inWork(with), `["Autoland","",0.5]`)
	clicking(ofStep("action", 0), scGroup("Ship"), scLine("ask_to_land"))(p)
	same(t, "with another action", p.inWork(with), `["Ask to land","media/symbols/sc-ask_to_land.png",null]`)
	clicking(popupBack, icon("mic"), popupNext, ofStep("remove", 0))(p)
	same(t, "an icon the user chose", p.inWork(with), `["","media/symbols/mic.png",null]`)
	clicking(popupCancel, at(8))(p)
	p.write(popupText, "Hello")
	clicking(popupNext, popupNext, scGroup("Ship"), scLine("ship_lights_toggle"))(p)
	same(t, "a button with a text", p.inWork(with), `["Hello","media/symbols/sc-ship_lights_toggle.png",null]`)
}

func TestPluginFieldsForAScreenReader(t *testing.T) {
	p := onThePad(t, screen{}, with(aValue("sc", "speed", "Speed\n{value}"), "steps", []object{{"plugin": "sc", "action": "ship_lights_off"}}))
	names := func() string {
		t.Helper()
		var tree struct {
			Nodes []struct {
				Role struct{ Value string }
				Name struct{ Value string }
			}
		}
		if err := p.pipe.call(p.session, "Accessibility.getFullAXTree", object{}, &tree); err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, n := range tree.Nodes {
			if strings.Contains("button combobox", n.Role.Value) && n.Role.Value != "" {
				out = append(out, n.Name.Value)
			}
		}
		return strings.Join(out, " | ")
	}
	clicking(at(0), changeShows)(p)
	if got := names(); !strings.Contains(got, "From the plugin Speed 141 m/s") {
		t.Errorf("the buttons are %s", got)
	}
	clicking(popupCancel, changeDoes)(p)
	if got := names(); !strings.Contains(got, "Action Ship lights") || !strings.Contains(got, "Option") {
		t.Errorf("the buttons are %s", got)
	}
}

func TestPluginFieldsInAContrastTheme(t *testing.T) {
	p := onThePad(t, screen{}, aValue("sc", "speed", "Speed\n{value}"))
	p.do("Emulation.setEmulatedMedia", object{"features": []object{{"name": "forced-colors", "value": "active"}, {"name": "prefers-reduced-motion", "value": "reduce"}}})
	clicking(at(0), changeShows)(p)
	var border string
	p.js(`getComputedStyle(document.querySelector('[data-key="pop:value"]')).borderTopStyle`, &border)
	same(t, "the border of the field", border, "solid")
	if *pictures != "" {
		p.picture(t, "plugin contrast theme")
	}
}

func TestLayoutOfPluginValues(t *testing.T) {
	alongside(t)
	long := strings.TrimSpace(strings.Repeat("Quantumspoolup ", 4))
	longOne := aPlugin("long", strings.TrimSpace(strings.Repeat("Plugin name ", 5)), []object{{"id": "a", "name": long, "group": "G"}}, offered("# G\n"+long+"|Toggle, "+long, true))
	type state struct {
		plugins []object
		button  object
		do      func(*page)
	}
	all := []object{thePlugin(), smallPlugin()}
	action := func(plugin, id string) object { return object{"steps": []object{{"plugin": plugin, "action": id}}} }
	speed := aValue("sc", "speed", "Speed\n{value}")
	cases := map[string]state{
		"value":           {all, speed, clicking(changeShows)},
		"value with keys": {all, with(aValue("sc", "ship_lights", "Ship lights\n{value}"), "steps", []object{}), func(p *page) { clicking(changeShows)(p); p.valueOf("Ship", "doors") }},
		"value off":       {[]object{switchedOff(thePlugin())}, speed, clicking(changeShows)},
		"value gone":      {[]object{smallPlugin()}, speed, clicking(changeShows)},
		"value long":      {[]object{longOne}, aValue("long", "a", "x\n{value}"), clicking(changeShows)},
		"looks":           {all, speed, clicking(changeShows, lookStep)},
		"looks no text":   {all, iconOnly(speedIcon), clicking(changeShows, lookStep)},
		"looks whole":     {all, aValue("sc", "speed", "{value} of {value}"), clicking(changeShows, lookStep)},
		"action":          {all, action("sc", "ship_lights_off"), clicking(changeDoes)},
		"action long":     {[]object{longOne}, action("long", idOf(long+" Toggle")), clicking(changeDoes)},
		"three actions":   {[]object{switchedOff(thePlugin())}, object{"steps": []object{{"plugin": "sc", "action": "ship_lights_off"}, {"plugin": "gone", "action": "horn"}, {"plugin": "sc", "action": "autoland"}}}, clicking(changeDoes)},
	}
	for name, c := range byName(cases) {
		for _, side := range []struct {
			theme string
			width int
		}{{"dark", 0}, {"light", 0}, {"dark", 480}} {
			t.Run(fmt.Sprint(name, " ", side.theme, " ", side.width), func(t *testing.T) {
				t.Parallel()
				setup := withPlugins(c.plugins...)
				if side.width > 0 {
					setup["settings"] = object{"sideWidth": side.width}
				}
				p := onThePad(t, screen{theme: side.theme, setup: setup}, c.button)
				clicking(at(0))(p)
				c.do(p)
				p.pointAway()
				p.contrastOf(name+" "+side.theme, ".bvalue *, .bwords *, .bdoes > .note, .bsteprow-set *")
				for _, size := range []struct{ width, height int }{{1150, 950}, {900, 600}} {
					p.resize(size.width, size.height)
					p.pointAway()
					p.layout(t, fmt.Sprintf("plugin fields %s %s %d %d", name, side.theme, side.width, size.width))
				}
			})
		}
	}
}
