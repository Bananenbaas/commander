// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

func init() {
	notCompared = append(notCompared, "TestControllerPage", "TestControllerPageWithoutLights", "TestControllerPageWhenNothingIsKnown", "TestControllerPageHeldByItsProgram",
		"TestControllerPageNeverSet", "TestControllerPageRemoved", "TestControllerPageLightsThatComeLater", "TestControllerPageLightsThatGo", "TestControllerPageFocusWhenLightsGo", "TestControllerPageLightsThatGoDuringASave", "TestControllerPageRemovedBeforeALateAnswer", "TestControllerPageCantBeSet", "TestControllerPageOnePart",
		"TestControllerPageAfterALateAnswer", "TestControllerPageOnlyReads", "TestControllerElsewhere", "TestControllerPageLayout", "TestControllerPageInAContrastTheme")
}

const (
	hub           = "nzxt-rgb-fan-controller"
	hubGames      = "Desktop / Space Trader / Deep Dive / Music / Lighting / "
	noLights      = "No lights connected"
	notSet        = "Not set by Commander"
	cantBeSet     = "Can't be set in Commander yet"
	noLightsOnHub = "No lights are connected to the RGB & Fan Controller. / To set lighting here, turn off your PC, then connect a light strip or a fan with lights to the RGB & Fan Controller."
)

func ofHub(key string) string { return keyed(hub + ":" + key) }

func rgb(n int, more object) object {
	out := object{"id": fmt.Sprintf("channel-%d", n), "label": fmt.Sprintf("RGB %d", n)}
	for key, v := range more {
		out[key] = v
	}
	return out
}

func sixChannels(empty, untried string) []object {
	var out []object
	for n := 1; n <= 6; n++ {
		more := object{}
		if strings.Contains(empty, fmt.Sprint(n)) {
			more["empty"] = true
		}
		if strings.Contains(untried, fmt.Sprint(n)) {
			more["untried"] = true
		}
		out = append(out, rgb(n, more))
	}
	return out
}

func threeAreSet() looks {
	return looks{"channel-1": shade("color", "#FF9A3D", 80), "channel-2": shade("color", "#3DDC84", 100), "channel-3": shade("off", "", 75)}
}

func aController(changes object) object {
	out := object{
		"id": hub, "maker": "NZXT", "product": "RGB & Fan Controller", "kind": "lighting_controller",
		"zones": sixChannels("456", "456"), "profiles": profilesWith(object{spaceTrader: threeAreSet()}),
	}
	for key, v := range changes {
		out[key] = v
	}
	return out
}

func heldByTheMaker(program, name string) object {
	return object{"connected": false, "held": true, "heldLines": []string{program + " is controlling " + name + ".", "Close " + program + " to use " + name + " in Commander."},
		"heldHelp": object{"name": "About " + program, "text": program + " keeps running after you close its window. To close it completely, right-click its icon in the system tray and select Exit."}}
}

func heldByCAM() object { return heldByTheMaker("NZXT CAM", "the RGB & Fan Controller") }

func withAll(device object, more object) object {
	for key, v := range more {
		device[key] = v
	}
	return device
}

func eightChannels(more object) object {
	name := strings.Repeat("W", 32)
	var zones []object
	set := looks{}
	for n := 1; n <= 8; n++ {
		zones = append(zones, rgb(n, object{"label": fmt.Sprintf("Channel %d", n)}))
		set[fmt.Sprintf("channel-%d", n)] = shade("color", "#FF9A3D", 80)
	}
	return aController(withAll(object{"id": comet, "maker": "Acme", "product": "Comet 8", "name": name, "zones": zones, "profiles": profilesWith(object{spaceTrader: set})}, more))
}

func (p *page) cardsAre(when string, want ...string) {
	p.t.Helper()
	same(p.t, "the cards "+when, p.cards(), want)
}

