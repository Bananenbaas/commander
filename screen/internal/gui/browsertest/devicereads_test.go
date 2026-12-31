// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"strings"
	"testing"
	"time"
)

func init() {
	notCompared = append(notCompared, "TestADeviceThatOnlyReads", "TestADeviceThatOnlyReadsInTrouble", "TestADeviceThatStopsTakingSettings", "TestADeviceThatStartsTakingSettings",
		"TestTheFocusOnADeviceThatOnlyReads", "TestADeviceThatOnlyReadsElsewhere", "TestADeviceThatOnlyReadsOnAGameProfilesPage")
}

const (
	readsOnly  = "Commander can read the Viper V2 Pro, but can't change its settings yet. / ?"
	aboutMouse = "About this mouse / Firmware / 1.04 / Report rate / 1000 Hz"
)

func TestADeviceThatOnlyReads(t *testing.T) {
	each(t, map[string]struct {
		device     object
		lead, says string
	}{
		"mouse":                    {aReader(nil), "Razer Viper V2 Pro · wireless mouse · battery 82%", readsOnly + " / " + aboutMouse},
		"keyboard":                 {aReader(object{"kind": "keyboard", "wireless": false, "battery": "", "reportRate": 0}), "Razer Viper V2 Pro · keyboard", readsOnly + " / About this keyboard / Firmware / 1.04"},
		"without a firmware":       {aReader(object{"firmware": "", "battery": "9%, charging"}), "Razer Viper V2 Pro · wireless mouse · battery 9%, charging", readsOnly + " / About this mouse / Report rate / 1000 Hz"},
		"without anything it read": {aReader(object{"firmware": "", "reportRate": 0, "battery": ""}), "Razer Viper V2 Pro · wireless mouse", readsOnly},
		"with a given name": {aReader(object{"name": "My mouse"}), "Razer Viper V2 Pro · wireless mouse · battery 82%",
			"Commander can read My mouse, but can't change its settings yet. / ? / " + aboutMouse},
	}, func(t *testing.T, c struct {
		device     object
		lead, says string
	}) {
		p := devicePage(t, screen{width: 1180, height: 860}, c.device)
		same(t, "the line under the heading", p.say("#main .lead"), c.lead)
		same(t, "the page", p.say("#main .dpage"), c.says)
		same(t, "the sidebar", p.seen().Marks[viper], "ok")
		same(t, "the explanation", p.explained("#main .mpservice .bhelp > button"), "About changing settings: Commander only changes settings on a model after someone has tested that model.")
		same(t, "the question marks", p.checkQuestionMarks(t, t.Name()), 1)
		p.pluginFact("no lighting, tab, game profiles, or sign", `!document.querySelector('#main .chip, #main [role="tablist"], #main [role="tabpanel"], #main .lstage, #main .ltile, #main .mpservice .nav-mark')`)
		p.pluginFact("Rename is there", `!!document.querySelector('#main [data-key="rename:`+viper+`"]')`)
		p.bar("on the page", "")
		var edges []float64
		p.js(`Array.from(document.querySelectorAll("#main h1, #main .evpanel > *")).map(n => Math.round(n.getBoundingClientRect().left))`, &edges)
		for _, e := range edges {
			if e != edges[0] {
				t.Errorf("the left edges are %v", edges)
			}
		}
	})
}

