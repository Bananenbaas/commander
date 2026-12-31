// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func init() {
	notCompared = append(notCompared, "TestDevicePageNotices", "TestDevicePageHeldDuringASave", "TestDevicePageWithADamagedFile", "TestDevicePageWhileItSaves", "TestDevicePageWithoutADrawing", "TestDevicePageStandsAtOnce", "TestDevicePageWhenPartsChange",
		"TestDevicePageAfterAnOutsideChange", "TestDevicePageThatGoes", "TestDevicePageThatIsTurnedOff", "TestDeviceTurnedOffDuringASave", "TestTwoDevicesOnTheirPages", "TestDeviceElsewhere", "TestDevicePageLayout", "TestDevicePageInAContrastTheme", "TestNoDeviceWithoutData")
}

const deviceControls = `Array.from(document.querySelectorAll("#main .ltile, #main .evpanel .brange, #main .lcolor, #main button.lpart-name, #main .evpanel .danger"))`

func (p *page) isLocked(when string, want bool) {
	p.t.Helper()
	var got struct{ Count, Off, Hits int }
	p.js(`(function (all) { return { count: all.length, off: all.filter(n => n.disabled).length, hits: document.querySelectorAll("#main .mp-hit").length }; }(`+deviceControls+`))`, &got)
	if got.Count < 3 || want && (got.Off != got.Count || got.Hits > 0) || !want && got.Off > 0 {
		p.t.Errorf("%s: %+v, want locked %v", when, got, want)
	}
}

func TestDevicePageNotices(t *testing.T) {
	const first = "Razer Synapse is controlling the Basilisk V3."
	each(t, map[string]struct {
		device object
		says   []string
		sign   string
		row    string
		locked bool
	}{
		"connected":              {nil, nil, "", "ok", false},
		"not connected":          {object{"connected": false}, []string{"Basilisk V3 not connected."}, "ring", "off: Basilisk V3 not connected", false},
		"not responding":         {object{"connected": false, "unanswered": true}, []string{"The Basilisk V3 isn't responding."}, "triangle", "alert: Basilisk V3 not responding", false},
		"error":                  {object{"connected": false, "failed": true}, []string{"Commander can't use the Basilisk V3.", "The reason is in the log."}, "triangle", "alert: Basilisk V3 error / The reason is in the log.", false},
		"held by a program":      {object{"connected": false, "held": true, "heldLines": []string{first, "Close Razer Synapse to use the Basilisk V3 in Commander."}}, []string{first, "Close Razer Synapse to use the Basilisk V3 in Commander."}, "triangle", "alert: " + first + " / Close Razer Synapse to use the Basilisk V3 in Commander.", true},
		"held by Windows":        {object{"connected": false, "held": true, "heldLines": []string{"Windows Dynamic Lighting is controlling the Basilisk V3."}}, []string{"Windows Dynamic Lighting is controlling the Basilisk V3."}, "triangle", "alert: Windows Dynamic Lighting is controlling the Basilisk V3.", true},
		"firmware not supported": {object{"connected": false, "refused": []string{"The Basilisk V3 is connected, but Commander doesn't support its firmware (version 1.2) yet.", "Check for a Commander update."}}, []string{"The Basilisk V3 is connected, but Commander doesn't support its firmware (version 1.2) yet.", "Check for a Commander update."}, "triangle", "alert: Basilisk V3 not in use by Commander / The Basilisk V3 is connected, but Commander doesn't support its firmware (version 1.2) yet. / Check for a Commander update.", false},
	}, func(t *testing.T, c struct {
		device object
		says   []string
		sign   string
		row    string
		locked bool
	}) {
		p := devicePage(t, screen{width: 1180, height: 940}, aMouse(c.device))
		forms := p.noticeForms()
		same(t, "the row", p.seen().Marks[basilisk], c.row)
		p.isLocked("the controls", c.locked)
		if c.says == nil {
			same(t, "the notices", len(forms), 0)
			return
		}
		if len(forms) != 1 {
			t.Fatalf("the notices are %+v", forms)
		}
		same(t, "the notice", forms[0].Says, strings.Join(c.says, " / "))
		same(t, "its sign", forms[0].Sign, c.sign)
		same(t, "its place", forms[0].Place, "under the tabs")
		same(t, "its lines", forms[0].Lines, len(c.says))
		same(t, "the question marks", p.checkQuestionMarks(t, t.Name()), 0)
	})
}

