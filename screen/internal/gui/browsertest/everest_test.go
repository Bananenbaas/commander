// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

const (
	everestPicture = "#main .evboard svg"
	everestUnsaved = "You have unsaved changes in Lighting. / Save / Discard"
)

func init() {
	notCompared = append(notCompared, "TestEverestEffects", "TestEverestWithoutLighting", "TestEverestNotices", "TestEverestKeepsEverySentenceOfItsNotice", "TestEverestParts",
		"TestEverestSaves", "TestEverestLighting", "TestEverestProfiles", "TestEverestLayout")
}

func everestSetup(changes object) object {
	kinds := []string{"one", "two", "rainbow"}
	fixed := object{"kinds": nil, "colors": 2, "speed": true, "directions": nil, "brightness": true}
	data := object{
		"connected": true, "held": false, "unanswered": false, "refused": nil, "dock": "left", "numpad": "none", "loadError": "",
		"active": "profiles/space-trader.toml",
		"profiles": object{
			"desktop": nil, "profiles/deep-dive.toml": nil, "profiles/music.toml": nil,
			"profiles/space-trader.toml": object{"effect": "color", "color": "#FF9A3D", "brightness": 60},
		},
		"adjusts": object{
			"color":     object{"kinds": nil, "colors": 1, "speed": false, "directions": nil, "brightness": true},
			"wave":      object{"kinds": kinds, "colors": 2, "speed": true, "directions": []string{"left", "right", "up", "down"}, "brightness": true},
			"tornado":   object{"kinds": []string{"one", "rainbow"}, "colors": 1, "speed": true, "directions": []string{"clockwise", "counterclockwise"}, "brightness": true},
			"breathing": object{"kinds": kinds, "colors": 2, "speed": true, "directions": nil, "brightness": true},
			"reactive":  fixed, "matrix": fixed, "yeti": fixed,
			"off": object{"kinds": nil, "colors": 0, "speed": false, "directions": nil, "brightness": false},
		},
		"dockSettings": dockSettings(nil),
		"dockChoices": object{"clocks": []string{"digital", "analog"}, "minSeconds": 5, "maxSeconds": 3600,
			"shows": []string{"clock", "stopwatch", "timer", "volume", "brightness", "cpu", "gpu", "disk", "internet", "memory", "picture"}},
	}
	for key, value := range changes {
		data[key] = value
	}
	on := data["connected"].(bool)
	return object{"state": object{
		"devices": []object{{"id": "everest", "isNew": true, "name": "Everest Max", "known": true, "connected": on, "held": data["held"],
			"unanswered": data["unanswered"], "refused": data["refused"], "status": map[bool]string{true: "connected", false: "not connected"}[on], "tone": map[bool]string{true: "ok", false: "warm"}[on]}},
		"modules": []object{{"id": "everest", "isNew": true, "name": "Everest Max", "product": "Everest Max", "on": true, "renamed": false, "buttons": false,
			"lead": "Mountain Everest Max · media dock on the left · number pad not attached"}},
		"everest": data,
	}}
}

func everestPage(t *testing.T, s screen) *page {
	t.Helper()
	if s.setup == nil {
		s.setup = everestSetup(nil)
	}
	p := open(t, s)
	p.visitTab("everest", "")
	p.drawn()
	return p
}

func (p *page) everestFields() []string {
	p.t.Helper()
	return p.namesIn("#main .evdock > .lsec:nth-child(2) > h2, #main .evdock > .lsec:nth-child(2) .label-caps")
}

