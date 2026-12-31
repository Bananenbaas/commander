// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"encoding/json"
	"fmt"
	"maps"
	"strings"
	"testing"
	"time"
)

func init() {
	notCompared = append(notCompared, "TestDevicePageParts", "TestDevicePageSaves", "TestDevicePageNotes", "TestDevicePageAfterALateAnswer", "TestDevicePageProfiles",
		"TestDevicePageFirstChoice", "TestDevicePageOffKeepsTheColor", "TestDevicePageChangesNothingTwice", "TestDevicePageKeyboardUse", "TestDevicePageRemoveLighting")
}

const (
	basilisk     = "razer-basilisk-v3"
	blackwidow   = "razer-blackwidow-v4"
	comet        = "acme-comet"
	viper        = "razer-viper-v2-pro"
	spaceTrader  = "profiles/space-trader.toml"
	music        = "profiles/music.toml"
	deviceNote   = "#main .evpanel > .note"
	deviceAsks   = "You have unsaved changes in Lighting. / Save / Discard"
	fromDesktop  = "This profile uses Desktop's lighting. Choose an effect to give it its own."
	nothingYet   = "You haven't set any lighting here yet. Choose an effect to start."
	unitLighting = "saveUnitLighting"
)

type lightLook struct {
	Effect     string   `json:"effect"`
	Colors     []string `json:"colors"`
	Brightness int      `json:"brightness"`
}

func shade(effect, color string, brightness int) lightLook {
	out := lightLook{Effect: effect, Colors: []string{}, Brightness: brightness}
	if color != "" {
		out.Colors = append(out.Colors, color)
	}
	return out
}

type looks map[string]lightLook

func profilesWith(changes object) object {
	out := object{"desktop": nil, spaceTrader: nil, "profiles/deep-dive.toml": nil, music: nil}
	maps.Copy(out, changes)
	return out
}

func aMouse(changes object) object {
	out := object{
		"id": basilisk, "maker": "Razer", "product": "Basilisk V3", "kind": "mouse",
		"zones": []object{{"id": "logo", "label": "Logo"}, {"id": "wheel", "label": "Scroll wheel"}, {"id": "strip", "label": "Light strip"}},
		"profiles": profilesWith(object{spaceTrader: looks{
			"logo": shade("color", "#FF9A3D", 80), "wheel": shade("color", "#3DDC84", 100), "strip": shade("off", "#FF3D9A", 40),
		}}),
	}
	maps.Copy(out, changes)
	return out
}

func aKeyboard(changes object) object {
	out := object{
		"id": blackwidow, "maker": "Razer", "product": "BlackWidow V4", "kind": "keyboard",
		"zones":    []object{{"id": "keys", "label": "Keys"}},
		"profiles": profilesWith(object{spaceTrader: looks{"keys": shade("color", "#FF9A3D", 75)}}),
	}
	maps.Copy(out, changes)
	return out
}

func aReader(changes object) object {
	out := object{
		"id": viper, "maker": "Razer", "product": "Viper V2 Pro", "kind": "mouse", "wireless": true, "battery": "82%",
		"readOnly": true, "firmware": "1.04", "reportRate": 1000, "zones": []object{}, "profiles": object{}, "active": "",
	}
	maps.Copy(out, changes)
	return out
}

func unitSetup(list ...object) object {
	devices, modules, units := []object{}, []object{}, object{}
	for _, u := range list {
		id, product := u["id"].(string), u["product"].(string)
		name, renamed := u["name"].(string)
		if !renamed {
			name = product
		}
		on, given := u["connected"].(bool)
		on = on || !given
		d := object{"id": id, "isNew": true, "name": name, "known": true, "connected": on,
			"status": map[bool]string{true: "connected", false: "not connected"}[on], "tone": map[bool]string{true: "ok", false: "warm"}[on]}
		for _, key := range []string{"held", "heldLines", "heldHelp", "refused", "unanswered", "failed", "missing", "battery"} {
			if v, ok := u[key]; ok {
				d[key] = v
			}
		}
		devices = append(devices, d)
		modules = append(modules, object{"id": id, "isNew": true, "name": name, "product": product, "on": true, "renamed": renamed, "buttons": false,
			"lead": fmt.Sprintf("%s %s · %s%s", u["maker"], product, map[bool]string{true: "wireless "}[u["wireless"] == true], strings.ReplaceAll(u["kind"].(string), "_", " "))})
		unit := object{"kind": u["kind"], "zones": u["zones"], "profiles": u["profiles"], "active": spaceTrader, "loadError": "",
			"effects": []object{{"id": "color", "colors": 1, "brightness": true}, {"id": "off", "colors": 0, "brightness": false}}}
		for _, key := range []string{"active", "loadError", "readOnly", "firmware", "reportRate"} {
			if v, ok := u[key]; ok {
				unit[key] = v
			}
		}
		units[id] = unit
	}
	return object{"state": object{"devices": devices, "modules": modules, "units": units}}
}

