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
		TestListOfWhatThePluginOffers, TestOneChoiceFillsTheButton, TestToggleAllCountsAsToggle, TestSetWithoutToggle, TestChoicesByKeyboard, TestAnotherChoiceTakesItsPlace,
		TestSavedLookMakesRoom, TestOwnStepsStay, TestOneListKeepsTheHold, TestOneListOnTheKB7, TestSavedButtonOfAnAction, TestActionWithoutAValueAndBack, TestIconOfTheFirstAction,
		TestSavedButtonKeepsItsIcon, TestLayoutOfTheOneList,
	)
}

const (
	doesNothing  = "Pressing this button does nothing."
	ownStepStays = "Pressing this button still runs your own step. You can change it under What this button does."
	ownStepsStay = "Pressing this button still runs your own steps. You can change them under What this button does."
	onlyText     = `[data-key="pop:only-text"]`
	whole        = `[b.title, b.plugin, b.pluginValue, b.symbol, b.steps.map(function (s) { return s.action || JSON.stringify(s); }).join("+"), b.confirmMs]`
)

func choiceOf(id string) string { return keyed("pop:choice:" + id) }

func (p *page) pressSays() string {
	p.t.Helper()
	return strings.Join(p.namesIn(".bvalue > .note"), " / ")
}

func fleetPlugin() object {
	values := append(offered(`
# Ship *
Landing gear|Deployed, Retracted
Doors|Open, Closed
Hull name|Prospector
# Modes
Operator mode|Flight, Mining
# Health
Heart rate|61 BPM
`, false), object{"id": "siren", "name": "Siren", "group": "Ship"})
	actions := append(offered(`
# Ship *
Landing gear|Toggle, Deploy, Retract
Doors|Open all, Close all, Toggle all
# Emotes
Wave
# Modes
Operator mode|Flight, Mining, Next
Salvage head|Left, Right
# Danger zone
Eject
`, true), object{"id": "siren_quiet", "name": "Siren: quiet", "group": "Ship", "set": "Siren", "choice": "Quiet"},
		object{"id": "siren_blast", "name": "Siren: blast", "group": "Ship", "set": "Siren", "choice": "Blast", "confirm": true})
	return aPlugin("sc", "Fleet", values, actions)
}

func fleet(t *testing.T, more object) *page {
	t.Helper()
	return onThePad(t, screen{setup: withPlugins(fleetPlugin())}, more)
}

func TestListOfWhatThePluginOffers(t *testing.T) {
	const seen, pressed = "What you'd see now", "When you press it"
	p := fleet(t, nil)
	clicking(at(8), kindPlugin)(p)
	same(t, "the groups, those with values first", p.offers(), []string{"Ship | 4", "Modes | 2", "Health | 1", "Emotes | 1", "Danger zone | 1"})
	for _, c := range []struct {
		group, heads string
		lines        []string
	}{
		{"Ship", "Ship | " + seen + " | " + pressed, []string{"Landing gear | Example: Deployed, Retracted | Toggle now", "Doors | Example: Open, Closed | Toggle all", "Hull name | Example: Prospector", "Siren | Nothing right now | You choose"}},
		{"Modes", "Modes | " + seen + " | " + pressed, []string{"Operator mode | Example: Flight, Mining | You choose now", "Salvage head | You choose"}},
		{"Health", "Health | " + seen, []string{"Heart rate | Example: 61 BPM now"}},
		{"Emotes", "Emotes | " + pressed, []string{"Wave | Runs right away now"}},
		{"Danger zone", "Danger zone | " + pressed, []string{"Eject | Runs after you hold the button now"}},
	} {
		clicking(scGroup(c.group))(p)
		same(t, "the headings of "+c.group, p.heads(), c.heads)
		same(t, "the lines of "+c.group, p.offers(), c.lines)
		clicking(menuAll)(p)
	}
	p.searchFor("gear retract")
	same(t, "a choice that was found", p.offers(), []string{"Landing gear | Example: Deployed, Retracted | Retract now"})
	p.press("Enter", 0)
	p.forward(time.Second)
	same(t, "the choice that was found, on the button", p.inWork(whole), `["","sc","landing_gear","media/symbols/sc-landing_gear.png","landing_gear_retract",0]`)
}