func TestControllerPage(t *testing.T) {
	p := devicePage(t, screen{width: 1180, height: 960}, aController(nil))
	same(t, "the heading", p.say("#main h1"), "RGB & Fan Controller")
	same(t, "the line under it", p.say("#main .lead"), "NZXT RGB & Fan Controller \u00b7 lighting controller")
	same(t, "the page", p.say("#main .dpage"), hubGames+
		"RGB 1 / One color / 80% / RGB 2 / One color / 100% / RGB 3 / Off / RGB 4 / No lights connected / RGB 5 / No lights connected / RGB 6 / No lights connected / "+
		"All parts / Remove lighting / Effect / One color / Off / One color / Color / Brightness / 80%")
	p.pluginFact("the empty channels can't be selected", `document.querySelectorAll("#main .mpfixedpart").length === 3 && !document.querySelector("#main .mpfixedpart button") &&
		Array.from(document.querySelectorAll("#main .mpfixedpart")).every(n => getComputedStyle(n).borderTopStyle === "dashed")`)
	p.pluginFact("three connectors take a click", `document.querySelectorAll("#main .cpstage .mp-hit").length === 3`)
	same(t, "the question marks", p.checkQuestionMarks(t, "the page"), 0)
	clicking(ofHub("zone:channel-3"))(p)
	same(t, "the name of the effects", p.named("#main .ltiles"), "RGB 3 Effect")
	p.pluginFact("only the card Effect for one that is off", `document.querySelectorAll("#main .evdock > .lsec").length === 1`)
	clicking(ofHub("effect:color"))(p)
	want := threeAreSet()
	want["channel-3"] = shade("color", "#00AAFF", 75)
	p.savesNow("a color", savedLook{hub, spaceTrader, want})
	same(t, "the note", p.say(deviceNote), "Saved to the RGB & Fan Controller.")
}

func TestControllerPageWithoutLights(t *testing.T) {
	nothing := object{"zones": sixChannels("123456", "456"), "profiles": profilesWith(nil)}
	for name, c := range byName(map[string]struct {
		more object
		says string
	}{
		"connected":     {object{}, noLightsOnHub},
		"not connected": {object{"connected": false}, "RGB & Fan Controller not connected."},
		"held":          {heldByCAM(), "NZXT CAM is controlling the RGB & Fan Controller. / Close NZXT CAM to use the RGB & Fan Controller in Commander. / ?"},
	}) {
		p := devicePage(t, screen{width: 1180, height: 960}, aController(withAll(object{"zones": nothing["zones"], "profiles": nothing["profiles"]}, c.more)))
		same(t, "the page, "+name, p.say("#main .dpage"), c.says)
		p.pluginFact("only the drawing, "+name, `document.querySelectorAll("#main .cpstage .mpic").length === 1 && !document.querySelector('#main .lpart, #main .chip, #main [role="tablist"], #main .ltile, #main .mp-hit, #main .cp-ring, #main .mp-line')`)
		p.resize(760, 940)
		same(t, "the page in a narrow window, "+name, p.say("#main .dpage"), c.says)
		p.pluginFact("no empty box, "+name, `document.querySelector("#main .lstage").getBoundingClientRect().height === 0`)
	}
	p := devicePage(t, screen{}, aController(withAll(object{"name": "My box"}, nothing)))
	same(t, "with a name of the user", p.say("#main .mpservice"), "No lights are connected to My box. / To set lighting here, turn off your PC, then connect a light strip or a fan with lights to My box.")
	p.pluginFact("the notice has no sign", `!document.querySelector("#main .mpservice .nav-mark")`)

	p = devicePage(t, screen{}, aController(nil))
	clicking(ofHub("effect:off"))(p)
	p.bar("before the lights go", deviceAsks)
	p.changeState(`s.units["` + hub + `"].zones.forEach(z => { z.empty = true; })`)
	p.bar("once nothing is left to set", "")
	p.changeState(`s.units["` + hub + `"].zones.forEach(z => { z.empty = false; })`)
	p.bar("once the lights are back", "")
}

func TestControllerPageWhenNothingIsKnown(t *testing.T) {
	p := devicePage(t, screen{width: 1180, height: 960}, aController(withAll(object{"zones": sixChannels("", "456"), "profiles": profilesWith(nil)}, heldByCAM())))
	var want []string
	for n := 1; n <= 6; n++ {
		says := notSet
		if n > 3 {
			says = cantBeSet
		}
		want = append(want, fmt.Sprintf("RGB %d / %s", n, says))
	}
	p.cardsAre("before the first answer", want...)
	if says := p.say("#main .dpage"); strings.Contains(strings.ToLower(says), "no lights") {
		t.Errorf("the page says %q", says)
	}
	p.isLocked("while NZXT CAM runs", true)
}