func devicePage(t *testing.T, s screen, list ...object) *page {
	t.Helper()
	s.setup = unitSetup(list...)
	p := open(t, s)
	p.visitTab(list[0]["id"].(string), "")
	p.drawn()
	return p
}

func ofMouse(key string) string { return keyed(basilisk + ":" + key) }

func ofKeyboard(key string) string { return keyed(blackwidow + ":" + key) }

func (p *page) setColor(selector, color string) {
	p.t.Helper()
	p.js(`(function (n) { n.value = `+text(p.t, color)+`; n.dispatchEvent(new Event("change", { bubbles: true })); }(document.querySelector(`+text(p.t, selector)+`))), 0`, nil)
	p.forward(time.Second)
}

func (p *page) changeState(change string) {
	p.t.Helper()
	p.js(`standIn.emit("state", (function (s) { `+change+`; return s; }(standIn.state())))`, nil)
	p.forward(time.Second)
}

type savedLook struct {
	Device, Profile string
	Lighting        looks
}

func (p *page) unitSaves() []savedLook {
	p.t.Helper()
	out := []savedLook{}
	for _, c := range p.asked(unitLighting) {
		var one savedLook
		if err := json.Unmarshal([]byte(strings.TrimPrefix(c, unitLighting+" ")), &one); err != nil {
			p.t.Fatal(err)
		}
		out = append(out, one)
	}
	return out
}

func (p *page) savesNow(what string, want ...savedLook) {
	p.t.Helper()
	p.fromNow()
	clicking(saveButton)(p)
	same(p.t, "the saves of "+what, p.unitSaves(), want)
}

func (p *page) cards() []string {
	p.t.Helper()
	var out []string
	p.js(`Array.from(document.querySelectorAll("#main .mbstage .lpart")).map(testPage.say)`, &out)
	return out
}

func TestDevicePageParts(t *testing.T) {
	const profiles = "Desktop / Space Trader / Deep Dive / Music / Lighting / "
	each(t, map[string]struct {
		device           object
		name, lead, says string
		drawing          string
	}{
		"mouse": {aMouse(nil), "Basilisk V3", "Razer Basilisk V3 · mouse", profiles + "Logo / One color / 80% / Scroll wheel / One color / 100% / Light strip / Off / All parts / Remove lighting / " +
			"Effect / One color / Off / One color / Color / Brightness / 80%", ".mbstage .mpic"},
		"keyboard": {aKeyboard(nil), "BlackWidow V4", "Razer BlackWidow V4 · keyboard", profiles + "Brightness / 75% / Effect / One color / Off / Remove lighting / One color / Color", ".dvboard svg[role=img]"},
		"keyboard of another maker": {aKeyboard(object{"id": comet, "maker": "Acme", "product": "Comet"}), "Comet", "Acme Comet · keyboard",
			profiles + "Brightness / 75% / Effect / One color / Off / Remove lighting / One color / Color", ".dvboard svg[role=img]"},
	}, func(t *testing.T, c struct {
		device           object
		name, lead, says string
		drawing          string
	}) {
		p := devicePage(t, screen{}, c.device)
		same(t, "the heading", p.say("#main h1"), c.name)
		same(t, "the line under it", p.say("#main .lead"), c.lead)
		same(t, "the row", p.profileRow(), []string{"Desktop", "Space Trader now shown", "Deep Dive", "Music"})
		same(t, "the page", p.say("#main .dpage"), c.says)
		p.pluginFact("the drawing", `document.querySelectorAll("#main `+c.drawing+`").length === 1`)
		same(t, "the question marks", p.checkQuestionMarks(t, c.name), 0)
		var unnamed []string
		p.js("testLayout.unlabeled()", &unnamed)
		same(t, "the fields without a name", unnamed, []string{})
		same(t, "the name of the row of tabs", p.attribute(`#main [role="tablist"]`, "aria-label"), c.name)
		p.pluginFact("the panel belongs to the tab", `(function (n) { return n.getAttribute("role") === "tabpanel" && document.getElementById(n.getAttribute("aria-labelledby")).textContent === "Lighting" &&
			document.getElementById(document.querySelector('#main [role="tab"]').getAttribute("aria-controls")) === n; }(document.querySelector("#main .evpanel")))`)
	})
}