func TestOneChoiceFillsTheButton(t *testing.T) {
	each(t, map[string]struct{ group, id, button, field, says string }{
		"a value and its action": {"Ship", "landing_gear", `["","sc","landing_gear","media/symbols/sc-landing_gear.png","landing_gear_toggle",0]`, "Landing gear", "Pressing this button runs Landing gear: toggle."},
		"a value alone":          {"Health", "heart_rate", `["","sc","heart_rate","","",0]`, "Heart rate", doesNothing},
		"an action alone":        {"Emotes", "wave", `["Wave","","","","wave",0]`, "Wave", "Pressing this button runs Wave."},
		"a dangerous action":     {"Danger zone", "eject", `["Eject","","","","eject",1500]`, "Eject", "Holding this button for 1.5 s runs Eject."},
	}, func(t *testing.T, c struct{ group, id, button, field, says string }) {
		p := fleet(t, nil)
		clicking(at(8), kindPlugin, scGroup(c.group), scLine(c.id))(p)
		same(t, "the button", p.inWork(whole), c.button)
		same(t, "the kinds", p.tiles(), "Text, Plugin now, Picture")
		same(t, "the field", p.say(".bvalue"), "From the plugin / "+c.field+" / "+c.says)
		p.focus("after the choice", "pop:value")
		clicking(valueField)(p)
		same(t, "the chosen group", strings.HasPrefix(p.offerWith(" chosen"), c.group+" | "), true)
		clicking(scGroup(c.group))(p)
		same(t, "the chosen line", strings.HasPrefix(p.offerWith(" chosen"), c.field+" | "), true)
		p.press("Escape", 0)
		p.press("Escape", 0)
		clicking(popupNext, popupNext)(p)
		if c.id == "heart_rate" {
			clicking(addable("wait"))(p)
		}
		p.fromNow()
		clicking(popupSave)(p)
		p.popupOpen("after Save", false)
		same(t, "the saves", p.savesAsked(), "saveDeviceProfile")
	})
}

func (p *page) offerWith(mark string) string {
	p.t.Helper()
	for _, one := range p.offers() {
		if strings.Contains(one, mark) {
			return strings.TrimSuffix(one, " now")
		}
	}
	return ""
}

func TestToggleAllCountsAsToggle(t *testing.T) {
	p := fleet(t, nil)
	clicking(at(8), kindPlugin, scGroup("Ship"), scLine("doors"))(p)
	same(t, "the button", p.inWork(whole), `["","sc","doors","media/symbols/sc-doors.png","doors_toggle_all",0]`)
	same(t, "the line under the field", p.pressSays(), "Pressing this button runs Doors: toggle all.")
}

func TestSetWithoutToggle(t *testing.T) {
	const ask = "Choose what happens when you press the button."
	p := fleet(t, nil)
	clicking(at(8), kindPlugin, scGroup("Modes"), scLine("operator_mode"))(p)
	same(t, "the choices", p.offers(), []string{"Flight now", "Mining", "Next", "Nothing"})
	same(t, "the line above them", p.namesIn(".bfind .note"), []string{ask})
	same(t, "the headings", p.heads(), "Operator mode | Modes")
	p.focus("at the choices", "pop:search")
	same(t, "the button before a choice", p.inWork(whole), `["","","","","",0]`)
	same(t, "the foot before a choice", p.foot(), "Cancel, Next blue")
	clicking(choiceOf("operator_mode_mining"))(p)
	same(t, "the button", p.inWork(whole), `["","sc","operator_mode","","operator_mode_mining",0]`)
	same(t, "the line under the field", p.pressSays(), "Pressing this button runs Operator mode: mining.")

	clicking(valueField, scGroup("Modes"), scLine("operator_mode"))(p)
	same(t, "the choice that is on it", p.offers()[1], "Mining chosen now")
	clicking(choiceOf(""))(p)
	same(t, "the button after Nothing", p.inWork(whole), `["","sc","operator_mode","","",0]`)
	same(t, "the line after Nothing", p.pressSays(), doesNothing)

	clicking(valueField, scGroup("Modes"), scLine("salvage_head_left"))(p)
	same(t, "the choices of something that shows nothing", p.offers(), []string{"Left now", "Right"})
	clicking(choiceOf("salvage_head_right"))(p)
	same(t, "the button of something that shows nothing", p.inWork(whole), `["Salvage head\nRight","","","","salvage_head_right",0]`)

	clicking(valueField, scGroup("Ship"), scLine("siren"))(p)
	var signs []string
	p.js(`Array.from(document.querySelectorAll(".bfind [role=option]")).filter(function (n) { return n.querySelector("svg.bfind-warning"); }).map(function (n) { return n.textContent; })`, &signs)
	same(t, "the choices with a triangle", signs, []string{"Blast"})
	clicking(choiceOf("siren_blast"))(p)
	same(t, "the button of a dangerous choice", p.inWork(whole), `["","sc","siren","","siren_blast",1500]`)
	same(t, "the line of a dangerous choice", p.pressSays(), "Holding this button for 1.5 s runs Siren: blast.")
}