func TestControllerPageHeldByItsProgram(t *testing.T) {
	p := devicePage(t, screen{width: 1180, height: 1080}, aController(heldByCAM()))
	const lines = "NZXT CAM is controlling the RGB & Fan Controller. / Close NZXT CAM to use the RGB & Fan Controller in Commander."
	forms := p.noticeForms()
	if len(forms) != 1 || forms[0].Says != lines+" / ?" || forms[0].Sign != "triangle" || forms[0].Lines != 2 || forms[0].Place != "under the tabs" {
		t.Fatalf("the notices are %+v", forms)
	}
	same(t, "the sidebar", p.seen().Marks[hub], "alert: "+lines)
	same(t, "the explanation", p.explained(theHelp), "About NZXT CAM: NZXT CAM keeps running after you close its window. To close it completely, right-click its icon in the system tray and select Exit.")
	p.isLocked("the controls", true)
	p.cardsAre("while it's held", "RGB 1 / One color / 80%", "RGB 2 / One color / 100%", "RGB 3 / Off", "RGB 4 / "+noLights, "RGB 5 / "+noLights, "RGB 6 / "+noLights)
	p.changeState(`Object.assign(s.devices.find(d => d.id === "` + hub + `"), { connected: true, held: false })`)
	same(t, "the notices once it's free", p.seen().Notices, []string{})
	p.isLocked("once it's free", false)
}

func TestControllerPageNeverSet(t *testing.T) {
	desktop := looks{"channel-2": shade("color", "#00AAFF", 40)}
	each(t, map[string]struct {
		profiles object
		choose   []string
		line     string
		cards    []string
		want     looks
	}{
		"the first one": {nil, []string{"effect:color"}, nothingYet, []string{"RGB 1 / One color / 75%", "RGB 2 / " + notSet, "RGB 3 / " + notSet},
			looks{"channel-1": shade("color", "#00AAFF", 75)}},
		"off is a choice": {nil, []string{"zone:channel-2", "effect:off"}, nothingYet, []string{"RGB 1 / " + notSet, "RGB 2 / Off", "RGB 3 / " + notSet},
			looks{"channel-2": shade("off", "", 75)}},
		"beside one that is set": {object{spaceTrader: desktop}, []string{"zone:channel-3", "effect:off"}, "", []string{"RGB 1 / " + notSet, "RGB 2 / One color / 40%", "RGB 3 / Off"},
			looks{"channel-2": shade("color", "#00AAFF", 40), "channel-3": shade("off", "", 75)}},
		"from Desktop's": {object{"desktop": desktop, spaceTrader: nil}, []string{"effect:off"}, fromDesktop, []string{"RGB 1 / Off", "RGB 2 / One color / 40%", "RGB 3 / " + notSet},
			looks{"channel-1": shade("off", "", 75), "channel-2": shade("color", "#00AAFF", 40)}},
	}, func(t *testing.T, c struct {
		profiles object
		choose   []string
		line     string
		cards    []string
		want     looks
	}) {
		profiles := profilesWith(c.profiles)
		p := devicePage(t, screen{}, aController(object{"profiles": profiles}))
		if c.line != "" {
			same(t, "the line in Effect", p.say("#main .evdock .note"), c.line)
		}
		for _, key := range c.choose {
			if key == "effect:off" && c.line == "" {
				same(t, "the line at one that was never set", p.say("#main .evdock .note"), nothingYet)
				p.pluginFact("All parts stays", `!!document.querySelector("#main .lstage > .lstrip [data-key$=':remove']")`)
			}
			clicking(ofHub(key))(p)
		}
		p.bar("after the choice", deviceAsks)
		p.cardsAre("after the choice", append(slices.Clone(c.cards), "RGB 4 / "+noLights, "RGB 5 / "+noLights, "RGB 6 / "+noLights)...)
		p.savesNow("the choice", savedLook{hub, spaceTrader, c.want})
		p.bar("in the end", "")
		p.cardsAre("after the save", append(slices.Clone(c.cards), "RGB 4 / "+noLights, "RGB 5 / "+noLights, "RGB 6 / "+noLights)...)
	})
}