func (p *page) named(selector string) string {
	p.t.Helper()
	var out string
	p.js(`document.querySelector(`+text(p.t, selector)+`).getAttribute("aria-labelledby").split(" ").map(id => document.getElementById(id).textContent).join(" ")`, &out)
	return out
}

func (p *page) described(selector string) string {
	p.t.Helper()
	var out string
	p.js(`(function (id) { return id ? document.getElementById(id).textContent : ""; }(document.querySelector(`+text(p.t, selector)+`).getAttribute("aria-describedby")))`, &out)
	return out
}

func TestDevicePageSaves(t *testing.T) {
	start := looks{"logo": shade("color", "#FF9A3D", 80), "wheel": shade("color", "#3DDC84", 100), "strip": shade("off", "#FF3D9A", 40)}
	changed := func(zone string, l lightLook) looks {
		out := maps.Clone(start)
		out[zone] = l
		return out
	}
	each(t, map[string]struct {
		change func(*page)
		want   looks
		cards  []string
	}{
		"a color":      {func(p *page) { p.setColor(ofMouse("color"), "#00ff00") }, changed("logo", shade("color", "#00FF00", 80)), []string{"Logo / One color / 80%", "Scroll wheel / One color / 100%", "Light strip / Off"}},
		"a brightness": {nudging(ofMouse("brightness")), changed("logo", shade("color", "#FF9A3D", 79)), []string{"Logo / One color / 79%", "Scroll wheel / One color / 100%", "Light strip / Off"}},
		"the least":    {func(p *page) { p.setFocus(ofMouse("brightness")); p.press("Home", 0) }, changed("logo", shade("color", "#FF9A3D", 1)), []string{"Logo / One color / 1%", "Scroll wheel / One color / 100%", "Light strip / Off"}},
		"off":          {clicking(ofMouse("effect:off")), changed("logo", shade("off", "#FF9A3D", 80)), []string{"Logo / Off", "Scroll wheel / One color / 100%", "Light strip / Off"}},
		"another part": {clicking(ofMouse("zone:strip"), ofMouse("effect:color")), changed("strip", shade("color", "#FF3D9A", 40)), []string{"Logo / One color / 80%", "Scroll wheel / One color / 100%", "Light strip / One color / 40%"}},
		"removed":      {clicking(ofMouse("remove")), nil, []string{"Logo / Not set by Commander", "Scroll wheel / Not set by Commander", "Light strip / Not set by Commander"}},
	}, func(t *testing.T, c struct {
		change func(*page)
		want   looks
		cards  []string
	}) {
		p := devicePage(t, screen{}, aMouse(nil))
		c.change(p)
		p.forward(time.Second)
		p.bar("after the change", deviceAsks)
		same(t, "the cards", p.cards(), c.cards)
		p.savesNow("the change", savedLook{basilisk, spaceTrader, c.want})
		p.bar("after the save", "")
		same(t, "the note", p.say(deviceNote), "Saved to the Basilisk V3.")
		same(t, "the cards after the save", p.cards(), c.cards)
	})
	t.Run("a keyboard", func(t *testing.T) {
		p := devicePage(t, screen{}, aKeyboard(nil))
		p.nudge(ofKeyboard("brightness"))
		p.pluginFact("the picture follows", `document.querySelector("#main .evkeys").getAttribute("opacity") === String(0.22 + 0.78 * 74 / 100)`)
		p.forward(time.Second)
		p.savesNow("a brightness", savedLook{blackwidow, spaceTrader, looks{"keys": shade("color", "#FF9A3D", 74)}})
		same(t, "the note", p.say(deviceNote), "Saved to the BlackWidow V4.")
	})
}