func TestDevicePageHeldDuringASave(t *testing.T) {
	lines := []string{"Razer Synapse is controlling the Basilisk V3.", "Close Razer Synapse to use the Basilisk V3 in Commander."}
	p := devicePage(t, screen{}, aMouse(nil))
	p.nudge(ofMouse("brightness"))
	p.forward(time.Second)
	p.next(unitLighting, object{"file": "save.failed", "change": object{"error": "", "refused": "held"}})
	p.next("state", object{"wait": true, "change": object{"devices": []object{{"id": basilisk, "connected": false, "held": true, "heldLines": lines}}}})
	clicking(saveButton)(p)
	p.isLocked("before the state", true)
	same(t, "the notices before the state", p.seen().Notices, []string{})
	p.release("state", 1)
	p.forward(time.Second)
	p.isLocked("after the state", true)
	same(t, "the notices after the state", p.seen().Notices, []string{strings.Join(lines, " / ")})
	same(t, "the errors", p.seen().Errors, []string{})
	same(t, "the change", p.cards()[0], "Logo / One color / 79%")
	p.bar("while it's held", deviceAsks)
	p.become(calm)
	p.forward(time.Second)
	p.isLocked("once it's free", false)
	same(t, "the notices once it's free", p.seen().Notices, []string{})
	p.savesNow("the change", savedLook{basilisk, spaceTrader, looks{"logo": shade("color", "#FF9A3D", 79), "wheel": shade("color", "#3DDC84", 100), "strip": shade("off", "#FF3D9A", 40)}})
	p.bar("in the end", "")
}

func TestDevicePageWithADamagedFile(t *testing.T) {
	const where = "devices/razer-basilisk-v3/profiles/music.toml:3: broken"
	p := devicePage(t, screen{}, aMouse(object{"loadError": where}))
	same(t, "the banner", p.seen().Notices, []string{"Could not read the configuration folder / " + where})
	p.isLocked("with a damaged file", true)
	clicking(ofMouse("game:" + music))(p)
	same(t, "another profile", p.attribute(ofMouse("game:"+music), "aria-pressed"), "true")
}

func TestDevicePageWhileItSaves(t *testing.T) {
	p := devicePage(t, screen{}, aMouse(nil))
	p.nudge(ofMouse("brightness"))
	p.next(unitLighting, object{"wait": true})
	p.fromNow()
	clicking(saveButton, saveButton)(p)
	p.isLocked("during the save", true)
	same(t, "the bar", p.seen().Bar, "You have unsaved changes in Lighting. / Saving / Discard")
	p.away(basilisk)
	p.isLocked("after a state during the save", true)
	p.release(unitLighting, 1)
	p.forward(time.Second)
	p.isLocked("after the save", false)
	same(t, "the number of saves", len(p.unitSaves()), 1)
}

func TestDevicePageWithoutADrawing(t *testing.T) {
	zones := []object{{"id": "constructor", "label": "Palm rest"}, {"id": "logo", "label": "Logo"}}
	for _, width := range []int{760, 1440} {
		p := devicePage(t, screen{width: width, height: 940}, aMouse(object{"zones": zones, "profiles": profilesWith(object{spaceTrader: looks{"logo": shade("color", "#FF9A3D", 80)}})}))
		p.pluginFact("no drawing", `!document.querySelector("#main .mpic")`)
		same(t, "the cards", p.cards(), []string{"Palm rest / Off", "Logo / One color / 80%"})
		clicking(ofMouse("effect:color"))(p)
		p.savesNow("the unknown part", savedLook{basilisk, spaceTrader, looks{"constructor": shade("color", "#00AAFF", 75), "logo": shade("color", "#FF9A3D", 80)}})
		p.layout(t, fmt.Sprint("a device without a drawing ", width))
	}
}

