// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"fmt"
	"maps"
	"strings"
	"testing"
	"time"
)

const (
	dockUnsaved = "You have unsaved changes in Media dock. / Save / Discard"
	dockAway    = "The media dock isn't attached. / It will get your changes when you attach it."
	dockNote    = "#main .evpanel > .note[aria-live]"
)

func init() {
	notCompared = append(notCompared, "TestEverestDock", "TestEverestDockPictures", "TestEverestDockLastMenu", "TestEverestDockSeconds",
		"TestEverestDockFirstSave", "TestEverestDockSaves", "TestEverestDockNotices", "TestEverestDockLayout", "TestEverestDockKeepsTheProfiles")
}

func dockSettings(changes object) object {
	out := object{
		"saved": false, "clock": "digital", "menuColor": "#FFD23D", "screensaver": true, "screensaverAfter": 30, "screensaverShows": "clock",
		"screenOff": false, "screenOffAfter": 120,
		"menus": object{"clock": true, "profile": true, "lighting": true, "volume": true, "brightness": true, "pcInfo": true},
	}
	maps.Copy(out, changes)
	return out
}

func dockPage(t *testing.T, s screen, changes, settings object) *page {
	t.Helper()
	all := object{"dockSettings": dockSettings(settings)}
	maps.Copy(all, changes)
	if s.setup == nil {
		s.setup = everestSetup(all)
	}
	p := everestPage(t, s)
	p.click(keyed("tab:everest:dock"))
	p.forward(time.Second)
	p.drawn()
	return p
}

func (p *page) chooses(selector, value string) {
	p.t.Helper()
	p.js(`(function (n) { n.value = `+text(p.t, value)+`; n.dispatchEvent(new Event("change", { bubbles: true })); }(document.querySelector(`+text(p.t, selector)+`)))`, nil)
	p.forward(time.Second)
}

func (p *page) dockClick(keys ...string) {
	p.t.Helper()
	for _, key := range keys {
		p.click(keyed("everest:" + key))
		p.forward(time.Second)
	}
}

func (p *page) dials() []string {
	p.t.Helper()
	var out []string
	p.js(`Array.from(document.querySelectorAll("#main .evdial svg")).map(n => n.getAttribute("aria-label") + ": " + Array.from(n.querySelectorAll("text")).map(t => t.textContent).join(", ") + " / " + n.querySelectorAll(".evmenuicon").length)`, &out)
	return out
}

func TestEverestDock(t *testing.T) {
	p := dockPage(t, screen{}, nil, nil)
	same(t, "the tabs", p.namesIn("#main .tabs .tab"), []string{"Lighting", "Media dock"})
	same(t, "the note", strings.Count(p.say("#main .evpanel"), "These settings are for the media dock itself. "+allProfiles), 1)
	same(t, "the cards", p.namesIn("#main .evdock h2"), []string{"Menu", "Clock and screen"})
	same(t, "the menus", p.namesIn("#main .evmenus .evmenuname"), []string{"Clock", "Profile", "Lighting mode", "Volume", "Brightness", "PC Info"})
	var choices []string
	p.js(`Array.from(document.querySelectorAll("#main .evdock select option")).map(n => n.textContent)`, &choices)
	same(t, "the choices", choices, []string{"Clock", "Stopwatch", "Timer", "Volume", "Brightness", "CPU", "GPU", "Disk", "Internet", "Memory", "Picture on the dock"})
	p.bar("before a change", "")
	p.fromNow()
	p.dockClick("menu:profile", "clock:analog", "screenOff")
	p.focus("the switch", "everest:screenOff")
	p.bar("changed", dockUnsaved)
	p.chooses(keyed("everest:screensaverShows"), "cpu")
	p.chooses(keyed("everest:menuColor"), "#00aaff")
	p.retype(keyed("everest:screenOffAfter"), "600")
	p.forward(time.Second)
	p.click(saveButton)
	p.forward(time.Second)
	same(t, "saved", p.asked("saveEverestDock", "saveEverest"), []string{`saveEverestDock {"settings":{"clock":"analog","menuColor":"#00AAFF","menus":{"brightness":true,"clock":true,"lighting":true,"pcInfo":true,"profile":false,"volume":true},"screenOff":true,"screenOffAfter":600,"screensaver":true,"screensaverAfter":30,"screensaverShows":"cpu"}}`})
	p.bar("saved", "")
	same(t, "said", p.say(dockNote), "Saved to the Everest Max.")
	p.click(keyed("tab:everest:lighting"))
	p.forward(time.Second)
	p.pluginFact("the profiles", `!document.querySelector("#main .evdial")`)
}