func TestADeviceThatOnlyReadsInTrouble(t *testing.T) {
	gone := object{"connected": false, "firmware": "", "reportRate": 0, "battery": ""}
	with := func(more object) object {
		out := object{}
		for _, from := range []object{gone, more} {
			for key, v := range from {
				out[key] = v
			}
		}
		return aReader(out)
	}
	each(t, map[string]struct {
		device object
		says   string
		mark   string
	}{
		"not connected":  {with(nil), "Viper V2 Pro not connected.", "off: Viper V2 Pro not connected"},
		"not responding": {with(object{"unanswered": true}), "The Viper V2 Pro isn't responding.", "alert: Viper V2 Pro not responding"},
		"held": {with(heldBySynapse("the Viper V2 Pro")), "Razer Synapse is controlling the Viper V2 Pro. / Close Razer Synapse to use the Viper V2 Pro in Commander. / ?",
			"alert: Razer Synapse is controlling the Viper V2 Pro. / Close Razer Synapse to use the Viper V2 Pro in Commander."},
	}, func(t *testing.T, c struct {
		device object
		says   string
		mark   string
	}) {
		p := devicePage(t, screen{}, c.device)
		same(t, "the page", p.say("#main .dpage"), c.says)
		same(t, "the sidebar", p.seen().Marks[viper], c.mark)
		same(t, "the line under the heading", p.say("#main .lead"), "Razer Viper V2 Pro · wireless mouse")
		p.changeState(`Object.assign(s.devices.find(d => d.id === "` + viper + `"), { connected: true, held: false, unanswered: false }), Object.assign(s.units["` + viper + `"], { firmware: "1.04", reportRate: 1000 })`)
		same(t, "the page once it works", p.say("#main .dpage"), readsOnly+" / "+aboutMouse)
	})
}

func TestADeviceThatStopsTakingSettings(t *testing.T) {
	p := devicePage(t, screen{}, aMouse(nil))
	p.nudge(ofMouse("brightness"))
	p.forward(time.Second)
	p.bar("before", deviceAsks)
	p.changeState(`Object.assign(s.units["` + basilisk + `"], { readOnly: true, firmware: "2.0", zones: [], effects: [], profiles: {}, active: "" })`)
	same(t, "the page", p.say("#main .dpage"), "Commander can read the Basilisk V3, but can't change its settings yet. / ? / About this mouse / Firmware / 2.0")
	p.bar("while it only reads", "")
	p.become(calm)
	p.forward(time.Second)
	same(t, "the cards once it takes settings", p.cards(), []string{"Logo / One color / 80%", "Scroll wheel / One color / 100%", "Light strip / Off"})
	p.bar("in the end", "")
	same(t, "the errors", p.seen().Errors, []string{})
}

func TestADeviceThatStartsTakingSettings(t *testing.T) {
	p := devicePage(t, screen{}, aMouse(object{"readOnly": true, "zones": []object{}, "profiles": object{}, "active": ""}))
	same(t, "the page", p.say("#main .dpage"), "Commander can read the Basilisk V3, but can't change its settings yet. / ?")
	p.changeState(`s.units["` + basilisk + `"] = { kind: "mouse", loadError: "", effects: [], zones: [{ id: "logo", label: "Logo" }, { id: "wheel", label: "Scroll wheel" }], active: "` + spaceTrader + `",
		profiles: { desktop: null, "` + spaceTrader + `": { logo: { effect: "color", colors: ["#FF9A3D"], brightness: 80 }, wheel: { effect: "off", colors: [], brightness: 75 } } } }`)
	same(t, "the row of game profiles", p.profileRow(), []string{"Desktop", "Space Trader now shown", "Deep Dive", "Music"})
	same(t, "the active one is chosen", p.attribute(ofMouse("game:"+spaceTrader), "aria-pressed"), "true")
	same(t, "the cards", p.cards(), []string{"Logo / One color / 80%", "Scroll wheel / Off"})
	clicking(ofMouse("effect:off"))(p)
	p.savesNow("a change", savedLook{basilisk, spaceTrader, looks{"logo": shade("off", "#FF9A3D", 80), "wheel": shade("off", "", 75)}})
}