func TestChoicesByKeyboard(t *testing.T) {
	p := fleet(t, nil)
	clicking(at(8), kindPlugin)(p)
	p.searchFor("operator mode")
	p.press("Enter", 0)
	same(t, "the choices after Enter", p.offers()[0], "Flight now")
	same(t, "the search after Enter", p.value(menuSearch), "")
	for _, c := range []struct{ key, want string }{{"ArrowDown", "Mining"}, {"ArrowRight", "Nothing"}, {"ArrowLeft", "Mining"}, {"ArrowUp", "Flight"}, {"ArrowUp", "Nothing"}} {
		p.press(c.key, 0)
		same(t, "after "+c.key, p.offerNow(), c.want)
	}
	p.press("Backspace", 0)
	same(t, "after Backspace", p.offerNow(), "Modes | 2")
	p.press("Enter", 0)
	p.press("Enter", 0)
	p.press("Escape", 0)
	same(t, "after Escape", p.offerNow(), "Modes | 2")
	p.press("Enter", 0)
	p.press("Enter", 0)
	p.press("ArrowDown", 0)
	p.press("Enter", 0)
	p.forward(time.Second)
	same(t, "the steps", p.inWork("b.steps"), `[{"plugin":"sc","action":"operator_mode_mining"}]`)
	p.focus("after the choice", "pop:value")
}

func TestAnotherChoiceTakesItsPlace(t *testing.T) {
	alongside(t)
	pick := func(group, id string) func(*page) {
		return func(p *page) {
			if !p.visible(menuSearch) {
				clicking(valueField)(p)
			}
			clicking(scGroup(group), scLine(id))(p)
		}
	}
	t.Run("what came from the plugin", func(t *testing.T) {
		p := fleet(t, nil)
		clicking(at(8), kindPlugin)(p)
		pick("Ship", "landing_gear")(p)
		pick("Danger zone", "eject")(p)
		same(t, "an action after a value", p.inWork(whole), `["Eject","","","","eject",1500]`)
		pick("Emotes", "wave")(p)
		same(t, "a harmless one after a dangerous one", p.inWork(whole), `["Wave","","","","wave",0]`)
		pick("Ship", "doors")(p)
		same(t, "a value after an action", p.inWork(whole), `["","sc","doors","media/symbols/sc-doors.png","doors_toggle_all",0]`)
		pick("Health", "heart_rate")(p)
		same(t, "a value that does nothing", p.inWork(whole), `["","sc","heart_rate","","",0]`)
	})
	t.Run("what the user typed and picked", func(t *testing.T) {
		p := fleet(t, nil)
		clicking(at(8), kindPlugin)(p)
		pick("Emotes", "wave")(p)
		clicking(popupNext)(p)
		p.focus("in step 2", "pop:only-text")
		same(t, "the label of the text", p.say(".bwords"), "Text on the button")
		p.retype(onlyText, "Hi")
		clicking(icon("mic"), popupBack)(p)
		pick("Danger zone", "eject")(p)
		same(t, "after another action", p.inWork(whole), `["Hi","","","media/symbols/mic.png","eject",1500]`)
	})
	t.Run("the choice that is on it stays", func(t *testing.T) {
		p := fleet(t, with(aValue("sc", "landing_gear", "Landing gear\n{value}"), "steps", []object{{"plugin": "sc", "action": "landing_gear_deploy"}}))
		clicking(at(0), changeShows)(p)
		pick("Ship", "landing_gear")(p)
		same(t, "the step", p.inWork("b.steps"), `[{"plugin":"sc","action":"landing_gear_deploy"}]`)
	})
}