func TestEverestDockPictures(t *testing.T) {
	p := dockPage(t, screen{}, nil, nil)
	same(t, "at first", p.dials(), []string{"Menu: Clock / 6", "Screensaver: 10:42, Dec 29 / 0"})
	p.dockClick("menu:clock", "menu:volume")
	same(t, "two off", p.dials()[0], "Menu: Profile / 4")
	p.dockClick("menu:volume")
	same(t, "the one turned on", p.dials()[0], "Menu: Volume / 5")
	p.chooses(keyed("everest:menuColor"), "#ff0000")
	same(t, "the color", p.attribute("#main .evdial .evmark", "stroke"), "#FF0000")
	for value, name := range byName(map[string]string{
		"stopwatch": "Stopwatch", "timer": "Timer", "volume": "Volume", "brightness": "Brightness", "cpu": "CPU", "gpu": "GPU",
		"disk": "Disk", "internet": "Internet", "memory": "Memory", "picture": "Picture on the dock",
	}) {
		p.chooses(keyed("everest:screensaverShows"), value)
		same(t, value, p.dials()[1], "Screensaver: "+name+" / 0")
		p.pluginFact("an icon for "+value, `document.querySelectorAll("#main .evdial:last-child .evshows path").length > 0`)
	}
	p.chooses(keyed("everest:screensaverShows"), "picture")
	p.dockClick("clock:analog")
	same(t, "another one shows", p.dials()[1], "Screensaver: Picture on the dock / 0")
	p.dockClick("screensaver")
	same(t, "no screensaver", p.dials()[1], "Clock:  / 0")
	same(t, "the titles", p.namesIn("#main .evdial > .muted"), []string{"Menu", "Clock"})
	p.pluginFact("fields that do nothing", `document.querySelector('[data-key="everest:screensaverShows"]').getClientRects().length === 0 && document.querySelector('[data-key="everest:screensaverAfter"]').getClientRects().length === 0`)
	p = dockPage(t, screen{}, nil, object{"screensaverShows": "apm"})
	same(t, "a choice Commander doesn't offer", p.dials()[1], "Screensaver: APM counter / 0")
	p.pluginFact("offered while it is chosen", `document.querySelector("#main .evdock select").value === "apm"`)
}

func TestEverestDockLastMenu(t *testing.T) {
	p := dockPage(t, screen{}, nil, object{"menus": object{"clock": true, "profile": false, "lighting": false, "volume": true, "brightness": false, "pcInfo": false}})
	p.dockClick("menu:clock")
	const why = "Volume is the only menu that's on. Turn on another menu first."
	last := keyed("everest:menu:volume")
	same(t, "the reason", p.say("#main .evmenus + .note"), why)
	same(t, "disabled", p.attribute(last, "aria-disabled"), "true")
	p.pluginFact("described", `document.getElementById(document.querySelector('[data-key="everest:menu:volume"]').getAttribute("aria-describedby")).textContent === `+text(t, why))
	p.dockClick("menu:volume")
	same(t, "still on", p.attribute(last, "aria-checked"), "true")
	p.dockClick("menu:profile")
	p.pluginFact("two on", `!document.querySelector('[data-key="everest:menu:volume"]').hasAttribute("aria-disabled") && document.querySelector("#main .evmenus + .note").getClientRects().length === 0`)
	p.dockClick("menu:volume")
	same(t, "off", p.attribute(last, "aria-checked"), "false")
}