func TestDevicePageStandsAtOnce(t *testing.T) {
	for width, want := range byName(map[int]bool{760: false, 1180: true}) {
		p := devicePage(t, screen{width: width, height: 940}, aMouse(nil))
		var got struct{ Drawn, Placed bool }
		p.js(`(function () {
			document.querySelector(`+text(t, ofMouse("zone:wheel"))+`).click();
			return { drawn: !!document.querySelector("#main .mpic"), placed: Array.from(document.querySelectorAll("#main .mplabel")).every(n => n.style.width !== "") };
		}())`, &got)
		same(t, fmt.Sprint("the drawing right after a click at ", width), got.Drawn, want)
		same(t, fmt.Sprint("the cards in their places at ", width), got.Placed, true)
	}
}

func TestDevicePageWhenPartsChange(t *testing.T) {
	p := devicePage(t, screen{}, aMouse(nil))
	clicking(ofMouse("effect:off"), ofMouse("zone:strip"), ofMouse("effect:color"))(p)
	p.changeState(`s.units["` + basilisk + `"].zones = [{ id: "wheel", label: "Scroll wheel" }, { id: "logo", label: "Logo" }, { id: "underglow", label: "Underglow" }]`)
	same(t, "the cards", p.cards(), []string{"Scroll wheel / One color / 100%", "Logo / Off", "Underglow / Off"})
	same(t, "the chosen part", p.say("#main .lpart.on .lpart-title"), "Scroll wheel")
	p.bar("after the parts changed", deviceAsks)
	p.savesNow("the parts of that moment", savedLook{basilisk, spaceTrader, looks{"logo": shade("off", "#FF9A3D", 80), "wheel": shade("color", "#3DDC84", 100), "underglow": shade("off", "", 75)}})
	p.bar("after the save", "")

	p = devicePage(t, screen{}, aMouse(nil))
	clicking(ofMouse("zone:strip"), ofMouse("effect:color"))(p)
	p.changeState(`s.units["` + basilisk + `"].zones.pop()`)
	p.bar("when the changed part is gone", "")
	p.become(calm)
	p.forward(time.Second)
	p.bar("when it's back", deviceAsks)
}

func TestDevicePageAfterAnOutsideChange(t *testing.T) {
	p := devicePage(t, screen{}, aMouse(nil))
	p.nudge(ofMouse("brightness"))
	p.forward(time.Second)
	p.changeState(`Object.assign(s.units["` + basilisk + `"].profiles["` + spaceTrader + `"], { wheel: { effect: "color", colors: ["#7A3DFF"], brightness: 20 }, logo: { effect: "color", colors: ["#FFFFFF"], brightness: 50 } })`)
	same(t, "the cards", p.cards(), []string{"Logo / One color / 79%", "Scroll wheel / One color / 20%", "Light strip / Off"})
	p.savesNow("the change", savedLook{basilisk, spaceTrader, looks{"logo": shade("color", "#FFFFFF", 79), "wheel": shade("color", "#7A3DFF", 20), "strip": shade("off", "#FF3D9A", 40)}})
}

const goneFrom = `delete s.units["` + basilisk + `"]; s.devices = s.devices.filter(d => d.id !== "` + basilisk + `"); `

func TestDevicePageThatGoes(t *testing.T) {
	p := devicePage(t, screen{}, aMouse(nil))
	p.nudge(ofMouse("brightness"))
	p.forward(time.Second)
	p.changeState(goneFrom + `s.modules = s.modules.filter(m => m.id !== "` + basilisk + `")`)
	got := p.seen()
	same(t, "the page", got.Page, "kb7")
	same(t, "the bar", got.Bar, "")
	same(t, "the errors", got.Errors, []string{})
	p.pluginFact("no id in the window", `document.body.innerText.toLowerCase().indexOf("basilisk") < 0`)
	p.closeWindow()
	same(t, "the window closes", p.asked("__close"), []string{"__close"})
	p.become(calm)
	p.forward(time.Second)
	p.visitTab(basilisk, "")
	p.bar("when it's back", "")
	same(t, "its lighting", p.cards()[0], "Logo / One color / 80%")
}