func TestDevicePageNotes(t *testing.T) {
	each(t, map[string]struct {
		device, plan object
		note, err    string
	}{
		"sent":                     {nil, nil, "Saved to the Basilisk V3.", ""},
		"another profile active":   {nil, object{"change": object{"sent": false}}, "Saved.", ""},
		"away":                     {object{"connected": false}, object{"change": object{"sent": false, "connected": false}}, "Saved. The Basilisk V3 will get your changes when you connect it.", ""},
		"not responding":           {object{"connected": false, "unanswered": true}, object{"change": object{"sent": false, "connected": false}}, "Saved.", ""},
		"the drive is full":        {nil, object{"file": "save.failed"}, "", "Could not save. The drive is full."},
		"held without a name":      {object{"connected": false, "failed": true}, object{"file": "save.failed", "change": object{"error": "The reason is in the log."}}, "", "Could not save. The reason is in the log."},
		"an error of Commander's":  {nil, object{"error": "saveUnitLighting: something broke"}, "", "Could not save. Something broke."},
		"held after it was stored": {nil, object{"change": object{"sent": false, "connected": false, "held": true}}, "", ""},
	}, func(t *testing.T, c struct {
		device, plan object
		note, err    string
	}) {
		p := devicePage(t, screen{}, aMouse(c.device))
		p.nudge(ofMouse("brightness"))
		p.forward(time.Second)
		if c.plan != nil {
			p.next(unitLighting, c.plan)
		}
		clicking(saveButton)(p)
		if c.err != "" {
			same(t, "the errors", p.seen().Errors, []string{c.err})
			p.bar("after a failed save", deviceAsks)
			same(t, "the change that is kept", p.cards()[0], "Logo / One color / 79%")
			clicking(saveButton)(p)
			same(t, "the errors after the next save", p.seen().Errors, []string{})
		} else {
			same(t, "the note", p.say(deviceNote), c.note)
		}
		p.bar("in the end", "")
	})
	t.Run("told to a screen reader once", func(t *testing.T) {
		p := devicePage(t, screen{}, aMouse(nil))
		writes := func() (n int) {
			p.js("window.noteWrites", &n)
			return n
		}
		p.js(`window.noteWrites = 0, new MutationObserver(function (all) { window.noteWrites += all.length; }).observe(document.querySelector("`+deviceNote+`[aria-live]"), { subtree: true, childList: true, characterData: true }), 0`, nil)
		p.nudge(ofMouse("brightness"))
		p.forward(time.Second)
		clicking(saveButton)(p)
		same(t, "the note", p.say(deviceNote), "Saved to the Basilisk V3.")
		same(t, "the writes of a save", writes(), 1)
		clicking(ofMouse("zone:wheel"))(p)
		same(t, "the writes after another part", writes(), 1)
		p.changeState(`s.devices.find(d => d.id === "` + basilisk + `").battery = "80%"`)
		same(t, "the writes after another state", writes(), 1)
		same(t, "the note that stays", p.say(deviceNote), "Saved to the Basilisk V3.")
		p.nudge(ofMouse("brightness"))
		p.forward(time.Second)
		same(t, "the note after a change", p.say(deviceNote), "")
	})
	t.Run("once it's connected", func(t *testing.T) {
		p := devicePage(t, screen{}, aMouse(object{"connected": false}))
		p.nudge(ofMouse("brightness"))
		p.next(unitLighting, object{"change": object{"sent": false, "connected": false}})
		clicking(saveButton)(p)
		if p.say(deviceNote) == "" {
			t.Fatal("there is no note")
		}
		p.away()
		p.forward(time.Second)
		same(t, "the note", p.say(deviceNote), "")
	})
}