func TestEverestDockSeconds(t *testing.T) {
	const wrong = "Enter a time of 5 to 3600 seconds."
	field := keyed("everest:screensaverAfter")
	p := dockPage(t, screen{}, nil, nil)
	for _, value := range []string{"4", "3601", "", "12.5", "ten", "-30"} {
		p.retype(field, value)
		p.forward(time.Second)
		same(t, "not while typing "+value, p.seen().Errors, []string{})
		p.press("Tab", 0)
		p.forward(time.Second)
		same(t, "wrong: "+value, p.seen().Errors, []string{wrong})
		same(t, "marked", p.attribute(field, "aria-invalid"), "true")
		same(t, "kept", p.value(field), value)
		p.bar("wrong: "+value, dockUnsaved)
	}
	p.fromNow()
	p.click(keyed("tab:everest:lighting"))
	p.forward(time.Second)
	p.click(saveButton)
	p.forward(time.Second)
	same(t, "nothing saved", p.asked("saveEverestDock"), []string{})
	p.focus("the wrong field", "everest:screensaverAfter")
	p.dockClick("screensaver", "screensaver")
	same(t, "the number from before", p.value(field), "30")
	same(t, "no error", p.seen().Errors, []string{})
	p.bar("back to the dock's time", dockUnsaved)
	p.retype(field, "3600")
	p.forward(time.Second)
	p.press("Tab", 0)
	p.click(saveButton)
	p.forward(time.Second)
	p.bar("saved", "")
	same(t, "right", p.value(field), "3600")
}

func TestEverestDockFirstSave(t *testing.T) {
	p := dockPage(t, screen{}, nil, nil)
	p.dockClick("clock:analog", "clock:digital")
	p.bar("back to the dock's clock", dockUnsaved)
	p.click(saveDiscard)
	p.forward(time.Second)
	p.bar("discarded", "")
	p.dockClick("menu:volume", "menu:volume")
	p.bar("back to the dock's menus", dockUnsaved)
	p.fromNow()
	p.click(saveButton)
	p.forward(time.Second)
	same(t, "first save", len(p.asked("saveEverestDock")), 1)
	p.bar("saved", "")
	p.dockClick("clock:analog", "clock:digital")
	p.bar("back to the saved clock", "")
}

func TestEverestDockSaves(t *testing.T) {
	p := dockPage(t, screen{}, object{"dock": "none"}, nil)
	p.dockClick("menu:volume")
	p.next("saveEverestDock", object{"file": "save.failed"})
	p.click(saveButton)
	p.forward(time.Second)
	same(t, "the errors", p.seen().Errors, []string{"Could not save. The drive is full."})
	p.bar("after a failed save", dockUnsaved)
	p.next("saveEverestDock", object{"change": object{"sent": false, "connected": true}})
	p.click(saveButton)
	p.forward(time.Second)
	same(t, "for later", p.say(dockNote), "Saved.")
	p.js(`standIn.emit("state", (function () { var s = standIn.state(); s.everest.dock = "left"; return s; }()))`, nil)
	p.forward(time.Second)
	p.pluginFact("gone once it is attached", `document.querySelector(`+text(t, dockNote)+`).getClientRects().length === 0`)
	p.dockClick("menu:volume")
	p.next("saveEverestDock", object{"change": object{"sent": false, "connected": false}})
	p.click(saveButton)
	p.forward(time.Second)
	same(t, "not connected", p.say(dockNote), "Saved. The Everest Max will get your changes when you connect it.")

	p.dockClick("clock:analog")
	p.click(keyed("tab:everest:lighting"))
	p.forward(time.Second)
	p.click(keyed("everest:effect:yeti"))
	p.forward(time.Second)
	p.bar("both tabs", "You have unsaved changes in Lighting and Media dock. / Save / Discard")
	p.fromNow()
	p.next("saveEverestDock", object{"file": "save.failed"})
	p.click(saveButton)
	p.forward(time.Second)
	same(t, "both asked", len(p.asked("saveEverest", "saveEverestDock")), 2)
	same(t, "the tab that failed", p.attribute(keyed("tab:everest:dock"), "aria-selected"), "true")
	p.bar("one left", dockUnsaved)
	p.click(saveDiscard)
	p.forward(time.Second)
	p.bar("discarded", "")
	same(t, "as saved", p.attribute(keyed("everest:clock:digital"), "aria-pressed"), "true")
}