func TestSavedLookMakesRoom(t *testing.T) {
	alongside(t)
	t.Run("for a value", func(t *testing.T) {
		p := fleet(t, with(with(runsAction("wave"), "symbol", "media/symbols/folder.png"), "title", "Files"))
		clicking(at(0), changeShows)(p)
		before := p.inWork("b")
		clicking(valueField, scGroup("Ship"), scLine("landing_gear"))(p)
		same(t, "the button", p.inWork(`[b.pluginText, b.symbol, b.steps]`), `["Landing gear\n{value}","media/symbols/sc-landing_gear.png",[{"plugin":"sc","action":"landing_gear_toggle"}]]`)
		clicking(kindText)(p)
		same(t, "back to Text, the button is as it was", p.inWork("b"), before)
	})
	t.Run("for an action", func(t *testing.T) {
		p := fleet(t, with(with(aValue("sc", "landing_gear", "Landing gear\n{value}"), "symbol", "media/symbols/sc-landing_gear.png"), "steps", []object{{"plugin": "sc", "action": "landing_gear_toggle"}}))
		clicking(at(0), changeShows, valueField, scGroup("Danger zone"), scLine("eject"))(p)
		same(t, "the button", p.inWork(whole), `["Eject","","","","eject",1500]`)
	})
}

func TestOwnStepsStay(t *testing.T) {
	each(t, map[string]struct {
		steps []object
		more  object
		says  string
	}{
		"keys":             {[]object{pressing("A")}, nil, ownStepStays},
		"a program":        {[]object{{"run": "chat.exe", "args": []string{}}}, nil, ownStepStays},
		"several steps":    {[]object{{"plugin": "sc", "action": "wave"}, waiting(100)}, nil, ownStepsStay},
		"several actions":  {[]object{{"plugin": "sc", "action": "wave"}, {"plugin": "sc", "action": "wave"}}, nil, ownStepsStay},
		"a hold on a key":  {[]object{pressing("A")}, object{"confirmMs": 2500}, ownStepStays},
		"with a dangerous": {[]object{{"plugin": "sc", "action": "eject"}, waiting(100)}, object{"confirmMs": 1500}, ownStepsStay},
	}, func(t *testing.T, c struct {
		steps []object
		more  object
		says  string
	}) {
		p := fleet(t, with(c.more, "steps", c.steps))
		clicking(at(0), changeShows)(p)
		before := p.inWork("[b.steps, b.confirmMs, b.hold]")
		clicking(kindPlugin, scGroup("Ship"), scLine("landing_gear"))(p)
		same(t, "the steps", p.inWork("[b.steps, b.confirmMs, b.hold]"), before)
		same(t, "the value", p.inWork("b.pluginValue"), `"landing_gear"`)
		same(t, "the line under the field", p.pressSays(), c.says)
		clicking(valueField, scGroup("Emotes"), scLine("wave"))(p)
		same(t, "the steps with an action", p.inWork("[b.steps, b.confirmMs, b.hold]"), before)
		same(t, "the text with an action", p.inWork("[b.title, b.pluginValue]"), `["Wave",""]`)
		same(t, "the field with an action", p.field(valueField), "Wave")
		same(t, "the line with an action", p.pressSays(), c.says)
	})
}

func TestOneListKeepsTheHold(t *testing.T) {
	each(t, bothDevices, func(t *testing.T, c onDevice) {
		p := onDanger(t, c, runsAction("eject"))
		clicking(at(0), changeShows)(p)
		same(t, "a saved button without a hold", p.pressSays(), "Holding this button for 1.5 s runs Eject.")

		p = onDanger(t, c, ejectAtOnce())
		clicking(at(0), changeShows)(p)
		same(t, "holding is off", p.pressSays(), "Pressing this button runs Eject.")
		clicking(valueField)(p)
		clicking(scGroup("Danger zone"), scLine("self_destruct"))(p)
		same(t, "another dangerous action", p.inWork("[b.steps[0].action, b.confirmMs, b.confirmOff || null]"), `["self_destruct",1500,null]`)
		clicking(valueField, scGroup("Danger zone"), scLine("eject"))(p)
		same(t, "the first one again", p.inWork("[b.steps[0].action, b.confirmMs, b.confirmOff || null]"), `["eject",1500,null]`)
		same(t, "the line under the field", p.pressSays(), "Holding this button for 1.5 s runs Eject.")
		p.fromNow()
		clicking(popupSave)(p)
		p.savedButton(0, object{"title": "Eject", "confirmMs": 1500, "confirmOff": nil})
		same(t, "the card", p.lines(secondCard), []string{"Plugin action: Eject", runsHeld})
	})
}