func TestEverestEffects(t *testing.T) {
	for _, c := range []struct {
		effect, saved string
		fields        []string
	}{
		{"wave", `{"brightness":60,"direction":"right","effect":"wave","kind":"rainbow","speed":3}`, []string{"Wave", "Colors", "Speed", "Direction"}},
		{"tornado", `{"brightness":60,"direction":"clockwise","effect":"tornado","kind":"rainbow","speed":3}`, []string{"Tornado", "Colors", "Speed", "Direction"}},
		{"breathing", `{"brightness":60,"color":"#FF9A3D","effect":"breathing","kind":"one","speed":3}`, []string{"Breathing", "Colors", "Speed"}},
		{"reactive", `{"brightness":60,"color":"#FF9A3D","color2":"#FF3D9A","effect":"reactive","speed":3}`, []string{"Reactive", "Colors", "Speed"}},
		{"matrix", `{"brightness":60,"color":"#FF9A3D","color2":"#FF3D9A","effect":"matrix","speed":3}`, []string{"Matrix", "Colors", "Speed"}},
		{"yeti", `{"brightness":60,"color":"#FF9A3D","color2":"#FF3D9A","effect":"yeti","speed":3}`, []string{"Yeti", "Colors", "Speed"}},
		{"off", `{"brightness":75,"effect":"off"}`, []string{}},
	} {
		t.Run(c.effect, func(t *testing.T) {
			p := everestPage(t, screen{})
			same(t, "one color", p.everestFields(), []string{"One color", "Color"})
			p.setFocus(keyed("everest:effect:" + c.effect))
			p.press("Enter", 0)
			p.forward(time.Second)
			p.focus("chosen", "everest:effect:"+c.effect)
			same(t, "pressed", p.attribute(keyed("everest:effect:"+c.effect), "aria-pressed"), "true")
			same(t, "fields", p.everestFields(), c.fields)
			p.bar("after the choice", everestUnsaved)
			p.fromNow()
			p.click(saveButton)
			p.forward(time.Second)
			var saved string
			p.js(`JSON.stringify(standIn.calls.filter(c => c.call === "saveEverest").map(c => c.args.lighting)[0], Object.keys(standIn.calls.filter(c => c.call === "saveEverest")[0].args.lighting).sort())`, &saved)
			same(t, "saved", saved, c.saved)
			p.bar("after the save", "")
			same(t, "said", p.say("#main .evpanel > .note"), "Saved to the Everest Max.")
		})
	}
}

func TestEverestWithoutLighting(t *testing.T) {
	each(t, map[string]struct {
		desktop any
		profile string
		line    string
		slider  bool
	}{
		"nothing set":         {nil, "profiles/music.toml", "You haven't set any lighting here yet. Choose an effect to start.", false},
		"the default":         {nil, "desktop", "You haven't set any lighting here yet. Choose an effect to start.", false},
		"the default has one": {object{"effect": "color", "color": "#00AAFF", "brightness": 40}, "profiles/music.toml", "This profile uses Desktop's lighting. Choose an effect to give it its own.", false},
	}, func(t *testing.T, c struct {
		desktop any
		profile string
		line    string
		slider  bool
	}) {
		setup := everestSetup(nil)
		setup["state"].(object)["everest"].(object)["profiles"].(object)["desktop"] = c.desktop
		p := everestPage(t, screen{setup: setup})
		p.click(keyed("everest:game:" + c.profile))
		p.forward(time.Second)
		same(t, "line", p.say("#main .evdock .note"), c.line)
		p.pluginFact("nothing chosen", `!document.querySelector('#main .ltile[aria-pressed="true"]') && document.querySelectorAll("#main .evdock > .lsec").length === 1`)
		p.pluginFact("no change to remove", `!document.querySelector('[data-key="everest:remove"]')`)
		p.click(keyed("everest:effect:color"))
		p.forward(time.Second)
		p.bar("a first effect", everestUnsaved)
		p.click(saveDiscard)
		p.forward(time.Second)
		p.bar("discarded", "")
		same(t, "line again", p.say("#main .evdock .note"), c.line)
	})
}

func TestEverestNotices(t *testing.T) {
	const held = "Base Camp is controlling the Everest Max."
	each(t, map[string]struct {
		changes object
		service string
		want    string
		locked  bool
	}{
		"service":        {nil, "running", "Mountain's Base Camp service (BaseCampService) is running.", false},
		"service taken":  {object{"connected": false, "held": true}, "running", "Commander can't use the Everest Max.", true},
		"held":           {object{"connected": false, "held": true}, "off", held, true},
		"away":           {object{"connected": false, "dock": "", "numpad": ""}, "none", "Everest Max not connected.", false},
		"not responding": {object{"connected": false, "unanswered": true}, "none", "The Everest Max isn't responding.", false},
	}, func(t *testing.T, c struct {
		changes object
		service string
		want    string
		locked  bool
	}) {
		setup := everestSetup(c.changes)
		setup["service"] = object{"state": c.service, "service": "BaseCampService", "device": "everest"}
		p := everestPage(t, screen{setup: setup})
		if got := p.say("#main .evpanel"); !strings.Contains(got, c.want) {
			t.Errorf("the page says %q", got)
		}
		p.pluginFact("controls", fmt.Sprintf(`Array.from(document.querySelectorAll("#main .ltile, #main .evpanel .brange, #main .lcolor")).every(n => n.disabled === %v)`, c.locked))
	})
}

