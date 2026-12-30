// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"testing"
	"time"
)

func init() {
	comparedTests = append(comparedTests, TestAnswerShowsBeforeTheNextState, TestAnswerAboutADeviceUpdateAfterANewerState)
}

type answerCase struct {
	s    screen
	do   func(*page)
	call string
	more object
	see  func(*testing.T, *page)
}

func TestAnswerShowsBeforeTheNextState(t *testing.T) {
	const brightness = `[data-key="motherboard:brightness"]`
	pressed := func(what, key string) func(*testing.T, *page) {
		return func(t *testing.T, p *page) {
			p.bar("after "+what, "")
			same(t, what, p.attribute(keyed(key), "aria-pressed"), "true")
		}
	}
	isOff := func(key string) func(*testing.T, *page) {
		return func(t *testing.T, p *page) { same(t, "the switch", p.state(keyed(key)), "false") }
	}
	inSettings := func(tab string, keys ...string) func(*page) {
		return func(p *page) {
			p.visitTab("settings", "Settings:"+tab)
			for _, key := range keys {
				p.click(keyed(key))
			}
		}
	}
	each(t, map[string]answerCase{
		"a device switched off": {call: "setDevice", do: inSettings("devices", "device:displaypad"), see: isOff("device:displaypad")},
		"a device that isn't switched, with the others as they are now": {
			call: "setDevice", do: inSettings("devices", "device:displaypad"),
			more: object{"ok": false, "error": "The drive is full.", "modules": []object{{"id": "displaypad", "on": true}, {"id": "g703", "on": false}}},
			see: func(t *testing.T, p *page) {
				same(t, "the switch", p.state(keyed("device:displaypad")), "true")
				isOff("device:g703")(t, p)
				same(t, "the errors", p.seen().Errors, []string{"The drive is full."})
			},
		},
		"a plugin turned off": {s: screen{setup: getSetup(true)}, call: "setPlugin", do: inSettings("plugins", "plugin:sc"), see: isOff("plugin:sc")},
		"plugins found on a visit": {
			call: "plugins", more: object{"plugins": []object{switchedOff(aPlugin("lamp", "Desk lamp", []object{}, []object{}))}},
			do: inSettings("plugins"), see: isOff("plugin:lamp"),
		},
		"a new name": {
			call: "renameDevice",
			do: func(p *page) {
				p.visitTab("g703", "")
				p.click(keyed("rename:g703"))
				p.do("Input.insertText", object{"text": "my mouse"})
				p.press("Enter", 0)
			},
			see: func(t *testing.T, p *page) { same(t, "the heading", p.say("h1"), "my mouse") },
		},
		"an update for the KB7": {
			call: "checkDeviceUpdate", more: object{"date": "November 26, 2026", "changes": []string{"One."}},
			do: func(p *page) {
				p.visitTab("updates", "")
				p.click(keyed("checkDeviceUpdate"))
			},
			see: func(t *testing.T, p *page) { same(t, "the offer", p.visible(".device-offer"), true) },
		},
		"the places on the KB7": {
			call: "saveProfilePlaces",
			do: func(p *page) {
				p.setFocus(chip(3))
				p.press("ArrowRight", withAlt)
				p.click(saveButton)
			},
			see: func(t *testing.T, p *page) {
				p.bar("after the save", "")
				p.row7("after the save", "1 Desktop, 2 Space Trader now shown, 3 +, 4 Deep Dive, 5 +")
			},
		},
		"the lighting of the motherboard": {
			call: "saveMotherboard",
			do: func(p *page) {
				p.visitTab("motherboard", "")
				p.setFocus(brightness)
				p.press("Home", 0)
				p.click(saveButton)
			},
			see: func(t *testing.T, p *page) {
				p.bar("after the save", "")
				same(t, "the brightness", p.value(brightness), p.attribute(brightness, "min"))
			},
		},
		"the lighting of the Everest": {
			s: screen{setup: everestSetup(nil)}, call: "saveEverest",
			do: func(p *page) {
				p.visitTab("everest", "")
				p.click(keyed("everest:effect:yeti"))
				p.click(saveButton)
			},
			see: pressed("the effect", "everest:effect:yeti"),
		},
		"the media dock": {
			s: screen{setup: everestSetup(nil)}, call: "saveEverestDock",
			do: func(p *page) {
				p.visitTab("everest", "everest:dock")
				p.click(keyed("everest:clock:analog"))
				p.click(saveButton)
			},
			see: pressed("the clock", "everest:clock:analog"),
		},
	}, func(t *testing.T, c answerCase) {
		p := open(t, c.s)
		plan := object{"wait": true}
		if c.more != nil {
			plan["change"] = c.more
		}
		p.next(c.call, plan)
		c.do(p)
		p.forward(time.Second)
		p.release(c.call, 1)
		c.see(t, p)
	})
}

func TestAnswerAboutADeviceUpdateAfterANewerState(t *testing.T) {
	p := open(t, screen{})
	p.visitTab("updates", "")
	p.next("checkDeviceUpdate", object{"wait": true})
	p.click(keyed("checkDeviceUpdate"))
	p.js(`standIn.deviceUpdate({ firmware: "1.41", date: "November 26, 2026", changes: ["One."] })`, nil)
	p.forward(0)
	same(t, "the offer of the newer state", p.visible(".device-offer"), true)
	p.release("checkDeviceUpdate", 1)
	same(t, "the offer after the older answer", p.visible(".device-offer"), true)
}