func TestControllerPageRemoved(t *testing.T) {
	p := devicePage(t, screen{}, aController(nil))
	clicking(ofHub("remove"))(p)
	p.cardsAre("after Remove lighting", "RGB 1 / "+notSet, "RGB 2 / "+notSet, "RGB 3 / "+notSet, "RGB 4 / "+noLights, "RGB 5 / "+noLights, "RGB 6 / "+noLights)
	clicking(ofHub("effect:color"))(p)
	p.setColor(ofHub("color"), "#ff9a3d")
	p.bar("one of them again", deviceAsks)
	p.savesNow("only that one", savedLook{hub, spaceTrader, looks{"channel-1": shade("color", "#FF9A3D", 75)}})
	p.bar("in the end", "")
	clicking(ofHub("remove"))(p)
	p.savesNow("the removal", savedLook{hub, spaceTrader, nil})
	same(t, "the line in Effect", p.say("#main .evdock .note"), nothingYet)
}

func TestControllerPageLightsThatComeLater(t *testing.T) {
	p := devicePage(t, screen{}, aController(object{"zones": sixChannels("456", "")}))
	p.fromNow()
	p.changeState(`delete s.units["` + hub + `"].zones[3].empty`)
	p.cardsAre("with lights on RGB 4", "RGB 1 / One color / 80%", "RGB 2 / One color / 100%", "RGB 3 / Off", "RGB 4 / "+notSet, "RGB 5 / "+noLights, "RGB 6 / "+noLights)
	p.bar("with lights on RGB 4", "")
	same(t, "the saves", p.unitSaves(), []savedLook{})
	clicking(ofHub("effect:off"))(p)
	want := threeAreSet()
	want["channel-1"] = shade("off", "#FF9A3D", 80)
	p.savesNow("another channel", savedLook{hub, spaceTrader, want})

	p = devicePage(t, screen{}, aController(object{"zones": sixChannels("56", "")}))
	clicking(ofHub("zone:channel-4"), ofHub("effect:color"))(p)
	want = threeAreSet()
	want["channel-4"] = shade("color", "#00AAFF", 75)
	p.savesNow("that channel", savedLook{hub, spaceTrader, want})
}

func TestControllerPageLightsThatGo(t *testing.T) {
	p := devicePage(t, screen{}, aController(nil))
	clicking(ofHub("zone:channel-2"), ofHub("effect:off"))(p)
	p.bar("before", deviceAsks)
	p.changeState(`s.units["` + hub + `"].zones[1].empty = true`)
	p.bar("once RGB 2 has no lights", "")
	same(t, "the selected one", p.say("#main .lpart.on .lpart-title"), "RGB 1")
	clicking(ofHub("effect:off"))(p)
	want := threeAreSet()
	want["channel-1"] = shade("off", "#FF9A3D", 80)
	p.savesNow("RGB 2 keeps its color", savedLook{hub, spaceTrader, want})
	p.changeState(`delete s.units["` + hub + `"].zones[1].empty`)
	same(t, "RGB 2 with its lights back", p.cards()[1], "RGB 2 / One color / 100%")
}

func TestControllerPageFocusWhenLightsGo(t *testing.T) {
	allGo := `s.units["` + hub + `"].zones.forEach(z => { z.empty = true; })`
	for _, c := range []struct{ on, change, want string }{
		{hub + ":effect:off", allGo, "nav:" + hub},
		{hub + ":zone:channel-1", allGo, "nav:" + hub},
		{"tab:" + hub + ":lighting", allGo, "nav:" + hub},
		{"rename:" + hub, allGo, "rename:" + hub},
		{hub + ":zone:channel-2", `s.units["` + hub + `"].zones[1].empty = true`, "tab:" + hub + ":lighting"},
	} {
		p := devicePage(t, screen{}, aController(nil))
		p.setFocus(keyed(c.on))
		p.changeState(c.change)
		p.focus("on "+c.on+" once "+c.change, c.want)
		p.changeState(`s.units["` + hub + `"].zones.forEach(z => { z.empty = false; })`)
		p.focus("on "+c.on+" once the lights are back", c.want)
	}
}