func TestEverestKeepsEverySentenceOfItsNotice(t *testing.T) {
	const first, second = "The Everest Max isn't responding.", "Unplug the Everest Max and plug it back in."
	p := everestPage(t, screen{setup: everestSetup(object{"connected": false, "unanswered": true, "refused": []string{first, second}})})
	same(t, "the notice", p.seen().Notices, []string{first + " / " + second})
	p.changeState(`s.version = "v9"`)
	same(t, "the notice after another state", p.seen().Notices, []string{first + " / " + second})
	p.changeState(`s.devices.find(d => d.id === "everest").refused = s.everest.refused = null`)
	same(t, "the notice once it says less", p.seen().Notices, []string{first})
	p.changeState(`Object.assign(s.devices.find(d => d.id === "everest"), { refused: null, unanswered: false }), Object.assign(s.everest, { refused: null, unanswered: false })`)
	same(t, "the notice once it's only away", p.seen().Notices, []string{"Everest Max not connected."})
	p.changeState(`Object.assign(s.everest, { refused: null, unanswered: false }), Object.assign(s.devices.find(d => d.id === "everest"), { refused: null, unanswered: false, failed: true })`)
	same(t, "the notice when only its entry changes", p.seen().Notices, []string{"Commander can't use the Everest Max. / The reason is in the log."})
}

func TestEverestParts(t *testing.T) {
	p := everestPage(t, screen{})
	same(t, "lead", p.say("#main .lead"), "Mountain Everest Max · media dock on the left · number pad not attached")
	same(t, "name", p.attribute(everestPicture, "aria-label"), "Everest Max")
	for _, dock := range []string{"none", "left", "right", ""} {
		for _, pad := range []string{"none", "left", "right", ""} {
			p.js(`standIn.emit("state", (function () { var s = standIn.state(); s.everest.dock = `+text(t, dock)+`; s.everest.numpad = `+text(t, pad)+`; return s; }()))`, nil)
			p.forward(time.Second)
			p.drawn()
			var got struct {
				Keys, Screens, Docks int
				Off                  float64
				Inside, Front        bool
			}
			p.js(`(function () {
				var svg = document.querySelector(`+text(t, everestPicture)+`);
				var box = svg.getBBox(), view = svg.viewBox.baseVal;
				return {
					keys: svg.querySelectorAll(".evkeys rect").length,
					screens: svg.querySelectorAll('g[stroke-width="1.4"] > rect').length,
					docks: svg.querySelectorAll('g[transform]').length,
					front: svg.lastElementChild.matches(".evkeys"),
					off: Math.abs(box.x + box.width / 2 - view.x - view.width / 2),
					inside: box.x >= view.x && box.y >= view.y && box.x + box.width <= view.x + view.width && box.y + box.height <= view.y + view.height
				};
			}())`, &got)
			side := func(s string) bool { return s == "left" || s == "right" }
			keys, screens, docks := 87, 0, 0
			if side(pad) {
				keys, screens = 104, 4
			}
			if side(dock) {
				docks = 1
			}
			if got.Keys != keys || got.Screens != screens || got.Docks != docks || got.Off > 1 || !got.Inside || !got.Front {
				t.Errorf("dock %q, number pad %q: %+v", dock, pad, got)
			}
		}
	}
}

func TestEverestSaves(t *testing.T) {
	p := everestPage(t, screen{})
	p.click(keyed("everest:effect:yeti"))
	p.forward(time.Second)
	p.next("saveEverest", object{"file": "save.failed"})
	p.click(saveButton)
	p.forward(time.Second)
	same(t, "the errors", p.seen().Errors, []string{"Could not save. The drive is full."})
	p.bar("after a failed save", everestUnsaved)
	p.next("saveEverest", object{"change": object{"sent": false, "connected": false}})
	p.click(saveButton)
	p.forward(time.Second)
	same(t, "saved for later", p.say("#main .evpanel > .note"), "Saved. The Everest Max will get your changes when you connect it.")
	p.bar("after a save for later", "")
	p.click(keyed("everest:remove"))
	p.forward(time.Second)
	p.bar("removed", everestUnsaved)
	p.fromNow()
	p.click(saveButton)
	p.forward(time.Second)
	same(t, "the removal", p.asked("saveEverest"), []string{`saveEverest {"profile":"profiles/space-trader.toml","lighting":null}`})
	same(t, "nothing set", p.say("#main .evdock .note"), "You haven't set any lighting here yet. Choose an effect to start.")
}