func TestOneListOnTheKB7(t *testing.T) {
	p := open(t, screen{width: 1150, height: 950, setup: withPlugins(fleetPlugin())})
	p.js(keepWork, nil)
	clicking(at(8))(p)
	same(t, "the kinds", p.tiles(), "Text now, Plugin, Picture")
	clicking(kindPlugin)(p)
	same(t, "the groups", p.offers(), []string{"Ship | 3", "Emotes | 1", "Modes | 2", "Danger zone | 1"})
	clicking(scGroup("Ship"))(p)
	same(t, "the headings", p.heads(), "Ship | When you press it")
	same(t, "the lines", p.offers(), []string{"Landing gear | Toggle now", "Doors | Toggle all", "Siren | You choose"})
	clicking(scLine("landing_gear_toggle"))(p)
	same(t, "the button", p.inWork(whole), `["Landing gear","","","media/symbols/sc-landing_gear_toggle.png","landing_gear_toggle",0]`)
	same(t, "the calls for values", p.askedFor("values"), []string{})
	clicking(popupNext, popupNext)(p)
	p.fromNow()
	clicking(popupSave)(p)
	p.savedButton(8, object{"title": "Landing gear", "plugin": "", "steps": []object{{"plugin": "sc", "action": "landing_gear_toggle"}}})

	p = open(t, screen{setup: withPlugins(aPlugin("a", "A", offered("Speed", false), []object{}))})
	clicking(at(8))(p)
	same(t, "the kinds when the plugins do nothing", p.tiles(), "Text now, Picture")
}

func TestSavedButtonOfAnAction(t *testing.T) {
	p := fleet(t, with(with(runsAction("doors_open_all"), "symbol", "media/symbols/mic.png"), "title", "Mine"))
	clicking(at(0), changeShows)(p)
	same(t, "the kinds", p.tiles(), "Text, Plugin now, Picture")
	same(t, "the field", p.field(valueField), "Doors")
	same(t, "the line under it", p.pressSays(), "Pressing this button runs Doors: open all.")
	p.fromNow()
	clicking(lookStep)(p)
	same(t, "the text", p.value(onlyText), "Mine")
	clicking(popupSave)(p)
	p.savedButton(0, object{"title": "Mine", "symbol": "media/symbols/mic.png", "steps": []object{{"plugin": "sc", "action": "doors_open_all"}}})
}

func TestActionWithoutAValueAndBack(t *testing.T) {
	p := fleet(t, nil)
	clicking(at(8), kindPlugin, scGroup("Emotes"), scLine("wave"))(p)
	before := p.inWork("b")
	clicking(kindText)(p)
	same(t, "the text", p.value(popupText), "Wave")
	same(t, "the button under Text", p.inWork("b"), before)
	p.retype(popupText, "Hi")
	clicking(kindPlugin)(p)
	p.focus("back at the plugin", "pop:value")
	same(t, "the field", p.field(valueField), "Wave")
	same(t, "the button", p.inWork(whole), `["Hi","","","","wave",0]`)
	clicking(popupNext, popupNext, ofStep("action", 0), scGroup("Danger zone"), scLine("eject"), popupBack, popupBack)(p)
	same(t, "the field after another action in step 3", p.field(valueField), "Eject")
	same(t, "the line after another action in step 3", p.pressSays(), "Holding this button for 1.5 s runs Eject.")
	clicking(popupNext, popupNext, ofStep("remove", 0), popupBack, popupBack)(p)
	same(t, "the line without a step", p.pressSays(), doesNothing)
}