func TestDevicePageAfterALateAnswer(t *testing.T) {
	silent := func(t *testing.T) *page {
		p := devicePage(t, screen{}, aMouse(nil))
		p.setColor(ofMouse("color"), "#00ff00")
		p.givesUpOn(unitLighting, clicking(saveButton))
		same(t, "the errors while Commander is silent", p.seen().Errors, []string{noSign, silentSave})
		return p
	}
	want := looks{"logo": shade("color", "#00FF00", 80), "wheel": shade("color", "#3DDC84", 100), "strip": shade("off", "#FF3D9A", 40)}
	each(t, map[string]struct {
		another func(*page)
		left    looks
	}{
		"nothing else":          {func(*page) {}, nil},
		"the same part":         {nudging(ofMouse("brightness")), looks{"logo": shade("color", "#00FF00", 79), "wheel": want["wheel"], "strip": want["strip"]}},
		"another part":          {clicking(ofMouse("zone:strip"), ofMouse("effect:color")), looks{"logo": want["logo"], "wheel": want["wheel"], "strip": shade("color", "#FF3D9A", 40)}},
		"the lighting is taken": {clicking(ofMouse("remove")), looks{}},
	}, func(t *testing.T, c struct {
		another func(*page)
		left    looks
	}) {
		p := silent(t)
		c.another(p)
		p.forward(time.Second)
		p.answersAll(unitLighting)
		same(t, "the errors after the answer", p.seen().Errors, []string{})
		if c.left == nil {
			p.bar("after the answer", "")
			same(t, "the note", p.say(deviceNote), "Saved to the Basilisk V3.")
			return
		}
		p.bar("after the answer", deviceAsks)
		same(t, "the note", p.say(deviceNote), "")
		if len(c.left) == 0 {
			c.left = nil
		}
		p.savesNow("what is left", savedLook{basilisk, spaceTrader, c.left})
		p.bar("in the end", "")
	})
	t.Run("lighting chosen after it was taken away", func(t *testing.T) {
		p := devicePage(t, screen{}, aMouse(nil))
		clicking(ofMouse("remove"))(p)
		p.givesUpOn(unitLighting, clicking(saveButton))
		clicking(ofMouse("effect:off"))(p)
		p.answersAll(unitLighting)
		p.bar("after the answer", deviceAsks)
		p.savesNow("what is left", savedLook{basilisk, spaceTrader, looks{"logo": shade("off", "", 75), "wheel": shade("off", "", 75), "strip": shade("off", "", 75)}})
	})
	t.Run("discarded before it", func(t *testing.T) {
		p := silent(t)
		clicking(saveDiscard)(p)
		same(t, "the color after Discard", p.value(ofMouse("color")), "#ff9a3d")
		p.answersAll(unitLighting)
		p.bar("after the answer", "")
		same(t, "the errors", p.seen().Errors, []string{})
		same(t, "the color", p.value(ofMouse("color")), "#00ff00")
	})
}

func TestDevicePageProfiles(t *testing.T) {
	desktop := looks{"logo": shade("color", "#00AAFF", 40), "wheel": shade("off", "", 75), "strip": shade("color", "#FF3D3D", 60)}
	p := devicePage(t, screen{}, aMouse(object{"profiles": profilesWith(object{"desktop": desktop, spaceTrader: looks{
		"logo": shade("color", "#FF9A3D", 80), "wheel": shade("off", "", 75), "strip": shade("off", "", 75),
	}})}))
	const own, none = `document.querySelectorAll('#main .ltile[aria-pressed="true"]').length === 1 && !!document.querySelector('#main [data-key$=":remove"]')`,
		`!document.querySelector('#main .ltile[aria-pressed="true"]') && !document.querySelector('#main [data-key$=":remove"], #main .lcolor, #main .brange')`
	p.pluginFact("its own", own)
	clicking(ofMouse("game:" + music))(p)
	same(t, "the line", p.say("#main .evdock .note"), fromDesktop)
	p.pluginFact("nothing of its own", none)
	same(t, "Desktop's lighting", p.cards(), []string{"Logo / One color / 40%", "Scroll wheel / Off", "Light strip / One color / 60%"})
	var lit []string
	p.js(`Array.from(document.querySelectorAll("#main .mp-lit .mp-edge")).map(n => n.style.stroke)`, &lit)
	same(t, "the lamps", lit, []string{"rgb(0, 170, 255)", "rgb(255, 61, 61)"})
	clicking(ofMouse("game:desktop"))(p)
	p.pluginFact("Desktop's own", own)
	p.nudge(ofMouse("brightness"))
	p.forward(time.Second)
	clicking(ofMouse("game:" + music))(p)
	p.bar("before the answer", "You have unsaved changes in Lighting. Save or discard them to continue. / Save / Discard / Keep editing")
	same(t, "the profile before the answer", p.attribute(ofMouse("game:desktop"), "aria-pressed"), "true")
	clicking(saveButton)(p)
	same(t, "the profile after it", p.attribute(ofMouse("game:"+music), "aria-pressed"), "true")
	same(t, "Desktop's new lighting", p.cards()[0], "Logo / One color / 39%")
	p.changeState(`s.games = s.games.filter(g => g.id !== "` + music + `")`)
	same(t, "the profile once it's gone", p.attribute(ofMouse("game:"+spaceTrader), "aria-pressed"), "true")
	p.js(`(function () { var s = standIn.state(); s.desktop.name = "Home"; standIn.emit("state", s); }())`, nil)
	p.forward(time.Second)
	clicking(ofMouse("game:profiles/deep-dive.toml"))(p)
	same(t, "the line with another name", p.say("#main .evdock .note"), "This profile uses Home's lighting. Choose an effect to give it its own.")
}