func TestEverestLighting(t *testing.T) {
	p := everestPage(t, screen{})
	p.setFocus(keyed("everest:brightness"))
	p.press("Home", 0)
	p.forward(time.Second)
	p.focus("the slider", "everest:brightness")
	same(t, "percent", p.say("#main .lbright .lrange-val"), "0%")
	p.pluginFact("still visible", `Number(document.querySelector("#main .evkeys").getAttribute("opacity")) >= 0.2`)
	p.click(keyed("everest:effect:wave"))
	p.click(keyed("everest:kind:two"))
	p.click(keyed("everest:direction:up"))
	p.forward(time.Second)
	p.focus("the direction", "everest:direction:up")
	same(t, "the color fields", p.attribute(keyed("everest:color"), "aria-label")+", "+p.attribute(keyed("everest:color2"), "aria-label"), "First color, Second color")
	p.pluginFact("a gradient", `new Set(Array.from(document.querySelectorAll("#main .evkeys rect")).map(n => n.getAttribute("fill"))).size > 20`)
	p.click(keyed("everest:effect:tornado"))
	p.forward(time.Second)
	same(t, "Tornado's colors", p.namesIn(`[data-key^="everest:kind:"]`), []string{"One color", "Rainbow"})
	same(t, "a kind Tornado has", p.attribute(keyed("everest:kind:rainbow"), "aria-pressed"), "true")
	p.click(keyed("everest:effect:off"))
	p.forward(time.Second)
	p.pluginFact("no slider when off", `!document.querySelector("#main .brange")`)
}

func TestEverestProfiles(t *testing.T) {
	p := everestPage(t, screen{})
	same(t, "the profiles", p.namesIn("#main .chips .chip .name"), []string{"Desktop", "Space Trader", "Deep Dive", "Music"})
	same(t, "the active one", p.attribute(keyed("everest:game:profiles/space-trader.toml"), "aria-pressed"), "true")
	p.click(keyed("everest:effect:matrix"))
	p.forward(time.Second)
	p.click(keyed("everest:game:desktop"))
	p.forward(time.Second)
	p.bar("before the answer", "You have unsaved changes in Lighting. Save or discard them to continue. / Save / Discard / Keep editing")
	p.click(saveButton)
	p.forward(time.Second)
	p.bar("after the answer", "")
	same(t, "the next profile", p.attribute(keyed("everest:game:desktop"), "aria-pressed"), "true")
	p.click(keyed("everest:game:profiles/space-trader.toml"))
	p.forward(time.Second)
	same(t, "kept", p.attribute(keyed("everest:effect:matrix"), "aria-pressed"), "true")
}

func TestEverestLayout(t *testing.T) {
	long := strings.Repeat("W", 32)
	for _, theme := range themes {
		for _, size := range sizes {
			t.Run(fmt.Sprintf("%s %d", theme, size.width), func(t *testing.T) {
				setup := everestSetup(object{"numpad": "right"})
				state := setup["state"].(object)
				state["devices"].([]object)[0]["name"] = long
				state["modules"].([]object)[0]["name"] = long
				state["modules"].([]object)[0]["renamed"] = true
				state["desktop"] = object{"name": long}
				state["everest"].(object)["profiles"].(object)["desktop"] = object{"effect": "wave", "kind": "rainbow", "speed": 3, "direction": "up", "brightness": 80}
				p := everestPage(t, screen{width: size.width, height: size.height, theme: theme, setup: setup})
				for _, key := range []string{"everest:game:profiles/music.toml", "everest:game:desktop", "everest:kind:two", "everest:effect:reactive", "everest:effect:off"} {
					p.click(keyed(key))
					p.forward(time.Second)
					p.layout(t, key)
				}
				p.noFaintColors(theme)
			})
		}
	}
}