func TestTheFocusOnADeviceThatOnlyReads(t *testing.T) {
	const theHelp = "#main .mpservice .bhelp > button"
	works := `Object.assign(s.devices.find(d => d.id === "` + viper + `"), { connected: true, held: false })`
	p := devicePage(t, screen{}, aReader(heldBySynapse("the Viper V2 Pro")))
	p.setFocus(theHelp)
	p.changeState(works)
	p.focus("once it's free", viper+":help:About changing settings")
	same(t, "the explanation once it's free", p.say(".btip"), p.described(theHelp))
	p.changeState(`Object.assign(s.devices.find(d => d.id === "` + viper + `"), { connected: false, held: false })`)
	p.focus("once it's away", "nav:"+viper)
	same(t, "the explanation once it's away", p.say(".btip"), "")
	p.changeState(works)
	p.focus("once it's back", "nav:"+viper)

	p = devicePage(t, screen{}, aReader(nil))
	p.setFocus(theHelp)
	p.changeState(`s.units["` + viper + `"].firmware = "1.05"`)
	p.focus("after another value", viper+":help:About changing settings")
	p.setFocus(keyed("rename:" + viper))
	p.away(viper)
	p.forward(time.Second)
	p.focus("on another control", "rename:"+viper)

	for _, key := range []string{ofMouse("effect:off"), keyed("tab:" + basilisk + ":lighting")} {
		p = devicePage(t, screen{}, aMouse(nil))
		p.setFocus(key)
		p.changeState(`Object.assign(s.units["` + basilisk + `"], { readOnly: true, zones: [], effects: [], profiles: {}, active: "" })`)
		p.focus("on a control that goes, "+key, "nav:"+basilisk)
		p.setFocus(theHelp)
		p.become(calm)
		p.forward(time.Second)
		p.focus("once it takes settings", "tab:"+basilisk+":lighting")
	}
}

func TestADeviceThatOnlyReadsOnAGameProfilesPage(t *testing.T) {
	setup := unitSetup(aMouse(nil), aReader(object{"connected": false}))
	setup["gameProfile"] = object{"lighting": []object{{"id": basilisk, "uses": "own"}}}
	p := open(t, screen{setup: setup})
	for _, at := range []string{"desktop", "game:" + music} {
		p.visitTab(at, "")
		if rows := p.deviceRowsHere(); !strings.Contains(rows, " / G703 · Not affected / ") || !strings.HasSuffix(rows, " / Basilisk V3 · Uses this profile's lighting / Viper V2 Pro · Not affected") {
			t.Errorf("the rows on %s are %q", at, rows)
		}
	}
	mark := keyed("gp:about:" + viper)
	same(t, "the name of the question mark", p.attribute(mark, "aria-label"), "About Viper V2 Pro")
	explained := func(what, want string) {
		t.Helper()
		p.setFocus(mark)
		p.forward(time.Second)
		same(t, what, p.say(".btip"), want)
	}
	explained("the explanation", "The Viper V2 Pro keeps its current settings when this profile is active.")
	p.js(`standIn.nameIs("`+viper+`", "My mouse")`, nil)
	p.forward(time.Second)
	explained("the explanation after a rename", "My mouse keeps its current settings when this profile is active.")
	mark = keyed("gp:about:g703")
	explained("the explanation of the G703", "The G703 keeps its current settings when this profile is active.")
	p.changeState(`s.devices = s.devices.filter(d => d.id !== "` + viper + `"); delete s.units["` + viper + `"]`)
	if rows := p.deviceRowsHere(); strings.Contains(rows, "My mouse") {
		t.Errorf("the rows once it's off: %q", rows)
	}
}

func TestADeviceThatOnlyReadsElsewhere(t *testing.T) {
	setup := unitSetup(aReader(nil))
	p := open(t, screen{setup: setup})
	p.hover(keyed("nav:" + viper))
	p.forward(time.Second)
	same(t, "the sidebar's words", p.seen().Tip, "Connected / Battery: 82%")
	p.visitTab("settings", "Settings:devices")
	same(t, "the card", p.say(`#main .field[data-place="`+viper+`"]`), "Viper V2 Pro / On / Razer Viper V2 Pro · wireless mouse")
}