func TestDevicePageThatIsTurnedOff(t *testing.T) {
	p := devicePage(t, screen{}, aMouse(nil))
	p.nudge(ofMouse("brightness"))
	p.forward(time.Second)
	p.changeState(goneFrom + `s.modules.find(m => m.id === "` + basilisk + `").on = false`)
	same(t, "the page", p.seen().Page, "kb7")
	p.bar("while it's off", "You have unsaved changes in Basilisk V3. / Save / Discard")
	p.become(calm)
	p.forward(time.Second)
	p.savesNow("the change once it's on", savedLook{basilisk, spaceTrader, looks{"logo": shade("color", "#FF9A3D", 79), "wheel": shade("color", "#3DDC84", 100), "strip": shade("off", "#FF3D9A", 40)}})
	p.bar("after the save", "")
}

func TestDeviceTurnedOffDuringASave(t *testing.T) {
	p := devicePage(t, screen{}, aMouse(nil))
	p.nudge(ofMouse("brightness"))
	p.next(unitLighting, object{"file": "saveMotherboard", "wait": true})
	clicking(saveButton)(p)
	p.changeState(goneFrom + `s.modules.find(m => m.id === "` + basilisk + `").on = false`)
	p.release(unitLighting, 1)
	p.forward(time.Second)
	p.bar("after the answer", "")
	same(t, "the errors", p.seen().Errors, []string{})
}

func TestTwoDevicesOnTheirPages(t *testing.T) {
	p := devicePage(t, screen{}, aMouse(nil), aMouse(object{"id": comet, "maker": "Acme", "product": "Comet"}), aKeyboard(nil))
	clicking(ofMouse("zone:strip"))(p)
	p.visitTab(comet, "")
	same(t, "the heading", p.say("#main h1"), "Comet")
	same(t, "the part chosen on the other", p.say("#main .lpart.on .lpart-title"), "Logo")
	clicking(keyed(comet + ":effect:off"))(p)
	p.visitTab(blackwidow, "")
	p.bar("before the answer", "You have unsaved changes in Lighting. Save or discard them to continue. / Save / Discard / Keep editing")
	p.fromNow()
	clicking(saveButton)(p)
	same(t, "the saves", p.unitSaves(), []savedLook{{comet, spaceTrader, looks{"logo": shade("off", "#FF9A3D", 80), "wheel": shade("color", "#3DDC84", 100), "strip": shade("off", "#FF3D9A", 40)}}})
	same(t, "the page", p.seen().Page, blackwidow)
	p.visitTab(basilisk, "")
	same(t, "the first one", p.cards(), []string{"Logo / One color / 80%", "Scroll wheel / One color / 100%", "Light strip / Off"})
	same(t, "its part", p.say("#main .lpart.on .lpart-title"), "Light strip")
	p.bar("on the first one", "")
	same(t, "a note of another save", p.say(deviceNote), "")
}