func TestDevicePageFirstChoice(t *testing.T) {
	desktop := looks{"logo": shade("color", "#00AA00", 40), "wheel": shade("off", "", 75), "strip": shade("color", "#FF3D3D", 60)}
	dark := shade("off", "", 75)
	each(t, map[string]struct {
		desktop any
		profile string
		choose  []string
		line    string
		want    looks
	}{
		"from Desktop, off":     {desktop, music, []string{"effect:off"}, fromDesktop, looks{"logo": shade("off", "#00AA00", 40), "wheel": desktop["wheel"], "strip": desktop["strip"]}},
		"from Desktop, a color": {desktop, music, []string{"zone:wheel", "effect:color"}, fromDesktop, looks{"logo": desktop["logo"], "wheel": shade("color", "#00AAFF", 75), "strip": desktop["strip"]}},
		"the same as Desktop's": {desktop, music, []string{"effect:color"}, fromDesktop, desktop},
		"nothing anywhere":      {nil, music, []string{"zone:strip", "effect:color"}, nothingYet, looks{"logo": dark, "wheel": dark, "strip": shade("color", "#00AAFF", 75)}},
		"Desktop itself":        {nil, "desktop", []string{"effect:color"}, nothingYet, looks{"logo": shade("color", "#00AAFF", 75), "wheel": dark, "strip": dark}},
	}, func(t *testing.T, c struct {
		desktop any
		profile string
		choose  []string
		line    string
		want    looks
	}) {
		p := devicePage(t, screen{}, aMouse(object{"profiles": profilesWith(object{"desktop": c.desktop})}))
		clicking(ofMouse("game:" + c.profile))(p)
		same(t, "the line", p.say("#main .evdock .note"), c.line)
		for _, key := range c.choose {
			clicking(ofMouse(key))(p)
		}
		p.bar("after the choice", deviceAsks)
		p.savesNow("the first choice", savedLook{basilisk, c.profile, c.want})
	})
}

func TestDevicePageRemoveLighting(t *testing.T) {
	desktop := looks{"keys": shade("color", "#00AAFF", 40)}
	p := devicePage(t, screen{}, aKeyboard(object{"profiles": profilesWith(object{"desktop": desktop, spaceTrader: looks{"keys": shade("color", "#FF9A3D", 75)}})}))
	clicking(ofKeyboard("remove"))(p)
	p.focus("after the removal", blackwidow+":effect:color")
	same(t, "the line", p.say("#main .evdock .note"), fromDesktop)
	p.pluginFact("Desktop's color", `document.querySelector("#main .evkeys").getAttribute("fill") === "#00AAFF"`)
	clicking(ofKeyboard("effect:color"))(p)
	p.bar("Desktop's lighting as its own", deviceAsks)
	same(t, "the color", p.value(ofKeyboard("color")), "#00aaff")
	clicking(ofKeyboard("remove"), saveDiscard)(p)
	p.bar("after Discard", "")
	same(t, "the color after Discard", p.value(ofKeyboard("color")), "#ff9a3d")
}