func TestControllerPageLightsThatGoDuringASave(t *testing.T) {
	blue := shade("color", "#00AAFF", 75)
	one := looks{"channel-1": shade("color", "#FF9A3D", 80)}
	both := looks{"channel-1": shade("color", "#FF9A3D", 80), "channel-3": blue}
	threeWithBlue := threeAreSet()
	threeWithBlue["channel-3"] = blue
	each(t, map[string]struct {
		profiles, zones object
		sent            looks
	}{
		"nothing was set":       {nil, object{"zones": sixChannels("456", "456")}, looks{"channel-3": blue}},
		"another one was set":   {object{spaceTrader: one}, object{"zones": sixChannels("456", "456")}, both},
		"it was off":            {object{spaceTrader: threeAreSet()}, object{"zones": sixChannels("456", "456")}, threeWithBlue},
		"the only one with any": {object{spaceTrader: one}, object{"zones": sixChannels("12456", "456")}, both},
	}, func(t *testing.T, c struct {
		profiles, zones object
		sent            looks
	}) {
		p := devicePage(t, screen{}, aController(withAll(object{"profiles": profilesWith(c.profiles)}, c.zones)))
		clicking(ofHub("zone:channel-3"))(p)
		clicking(ofHub("effect:color"))(p)
		p.next(unitLighting, object{"wait": true})
		p.savesNow("the color", savedLook{hub, spaceTrader, c.sent})
		p.changeState(`s.units["` + hub + `"].zones[2].empty = true`)
		p.release(unitLighting, 1)
		p.forward(time.Second)
		p.bar("after the answer", "")
		p.fromNow()
		p.changeState(`delete s.units["` + hub + `"].zones[2].empty; s.units["` + hub + `"].profiles["` + spaceTrader + `"] = ` + text(t, c.sent))
		p.bar("with the lights back", "")
		same(t, "RGB 3 with its lights back", p.cards()[2], "RGB 3 / One color / 75%")
		same(t, "the saves after it", p.unitSaves(), []savedLook{})
	})
}

func TestControllerPageRemovedBeforeALateAnswer(t *testing.T) {
	p := devicePage(t, screen{}, aController(object{"profiles": profilesWith(object{spaceTrader: looks{"channel-3": shade("off", "", 75)}})}))
	clicking(ofHub("zone:channel-3"), ofHub("effect:color"))(p)
	p.givesUpOn(unitLighting, clicking(saveButton))
	clicking(ofHub("remove"))(p)
	p.changeState(`s.units["` + hub + `"].zones[2].empty = true`)
	p.answersAll(unitLighting)
	p.bar("after the answer", deviceAsks)
	p.savesNow("the removal", savedLook{hub, spaceTrader, nil})
	p.bar("in the end", "")
}

func TestControllerPageCantBeSet(t *testing.T) {
	p := devicePage(t, screen{width: 1180, height: 960}, aController(object{"zones": sixChannels("56", "456")}))
	p.cardsAre("with lights on one that can't be set", "RGB 1 / One color / 80%", "RGB 2 / One color / 100%", "RGB 3 / Off", "RGB 4 / "+cantBeSet, "RGB 5 / "+noLights, "RGB 6 / "+noLights)
	p.pluginFact("its card has no button and its connector no click", `!document.querySelector('#main [data-key="`+hub+`:zone:channel-4"]') && document.querySelectorAll("#main .cpstage .mp-hit").length === 3 &&
		document.querySelectorAll("#main .cp-open").length === 2 && document.querySelectorAll("#main .mp-line").length === 4`)
	clicking(ofHub("effect:off"))(p)
	want := threeAreSet()
	want["channel-1"] = shade("off", "#FF9A3D", 80)
	p.savesNow("a change beside it", savedLook{hub, spaceTrader, want})

	p = devicePage(t, screen{width: 1180, height: 960}, aController(object{"zones": sixChannels("12356", "456"), "profiles": profilesWith(nil)}))
	p.cardsAre("with lights only there", "RGB 1 / "+noLights, "RGB 2 / "+noLights, "RGB 3 / "+noLights, "RGB 4 / "+cantBeSet, "RGB 5 / "+noLights, "RGB 6 / "+noLights)
	p.pluginFact("nothing to set, and no notice", `!document.querySelector('#main .mpservice, #main .chip, #main [role="tablist"], #main .ltile, #main .lpart button, #main .cp-ring')`)
}

func TestControllerPageOnePart(t *testing.T) {
	p := devicePage(t, screen{width: 1180, height: 960}, aController(object{"zones": []object{rgb(1, nil)}, "profiles": profilesWith(object{spaceTrader: looks{"channel-1": shade("color", "#FF9A3D", 80)}})}))
	same(t, "the page", p.say("#main .dpage"), hubGames+"RGB 1 / One color / 80% / Effect / One color / Off / Remove lighting / One color / Color / Brightness / 80%")
	clicking(ofHub("remove"))(p)
	p.focus("after Remove lighting", hub+":effect:color")
	p.savesNow("the removal", savedLook{hub, spaceTrader, nil})
}