func TestDeviceElsewhere(t *testing.T) {
	setup := unitSetup(aMouse(nil), aKeyboard(object{"connected": false}))
	setup["gameProfile"] = object{"lighting": []object{{"id": basilisk, "uses": "own"}, {"id": blackwidow, "uses": "desktop"}}}
	setup["settings"] = object{awaySwitch: false}
	p := open(t, screen{setup: setup})
	p.devicesNow("while the keyboard is away", "KB7, G703, DisplayPad, X570 AORUS MASTER, Basilisk V3")
	p.visitTab("game:"+music, "")
	if rows := p.deviceRowsHere(); !strings.HasSuffix(rows, " / Basilisk V3 · Uses this profile's lighting / BlackWidow V4 · Uses Desktop's lighting") {
		t.Errorf("the rows of a game profile are %q", rows)
	}
	p.setFocus(keyed("gp:about:" + basilisk))
	p.forward(time.Second)
	same(t, "the explanation", p.say(".btip"), "The Basilisk V3 shows this profile's lighting when the profile is active.")
	p.visitTab("settings", "Settings:devices")
	card := `#main .field[data-place="` + blackwidow + `"]`
	same(t, "the card", p.say(card), "BlackWidow V4 / On / Razer BlackWidow V4 · keyboard")
	clicking(keyed("device:" + blackwidow))(p)
	same(t, "the card once it's off", p.say(card), "BlackWidow V4 / Off / Turned off. Commander doesn't look for the BlackWidow V4.")
	p.visitTab(basilisk, "")
	clicking(keyed("rename:" + basilisk))(p)
	p.js(`document.querySelector('[data-key="rename:`+basilisk+`:name"]').select(), 0`, nil)
	p.do("Input.insertText", object{"text": "My mouse"})
	p.press("Enter", 0)
	p.forward(time.Second)
	same(t, "the heading", p.say("#main h1"), "My mouse")
	same(t, "the line under it", p.say("#main .lead"), "Razer Basilisk V3 · mouse")
	p.away(basilisk)
	p.forward(time.Second)
	same(t, "the notice with the new name", p.seen().Notices, []string{"My mouse not connected."})
}

func (p *page) deviceContrast(theme string) {
	p.t.Helper()
	var faults []string
	p.js(`(function () {
		var pen = document.createElement("canvas").getContext("2d");
		function color(value) { pen.fillStyle = value; pen.fillRect(0, 0, 1, 1); return Array.from(pen.getImageData(0, 0, 1, 1).data).slice(0, 3); }
		function light(rgb) { return rgb.reduce(function (sum, v, i) { v /= 255; return sum + [0.2126, 0.7152, 0.0722][i] * (v <= 0.04045 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4)); }, 0); }
		var back = light(color(getComputedStyle(document.querySelector("#main .lstage")).backgroundColor));
		var out = testLayout.contrast().faults.filter(f => !/^sign of (mpic|nav-mark|problem-)/.test(f) && !/^sign of svg/.test(f));
		document.querySelectorAll("#main .mp-line, #main .mp-ring, #main .mp-body, #main .mp-seam, #main .mp-part:not(.mp-lit) .mp-edge, #main .mp-dot, #main .dvboard svg > rect, #main .mpproblem .nav-mark path, #main .mpproblem .ring").forEach(function (n) {
			var style = getComputedStyle(n), paint = n.matches(".mp-dot") || style.stroke === "none" && !n.matches(".ring") ? style.fill : n.matches(".ring") ? style.borderTopColor : style.stroke;
			var front = light(color(paint)), is = (Math.max(front, back) + 0.05) / (Math.min(front, back) + 0.05);
			if (is < 3) { out.push((n.getAttribute("class") || n.localName) + " " + paint + ": " + is); }
		});
		return out;
	}())`, &faults)
	for _, f := range faults {
		p.t.Errorf("%s: %s", theme, f)
	}
}