func TestDevicePageOffKeepsTheColor(t *testing.T) {
	p := devicePage(t, screen{}, aMouse(nil))
	clicking(ofMouse("effect:off"), saveButton)(p)
	const bar = `getComputedStyle(document.querySelector('[data-key="` + basilisk + `:effect:color"] .ltile-bar')).backgroundColor`
	p.pluginFact("the tile's color while it's off", bar+` === "rgb(255, 154, 61)"`)
	p.pluginFact("only the card Effect", `document.querySelectorAll("#main .evdock > .lsec").length === 1`)
	clicking(ofMouse("effect:color"))(p)
	p.savesNow("the color again", savedLook{basilisk, spaceTrader, looks{"logo": shade("color", "#FF9A3D", 80), "wheel": shade("color", "#3DDC84", 100), "strip": shade("off", "#FF3D9A", 40)}})
}

func TestDevicePageChangesNothingTwice(t *testing.T) {
	p := devicePage(t, screen{}, aMouse(object{"profiles": profilesWith(object{spaceTrader: looks{
		"logo": shade("color", "#FF9A3D", 80), "wheel": shade("off", "", 75), "strip": shade("off", "", 75),
	}})}))
	clicking(ofMouse("effect:off"))(p)
	p.bar("off", deviceAsks)
	clicking(ofMouse("effect:color"))(p)
	p.bar("back to its color", "")
	clicking(ofMouse("zone:wheel"), ofMouse("effect:color"))(p)
	p.bar("a part without a color", deviceAsks)
	clicking(ofMouse("effect:off"))(p)
	p.bar("off again", "")
	p.fromNow()
	p.press("s", withCtrl)
	p.forward(time.Second)
	same(t, "the saves", p.unitSaves(), []savedLook{})
	p.changeState(`s.units["` + basilisk + `"].profiles["` + spaceTrader + `"].logo.effect = "off"`)
	p.bar("after an outside change", "")
	same(t, "the outside change", p.cards()[0], "Logo / Off")
}

func TestDevicePageKeyboardUse(t *testing.T) {
	stops := func(p *page) []string {
		p.js("document.activeElement.blur(), document.querySelector('#main h1').scrollIntoView(), 0", nil)
		p.setFocus(keyed("nav:help"))
		var out []string
		for range 40 {
			p.press("Tab", 0)
			key := p.seen().Focus
			if strings.Contains(strings.Join(out, " ")+" ", key+" ") {
				break
			}
			if at := strings.TrimPrefix(key, "tab:"); strings.HasPrefix(at, basilisk+":") || strings.HasPrefix(at, blackwidow+":") {
				out = append(out, at[strings.Index(at, ":")+1:])
			}
		}
		return out
	}
	games := []string{"game:desktop", "game:" + spaceTrader, "game:profiles/deep-dive.toml", "game:" + music, "lighting"}
	t.Run("mouse", func(t *testing.T) {
		p := devicePage(t, screen{}, aMouse(nil))
		same(t, "the stops", stops(p), append(games, "zone:logo", "zone:wheel", "zone:strip", "remove", "effect:color", "effect:off", "color", "brightness"))
		same(t, "the name of the effects", p.named("#main .ltiles"), "Logo Effect")
		same(t, "the name of the slider", p.named(ofMouse("brightness")), "Brightness")
		same(t, "what goes with Remove lighting", p.described(ofMouse("remove")), "All parts")
		for _, key := range []string{"zone:wheel", "effect:off", "effect:color", "game:" + music} {
			p.setFocus(ofMouse(key))
			p.press("Enter", 0)
			p.forward(time.Second)
			p.focus("after "+key, basilisk+":"+key)
		}
		same(t, "the name of the effects of another part", p.named("#main .ltiles"), "Scroll wheel Effect")
		clicking(ofMouse("game:" + spaceTrader))(p)
		p.setFocus(ofMouse("brightness"))
		p.press("ArrowDown", 0)
		p.forward(time.Second)
		p.focus("after the slider", basilisk+":brightness")
		p.setFocus(ofMouse("remove"))
		p.press("Enter", 0)
		p.forward(time.Second)
		p.focus("after Remove lighting", basilisk+":effect:color")
	})
	t.Run("keyboard", func(t *testing.T) {
		p := devicePage(t, screen{}, aKeyboard(nil))
		same(t, "the stops", stops(p), append(games, "brightness", "effect:color", "effect:off", "remove", "color"))
		same(t, "the name of the effects", p.named("#main .ltiles"), "Effect")
		same(t, "the name of the slider", p.named(ofKeyboard("brightness")), "Brightness")
		same(t, "what goes with Remove lighting", p.described(ofKeyboard("remove")), "")
	})
}