func TestIconOfTheFirstAction(t *testing.T) {
	const look = `[b.title, b.symbol]`
	toStep3 := clicking(popupNext, popupNext)
	each(t, bothDevices, func(t *testing.T, c onDevice) {
		begin := func(words string) *page {
			t.Helper()
			p := open(t, screen{width: 1150, height: 950, setup: withPlugins(thePlugin())})
			p.js(keepWork, nil)
			p.visitTab(c.page, c.tab)
			clicking(at(c.free))(p)
			if words != "" {
				p.write(popupText, words)
			}
			return p
		}
		p := begin("Hello")
		toStep3(p)
		clicking(scGroup("Ship"), scLine("ship_lights_toggle"))(p)
		same(t, "after a text", p.inWork(look), `["Hello","media/symbols/sc-ship_lights_toggle.png"]`)
		clicking(ofStep("action", 0), scGroup("Ship"), scLine("doors_toggle"))(p)
		same(t, "after another action", p.inWork(look), `["Hello","media/symbols/sc-doors_toggle.png"]`)

		p = begin("Hello")
		toStep3(p)
		clicking(addable("wait"), addStep, scGroup("Ship"), scLine("ask_to_land"))(p)
		same(t, "after a text and another step", p.inWork(look), `["Hello","media/symbols/sc-ask_to_land.png"]`)

		p = begin("Hello")
		clicking(popupNext, icon("mic"), popupNext, scGroup("Ship"), scLine("ship_lights_toggle"))(p)
		same(t, "after an icon that was picked", p.inWork(look), `["Hello","media/symbols/mic.png"]`)

		p = begin("Hello")
		clicking(popupNext, icon("none"), popupNext, scGroup("Ship"), scLine("ship_lights_toggle"))(p)
		same(t, "after None was picked", p.inWork(look), `["Hello",""]`)
	})
	t.Run("after a value without an icon", func(t *testing.T) {
		p := onThePad(t, screen{setup: withPlugins(thePlugin())}, nil)
		clicking(at(8), kindPlugin)(p)
		p.valueOf("Quantum travel", "quantum_destination")
		toStep3(p)
		clicking(scGroup("Ship"), scLine("ask_to_land"))(p)
		same(t, "the icon", p.inWork("b.symbol"), `"media/symbols/sc-ask_to_land.png"`)
	})
	t.Run("after a value with an icon", func(t *testing.T) {
		p := onThePad(t, screen{setup: withPlugins(thePlugin())}, nil)
		clicking(at(8), kindPlugin)(p)
		p.valueOf("Flight", "speed")
		toStep3(p)
		clicking(scGroup("Ship"), scLine("ask_to_land"))(p)
		same(t, "the icon", p.inWork("b.symbol"), `"media/symbols/sc-speed.png"`)
	})
}

func TestSavedButtonKeepsItsIcon(t *testing.T) {
	each(t, map[string]object{"without a step": {"steps": []object{}, "state": ""}, "with a step": {"steps": []object{waiting(100)}}}, func(t *testing.T, more object) {
		p := onThePad(t, screen{setup: withPlugins(thePlugin())}, more)
		clicking(at(0), changeDoes)(p)
		if p.visible(addStep) {
			clicking(addStep)(p)
		}
		clicking(scGroup("Ship"), scLine("ship_lights_toggle"))(p)
		same(t, "the text and the icon", p.inWork(`[b.title, b.symbol]`), `["Lights",""]`)
	})
}

func TestLayoutOfTheOneList(t *testing.T) {
	alongside(t)
	long := strings.TrimSpace(strings.Repeat("Quantumspoolup ", 4))
	longOne := aPlugin("sc", strings.TrimSpace(strings.Repeat("Plugin name ", 5)), []object{{"id": "a", "name": long, "group": "G", "example": []string{long}}}, append(offered("# G\n"+long+"|Toggle "+long+", "+long, true), object{"id": "z", "name": "Eject " + long, "group": "G", "confirm": true}))
	cases := map[string]struct {
		plugin object
		do     func(*page)
	}{
		"groups":       {thePlugin(), clicking()},
		"three":        {thePlugin(), clicking(scGroup("Ship"))},
		"values":       {thePlugin(), clicking(scGroup("Health"))},
		"actions":      {thePlugin(), clicking(scGroup("Emotes"))},
		"danger":       {thePlugin(), clicking(scGroup("Danger zone"))},
		"search":       {fleetPlugin(), func(p *page) { p.searchFor("e"); p.forward(time.Second) }},
		"choices":      {fleetPlugin(), clicking(scGroup("Modes"), scLine("operator_mode"))},
		"chosen":       {fleetPlugin(), clicking(scGroup("Danger zone"), scLine("eject"))},
		"long":         {longOne, clicking(scGroup("G"))},
		"chosen looks": {fleetPlugin(), clicking(scGroup("Emotes"), scLine("wave"), popupNext)},
	}
	for name, c := range byName(cases) {
		for device, on := range byName(bothDevices) {
			if device == "KB7" && name == "values" || device == "KB7" && name == "choices" {
				continue
			}
			for _, theme := range themes {
				t.Run(strings.Join([]string{name, device, theme}, " "), func(t *testing.T) {
					t.Parallel()
					p := open(t, screen{theme: theme, width: 1150, height: 950, setup: withPlugins(c.plugin)})
					p.visitTab(on.page, on.tab)
					clicking(at(8), kindPlugin)(p)
					c.do(p)
					p.pointAway()
					p.contrastOf(name+" "+theme, ".bfind *, .bvalue *")
					for _, size := range []struct{ width, height int }{{1150, 950}, {900, 600}} {
						p.resize(size.width, size.height)
						p.layout(t, fmt.Sprintf("one list %s %s %s %d", name, device, theme, size.width))
					}
				})
			}
		}
	}
}