func TestControllerPageAfterALateAnswer(t *testing.T) {
	p := devicePage(t, screen{}, aController(nil))
	clicking(ofHub("effect:off"))(p)
	p.givesUpOn(unitLighting, clicking(saveButton))
	clicking(ofHub("remove"), ofHub("effect:color"))(p)
	p.answersAll(unitLighting)
	p.bar("after the answer", deviceAsks)
	p.cardsAre("after the answer", "RGB 1 / One color / 75%", "RGB 2 / "+notSet, "RGB 3 / "+notSet, "RGB 4 / "+noLights, "RGB 5 / "+noLights, "RGB 6 / "+noLights)
	p.savesNow("what is left", savedLook{hub, spaceTrader, looks{"channel-1": shade("color", "#00AAFF", 75)}})
	p.bar("in the end", "")
}

func TestControllerPageOnlyReads(t *testing.T) {
	p := devicePage(t, screen{}, aController(object{"readOnly": true, "firmware": "1.8.0", "zones": []object{}, "profiles": object{}, "active": ""}))
	same(t, "the page", p.say("#main .dpage"), "Commander can read the RGB & Fan Controller, but can't change its settings yet. / ?")
	p.pluginFact("only the notice", `document.querySelectorAll("#main .dpage > * > *").length === 1`)
}

func TestControllerElsewhere(t *testing.T) {
	setup := unitSetup(aController(nil))
	setup["gameProfile"] = object{"lighting": []object{{"id": hub, "uses": "own"}}}
	p := open(t, screen{setup: setup})
	p.visitTab("game:"+music, "")
	if rows := p.deviceRowsHere(); !strings.HasSuffix(rows, " / RGB & Fan Controller \u00b7 Uses this profile's lighting") {
		t.Errorf("the rows of a game profile are %q", rows)
	}
	p.setFocus(keyed("gp:about:" + hub))
	p.forward(time.Second)
	same(t, "the explanation", p.say(".btip"), "The RGB & Fan Controller shows this profile's lighting when the profile is active.")
	p.visitTab("settings", "Settings:devices")
	same(t, "the card", p.say(`#main .field[data-place="`+hub+`"]`), "RGB & Fan Controller / On / NZXT RGB & Fan Controller \u00b7 lighting controller")
}

func (p *page) controllerContrast(theme string) {
	p.t.Helper()
	p.deviceContrast(theme)
	p.controllerColors(theme)
}

func (p *page) controllerColors(when string) {
	p.t.Helper()
	var faults []string
	p.js(`(function () {
		var pen = document.createElement("canvas").getContext("2d");
		function color(value) { pen.clearRect(0, 0, 1, 1); pen.fillStyle = value; pen.fillRect(0, 0, 1, 1); return Array.from(pen.getImageData(0, 0, 1, 1).data).slice(0, 3); }
		function light(rgb) { return rgb.reduce(function (sum, v, i) { v /= 255; return sum + [0.2126, 0.7152, 0.0722][i] * (v <= 0.04045 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4)); }, 0); }
		var back = light(color(getComputedStyle(document.querySelector("#main .lstage")).backgroundColor)), out = [];
		function check(selector, of, least) {
			document.querySelectorAll(selector).forEach(function (n) {
				var value = getComputedStyle(n)[of], front = light(color(value)), is = (Math.max(front, back) + 0.05) / (Math.min(front, back) + 0.05);
				if (is < least) { out.push(selector + " " + value + ": " + is); }
			});
		}
		check("#main .cp-num", "fill", 4.5);
		check("#main .mpfixedpart .lpart-title, #main .mpfixedpart .lpart-text", "color", 4.5);
		check("#main .mpfixedpart", "borderTopColor", 3);
		check("#main .cpstage .mb-edge, #main .cp-open, #main .cp-pin, #main .cpstage .mp-body", "stroke", 3);
		check("#main .cp-ring", "fill", 3);
		return out;
	}())`, &faults)
	for _, f := range faults {
		p.t.Errorf("%s: %s", when, f)
	}
}