func TestEverestDockNotices(t *testing.T) {
	each(t, map[string]struct {
		changes object
		want    string
		locked  bool
	}{
		"no dock":        {object{"dock": "none"}, dockAway, false},
		"away":           {object{"connected": false, "dock": "", "numpad": ""}, "Everest Max not connected.", false},
		"not responding": {object{"connected": false, "unanswered": true, "dock": ""}, "The Everest Max isn't responding.", false},
		"held":           {object{"connected": false, "held": true, "dock": ""}, "Commander can't use the Everest Max.", true},
		"attached":       {nil, "", false},
	}, func(t *testing.T, c struct {
		changes object
		want    string
		locked  bool
	}) {
		p := dockPage(t, screen{}, c.changes, nil)
		got := p.say("#main .evpanel")
		if !strings.Contains(got, c.want) || strings.Contains(got, dockAway) != (c.want == dockAway) {
			t.Errorf("the page says %q", got)
		}
		p.pluginFact("controls", fmt.Sprintf(`Array.from(document.querySelectorAll("#main .evdock button, #main .evdock input, #main .evdock select")).every(n => n.disabled === %v)`, c.locked))
	})
}

func TestEverestDockLayout(t *testing.T) {
	long := strings.Repeat("W", 32)
	for _, theme := range themes {
		for _, size := range sizes {
			t.Run(fmt.Sprintf("%s %d", theme, size.width), func(t *testing.T) {
				setup := everestSetup(object{"dock": "none", "dockSettings": dockSettings(object{"screenOff": true})})
				state := setup["state"].(object)
				state["devices"].([]object)[0]["name"] = long
				state["modules"].([]object)[0]["name"] = long
				state["modules"].([]object)[0]["renamed"] = true
				p := dockPage(t, screen{width: size.width, height: size.height, theme: theme, setup: setup}, nil, nil)
				p.layout(t, "dock away")
				p.retype(keyed("everest:screensaverAfter"), "3")
				p.press("Tab", 0)
				for _, id := range []string{"clock", "profile", "lighting", "volume", "brightness"} {
					p.dockClick("menu:" + id)
				}
				p.layout(t, "dock with notes")
				p.noFaintColors(theme)
			})
		}
	}
}

func TestEverestDockKeepsTheProfiles(t *testing.T) {
	for _, width := range []int{900, 1440} {
		p := everestPage(t, screen{width: width, height: 1000})
		row, was := p.profileRow(), p.heading()
		same(t, "the row on Lighting", strings.Join(row, ", "), "Desktop, Space Trader now shown, Deep Dive, Music")
		p.visitTab("everest", "everest:dock")
		same(t, "the row on Media dock", p.profileRow(), row)
		for what, now := range byName(p.heading()) {
			same(t, what+" on Media dock", now, was[what])
		}
		p.click(keyed("everest:game:profiles/music.toml"))
		p.forward(time.Second)
		same(t, "the tab after another profile", p.seen().Tab, "everest:dock")
		p.visitTab("everest", "everest:lighting")
		same(t, "the profile on Lighting", p.attribute(keyed("everest:game:profiles/music.toml"), "aria-pressed"), "true")
		p.notShown("the note on Lighting", allProfiles)
	}
}