func TestDevicePageLayout(t *testing.T) {
	name, label := strings.Repeat("W", 32), strings.Repeat("Palm rest ", 6)+"side"
	product := strings.Repeat("Ultralight ", 5) + "Wireless "
	longZones := []object{{"id": "logo", "label": label}, {"id": "wheel", "label": strings.Repeat("W", 64)}, {"id": "strip", "label": "Light strip"}}
	devices := map[string]object{
		"mouse":                       aMouse(nil),
		"keyboard":                    aKeyboard(nil),
		"mouse with long names":       aMouse(object{"name": name, "product": product, "zones": longZones, "maker": strings.Repeat("Maker ", 10)}),
		"keyboard with long names":    aKeyboard(object{"name": name, "product": product}),
		"mouse with a long product":   aMouse(object{"product": product}),
		"held mouse with long names":  aMouse(object{"name": name, "zones": longZones, "connected": false, "held": true, "heldLines": []string{"Razer Synapse is controlling " + name + ".", "Close Razer Synapse to use " + name + " in Commander."}}),
		"mouse without a drawing":     aMouse(object{"zones": append([]object{{"id": "underglow", "label": label}}, longZones[1:]...)}),
		"keyboard that is away, long": aKeyboard(object{"name": name, "connected": false}),
	}
	type one struct {
		device object
		theme  string
	}
	cases := map[string]one{}
	for what, device := range devices {
		for _, theme := range themes {
			cases[what+" "+theme] = one{device, theme}
		}
	}
	each(t, cases, func(t *testing.T, c one) {
		p := devicePage(t, screen{theme: c.theme}, c.device)
		id := c.device["id"].(string)
		isHeld := c.device["held"] == true
		for _, size := range []struct{ width, height int }{{760, 940}, {1000, 940}, {1180, 940}} {
			p.resize(size.width, size.height)
			at := fmt.Sprintf("%s %d", t.Name(), size.width)
			p.layout(t, at)
			p.deviceContrast(c.theme)
			if isHeld {
				continue
			}
			clicking(keyed(id + ":game:" + music))(p)
			p.layout(t, at+" nothing set")
			p.deviceContrast(c.theme)
			clicking(keyed(id+":game:"+spaceTrader), keyed(id+":remove"))(p)
			p.layout(t, at+" removed")
			clicking(keyed(id + ":effect:off"))(p)
			p.layout(t, at+" off")
			p.deviceContrast(c.theme)
			clicking(saveDiscard)(p)
		}
		var edges []float64
		p.js(`["#main h1", "#main .chips", "#main .tabs", "#main .evpanel > .lstage", "#main .evdock"].map(s => Math.round(document.querySelector(s).getBoundingClientRect().left))
			.concat(["#main .tabs", "#main .evpanel > .lstage", "#main .evdock"].map(s => -Math.round(document.querySelector(s).getBoundingClientRect().right)))`, &edges)
		left, right := map[float64]bool{}, map[float64]bool{}
		for _, e := range edges {
			if e < 0 {
				right[e] = true
			} else {
				left[e] = true
			}
		}
		if len(left) != 1 || len(right) != 1 {
			t.Errorf("the edges are %v", edges)
		}
	})
}

func TestDevicePageInAContrastTheme(t *testing.T) {
	for name, device := range byName(map[string]object{"mouse": aMouse(nil), "keyboard": aKeyboard(nil)}) {
		p := devicePage(t, screen{}, device)
		p.do("Emulation.setEmulatedMedia", object{"features": []object{{"name": "forced-colors", "value": "active"}}})
		p.drawn()
		p.pluginFact("the lines in a contrast theme", `(all => all.length > 0 && all.every(n => getComputedStyle(n).stroke !== "none"))(Array.from(document.querySelectorAll("#main .mp-line, #main .mp-ring, #main .mp-edge, #main .dvboard svg")))`)
		p.layout(t, name+" in a contrast theme")
	}
}

func TestNoDeviceWithoutData(t *testing.T) {
	setup := everestSetup(nil)
	state := setup["state"].(object)
	state["devices"] = append(state["devices"].([]object), object{"id": "acme-lamp", "isNew": true, "name": "Lamp", "known": true, "connected": true})
	state["modules"] = append(state["modules"].([]object), object{"id": "acme-lamp", "isNew": true, "name": "Lamp", "product": "Lamp", "on": true, "renamed": false, "buttons": false, "lead": "A lamp"})
	p := open(t, screen{setup: setup})
	p.js(`(function () { var make = CommanderDevicePage.create; window.made = 0; CommanderDevicePage.create = function () { made += 1; return make.apply(this, arguments); }; }()), 0`, nil)
	pages := []string{"everest", "acme-lamp"}
	for _, at := range window {
		pages = append(pages, at.page)
	}
	for _, at := range pages {
		p.visitTab(at, "")
		p.pluginFact("nothing of a device that comes as data on "+at, `made === 0 && !document.querySelector(".dvstage, .dvboard")`)
	}
	same(t, "the devices", p.rowsOf("Devices"), deviceRows+", Lamp")
}