func channelsOf(n int) object {
	return aController(object{"zones": sixChannels("", "")[:n]})
}

func TestControllerPageLayout(t *testing.T) {
	name := strings.Repeat("W", 32)
	devices := map[string]object{
		"six channels":          aController(nil),
		"held":                  aController(heldByCAM()),
		"no lights":             aController(object{"zones": sixChannels("123456", "456")}),
		"no lights, long":       aController(object{"name": name, "zones": sixChannels("123456", "")}),
		"never set":             aController(object{"zones": sixChannels("6", "5"), "profiles": profilesWith(nil)}),
		"can't be set":          aController(object{"zones": sixChannels("", "456")}),
		"one channel":           channelsOf(1),
		"three channels":        channelsOf(3),
		"four channels":         channelsOf(4),
		"five channels":         channelsOf(5),
		"eight channels":        eightChannels(nil),
		"eight channels, unset": eightChannels(object{"profiles": profilesWith(nil)}),
		"eight channels, held":  eightChannels(heldByTheMaker("Acme Studio", name)),
		"a label of 64 letters": aController(object{"zones": []object{rgb(1, object{"label": strings.Repeat("W", 64)}), rgb(2, object{"label": strings.Repeat("W", 64), "empty": true})}}),
		"only reads":            aController(object{"readOnly": true, "zones": []object{}, "profiles": object{}, "active": ""}),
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
		for _, width := range []int{760, 848, 870, 880, 1180} {
			p.resize(width, 960)
			p.pointAway()
			at := fmt.Sprintf("%s %d", t.Name(), width)
			p.layout(t, at)
			p.noticeContrast(c.theme)
			if c.device["readOnly"] != true {
				p.controllerContrast(c.theme)
			}
			p.pluginFact("no sideways scroll at "+at, `document.documentElement.scrollWidth <= innerWidth && document.getElementById("main").scrollWidth <= document.getElementById("main").clientWidth`)
			var cut []string
			p.js(`Array.from(document.querySelectorAll("#main .lpart-text")).filter(n => n.scrollWidth > n.clientWidth).map(n => n.textContent)`, &cut)
			same(t, "the texts that are cut at "+at, cut, []string{})
			var left, right []float64
			p.js(`Array.from(document.querySelectorAll("#main h1, #main .chips, #main .tabs, #main .evpanel > *")).map(n => n.getBoundingClientRect()).filter(r => r.width).map(r => Math.round(r.left))`, &left)
			p.js(`Array.from(document.querySelectorAll("#main .tabs, #main .evpanel > *")).map(n => n.getBoundingClientRect()).filter(r => r.width).map(r => Math.round(r.right))`, &right)
			slices.Sort(left)
			slices.Sort(right)
			if len(slices.Compact(left)) != 1 || len(slices.Compact(right)) != 1 {
				t.Errorf("%s: the edges are %v and %v", at, left, right)
			}
			var bent int
			p.js(`Array.from(document.querySelectorAll("#main .mp-line")).map(n => n.getAttribute("d").match(/^M\S+ (\S+)H\S+L\S+ (\S+)$/)).filter(is => !is || Math.abs(is[1] - is[2]) > 0.6).length`, &bent)
			same(t, "the lines that aren't straight at "+at, bent, 0)
			if c.device["readOnly"] != true {
				p.pluginFact("the drawing or the list at "+at, fmt.Sprintf(`!!document.querySelector("#main .mpic") === %v || document.querySelectorAll("#main .lpart").length < 5`, width > 870))
			}
		}
	})
}

func TestControllerPageInAContrastTheme(t *testing.T) {
	for _, theme := range themes {
		p := devicePage(t, screen{theme: theme}, aController(nil))
		for _, contrast := range themes {
			p.do("Emulation.setEmulatedMedia", object{"features": []object{{"name": "forced-colors", "value": "active"}, {"name": "prefers-color-scheme", "value": contrast}}})
			p.drawn()
			when := theme + " in a " + contrast + " contrast theme"
			p.pluginFact("the lines, "+when, `(all => all.length > 9 && all.every(n => getComputedStyle(n).stroke !== "none"))(Array.from(document.querySelectorAll("#main .mp-line, #main .mb-edge, #main .cp-open, #main .cp-pin, #main .cpstage .mp-body")))`)
			p.controllerColors(when)
			p.layout(t, "a controller, "+when)
		}
	}
}
