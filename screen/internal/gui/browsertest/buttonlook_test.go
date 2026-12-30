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
		TestIconsOfAButton, TestTextMakesRoomForAnIcon, TestIconOutsideTheRow, TestPictureOfTheChosenIcon, TestMoreIcons, TestIconFromAFile, TestSecondIconFromAFile, TestIconsOfAPlugin, TestManyIconsOfAPlugin,
		TestIconsThatFail, TestLineOfAFailureGoes, TestIconWithANumber, TestLastIconWins, TestNameOfTheIconInTheCard, TestBrokenIconInTheCard, TestNamesOfTheTiles, TestNamesWhileItScrolls, TestColorsOfAButton, TestAnyColor, TestColorOnlyInTheFile,
		TestSizeAndFont, TestArrowsOnTheClosedFontList, TestMoreFontsInTheOpenList, TestFontFromAFile, TestLookOfAPicture, TestLinesOfTheLook, TestLookByKeyboard, TestLookInAContrastTheme, TestLayoutOfTheLook,
	)
}

const (
	lookStep  = `[data-key="pop:step:2"]`
	moreIcons = `[data-key="pop:icons"]`
	iconFile  = `[data-key="pop:icon:file"]`
	anyPaint  = `[data-key="pop:color:any"]`
	fontList  = `[data-key="pop:font"]`
	sixIcons  = "Microphone, Folder, Play, Chat, Camera, Settings"
	plainLook = `"frame":true,"hideTitle":false,"symbolSize":null,"titleColor":"#FFFFFF",`
	allIcons  = sixIcons + ", Sound, Headphones, Website, Game, Star, Lock, Power, Music"
)

func icon(id string) string     { return keyed("pop:icon:" + id) }
func fromAll(id string) string  { return keyed("pop:all:" + id) }
func paint(id string) string    { return keyed("pop:color:" + id) }
func textSize(id string) string { return keyed("pop:size:" + id) }

func (p *page) tilesOf(label string) string {
	p.t.Helper()
	var out []string
	p.js(`(function (row) {
		return row ? Array.from(row.querySelectorAll("button")).map(function (n) {
			return (n.getAttribute("aria-label") || n.textContent) + (n.getAttribute("aria-pressed") === "true" ? " now" : "");
		}) : ["no row"];
	}(Array.from(document.querySelectorAll("dialog.bpop .bfield")).filter(testPage.shows).filter(function (n) {
		return n.firstElementChild.textContent === `+text(p.t, label)+`;
	})[0]))`, &out)
	return strings.Join(out, ", ")
}

func (p *page) lookOf(place int) {
	p.t.Helper()
	clicking(at(place), changeShows, lookStep)(p)
}

func (p *page) savedAs(want string) {
	p.t.Helper()
	p.fromNow()
	clicking(popupSave)(p)
	p.popupOpen("after Save", false)
	if got := p.asked("saveDeviceProfile"); len(got) != 1 || !strings.Contains(got[0], want) {
		p.t.Errorf("the saves are %q, want one with %s", got, want)
	}
}

func oneButton(more object) screen {
	return screen{plans: map[string]object{"deviceProfile": aProfile("b1", aButton(0, "Lights", more))}}
}

func gauges(more ...object) object {
	entry := func(id, name string) object { return object{"id": id, "name": name, "symbol": true} }
	return object{"state": object{"plugins": []object{{
		"id": "gauges", "name": "Gauges", "on": true, "asked": true, "status": "Running", "log": "",
		"values":  append([]object{entry("speed", "Speed"), entry("fuel", "Fuel")}, more...),
		"actions": []object{entry("refuel", "Refuel"), {"id": "horn", "name": "Horn"}, entry("fuel", "Fuel")},
		"signals": []object{entry("low", "Low fuel")},
	}}}}
}

func TestIconsOfAButton(t *testing.T) {
	p := open(t, screen{})
	p.lookOf(0)
	same(t, "the icons", p.tilesOf("Icon"), "None now, "+sixIcons+", More icons...")
	p.focus("in the step", "pop:icon:none")
	p.fromNow()
	clicking(icon("folder"))(p)
	same(t, "the call", p.asked("useSymbol"), []string{`useSymbol {"id":"folder"}`})
	if drawn := p.asked("renderButton"); len(drawn) != 1 || !strings.Contains(drawn[0], `"symbol":"media/symbols/folder.png"`) {
		t.Errorf("the preview asked %q", drawn)
	}
	same(t, "the icons after a click", p.tilesOf("Icon"), "None, Microphone, Folder now, Play, Chat, Camera, Settings, More icons...")
	p.focus("after a click", "pop:icon:folder")
	clicking(icon("none"))(p)
	same(t, "the icons after None", p.tilesOf("Icon"), "None now, "+sixIcons+", More icons...")
	clicking(icon("cam"))(p)
	p.savedAs(`"symbol":"media/symbols/cam.png"`)
	same(t, "the icon in the card", p.lines(firstCard)[1], "Icon: Camera")
}

func TestTextMakesRoomForAnIcon(t *testing.T) {
	const middle, band = `"titleX":0.5,"titleY":0.5`, `"titleX":null,"titleY":null`
	p := open(t, screen{})
	p.visitTab("displaypad", "displaypad:buttons")
	drawnWith := func(when, want string) {
		t.Helper()
		all := p.asked("renderButton")
		if len(all) == 0 || !strings.Contains(all[len(all)-1], want) {
			t.Errorf("the preview %s is %q, want %s", when, all, want)
		}
		p.fromNow()
	}
	p.fromNow()
	clicking(at(5))(p)
	p.write(popupText, "Hello")
	p.forward(time.Second)
	drawnWith("of a new button", middle)
	clicking(popupNext, icon("mic"))(p)
	drawnWith("with an icon", band)
	clicking(icon("folder"))(p)
	drawnWith("with another icon", band)
	clicking(popupNext, popupBack, icon("none"), paint("red"))(p)
	drawnWith("without an icon again", middle)
	clicking(popupCancel)(p)

	p = open(t, screen{})
	p.next("deviceProfile", aProfile("n1",
		aButton(0, "Middle", object{"titleX": 0.5, "titleY": 0.5}),
		aButton(1, "Moved", object{"titleX": 0.5, "titleY": 0.2}),
		aButton(2, "Low", object{"symbol": "media/symbols/mic.png"})))
	p.visitTab("displaypad", "displaypad:buttons")
	for place, c := range []struct{ icon, want string }{{"mic", band}, {"mic", `"titleX":0.5,"titleY":0.2`}, {"none", band}} {
		p.lookOf(place)
		clicking(icon(c.icon))(p)
		p.savedAs(c.want)
	}
}

func TestIconOutsideTheRow(t *testing.T) {
	p := open(t, oneButton(object{"symbol": "media/symbols/star.png"}))
	p.lookOf(0)
	same(t, "the icons", p.tilesOf("Icon"), "None, Star now, Microphone, Folder, Play, Chat, Camera, More icons...")
	p.focus("in the step", "pop:icon:star")
	clicking(icon("play"))(p)
	same(t, "the icons after a click stay where they are", p.tilesOf("Icon"), "None, Star, Microphone, Folder, Play now, Chat, Camera, More icons...")
}

func TestPictureOfTheChosenIcon(t *testing.T) {
	setupOf := func(more object) object {
		setup := gauges()
		for key, value := range more {
			setup["state"].(object)["plugins"].([]object)[0][key] = value
		}
		return setup
	}
	each(t, map[string]struct {
		setup   object
		answer  object
		id      string
		choices string
	}{
		"running":       {gauges(), nil, "gauges/fuel", "None, Fuel now, Refuel, "},
		"off":           {setupOf(object{"on": false, "status": "Off"}), nil, "gauges/fuel", "None, Fuel now, Refuel, "},
		"stopped":       {setupOf(object{"status": "Stopped"}), nil, "gauges/fuel", "None, Fuel now, Refuel, "},
		"removed":       {object{"state": object{"plugins": []object{}}}, nil, "own", "None, gauges-fuel now, Microphone, "},
		"can't be read": {gauges(), object{"change": object{"icons": object{"fuel": nil}}}, "own", "None, gauges-fuel now, Refuel, "},
		"no answer":     {gauges(), object{"error": "plugins: no answer"}, "own", "None, gauges-fuel now, Microphone, "},
	}, func(t *testing.T, c struct {
		setup   object
		answer  object
		id      string
		choices string
	}) {
		s := oneButton(object{"symbol": "media/symbols/gauges-fuel.png", "steps": []object{{"plugin": "gauges", "action": "refuel"}}})
		s.setup = c.setup
		p := open(t, s)
		if c.answer != nil {
			p.next("plugins", c.answer)
		}
		p.lookOf(0)
		p.forward(time.Second)
		if got := p.tilesOf("Icon"); !strings.HasPrefix(got, c.choices) {
			t.Errorf("the icons are %q, want %q first", got, c.choices)
		}
		without := func(when string) {
			t.Helper()
			var keys []string
			p.js(`Array.from(document.querySelectorAll('[data-key^="pop:icon:"] .bglyph')).filter(function (n) { return !/^url\("data:image/.test(n.style.getPropertyValue("--icon")); }).map(function (n) { return n.closest("[data-key]").dataset.key; })`, &keys)
			same(t, "the icons without a picture "+when, keys, []string{})
		}
		without("at first")
		clicking(icon("mic"))(p)
		same(t, "the earlier icon is still there", p.visible(icon(c.id)), true)
		without("after another choice")
	})
}

func TestMoreIcons(t *testing.T) {
	p := open(t, screen{})
	p.lookOf(0)
	clicking(moreIcons)(p)
	p.focus("in all icons", "pop:search")
	same(t, "Commander's icons", p.iconsShown()[0], "Commander: Standard icons 14, From a file")
	var twice []string
	p.js(`(function (all) { return all.filter(function (k, i) { return all.indexOf(k) !== i; }); }(Array.from(document.querySelectorAll("[data-key]")).map(function (n) { return n.dataset.key; })))`, &twice)
	same(t, "keys that are in the page twice", twice, []string{})
	p.press("Escape", 0)
	p.popupOpen("after Escape", true)
	p.focus("after Escape", "pop:icons")
	same(t, "the icons after Escape", p.tilesOf("Icon"), "None now, "+sixIcons+", More icons...")

	p.press("Enter", 0)
	clicking(standardIcons, fromAll("music"))(p)
	same(t, "the icons after one was chosen", p.tilesOf("Icon"), "None, Music now, Microphone, Folder, Play, Chat, Camera, More icons...")
	p.focus("after one was chosen", "pop:icon:music")
	clicking(moreIcons)(p)
	same(t, "Commander's icons with one chosen", p.iconsShown()[0], "Commander: Standard icons 14 chosen, From a file")
	clicking(popupBack, icon("none"))(p)
	p.savedAs(`"symbol":""`)
}

func TestSecondIconFromAFile(t *testing.T) {
	p := open(t, screen{})
	p.lookOf(0)
	for _, name := range []string{"rocket", "planet"} {
		clicking(moreIcons)(p)
		p.next("__pickPicture", object{"change": object{"path": `C:\Pictures\` + name + ".png"}})
		p.next("importPicture", object{"change": object{"path": "media/symbols/" + name + ".png"}})
		clicking(iconFile)(p)
		same(t, "the icons after "+name, p.tilesOf("Icon"), "None, "+name+" now, Microphone, Folder, Play, Chat, Camera, More icons...")
	}
	p.savedAs(`"symbol":"media/symbols/planet.png"`)
}
func TestIconFromAFile(t *testing.T) {
	const files = "Commander: Standard icons 14, "
	picked := object{"change": object{"path": `C:\Pictures\My Icon.png`}}
	taken := object{"change": object{"path": "media/symbols/my icon.png"}}
	p := open(t, screen{})
	p.lookOf(0)
	clicking(moreIcons)(p)
	p.fromNow()
	clicking(iconFile)(p)
	same(t, "the calls after Cancel in the file dialog", p.asked("__pickPicture", "importPicture"), []string{"__pickPicture"})
	same(t, "the icons after Cancel", p.iconsShown()[0], files+"From a file now")
	same(t, "the errors after Cancel", p.namesIn(".bfind .error"), []string{})

	p.next("__pickPicture", object{"wait": true})
	clicking(iconFile)(p)
	same(t, "the line while the dialog is open", p.say(iconFile), "Choosing")
	p.fromNow()
	clicking(iconFile)(p)
	same(t, "a click while the dialog is open", p.asked("__pickPicture"), []string{})
	p.release("__pickPicture", 1)
	p.forward(time.Second)
	same(t, "the line after the dialog", p.say(iconFile), "From a file")

	p.next("__pickPicture", picked)
	p.next("importPicture", object{"error": "importPicture: That file isn't a PNG picture."})
	clicking(iconFile)(p)
	same(t, "the line over the icons", p.namesIn(".bfind .error"), []string{"Could not use this file. That file isn't a PNG picture."})
	same(t, "the foot", p.footSays(), "")
	p.next("__pickPicture", object{"error": "__pickPicture: no dialog"})
	clicking(iconFile)(p)
	same(t, "the line without a dialog", p.namesIn(".bfind .error"), []string{"Could not open the file dialog. No dialog."})

	p.next("__pickPicture", picked)
	p.next("importPicture", taken)
	p.fromNow()
	clicking(iconFile)(p)
	same(t, "the calls", p.asked("__pickPicture", "importPicture"), []string{"__pickPicture", `importPicture {"path":"C:\\Pictures\\My Icon.png","kind":"symbol"}`})
	same(t, "the errors after a file", p.shownErrors(), []string{})
	same(t, "the icons after a file", p.tilesOf("Icon"), "None, my icon now, Microphone, Folder, Play, Chat, Camera, More icons...")
	p.focus("after a file", "pop:icon:own")
	var shown bool
	p.js(`/^url\("data:image/.test(document.querySelector('`+icon("own")+` .bglyph').style.getPropertyValue("--icon"))`, &shown)
	same(t, "its picture shows", shown, true)
	clicking(moreIcons)(p)
	same(t, "More icons with one from a file", p.iconsShown()[0], files+"From a file chosen")
	p.press("Escape", 0)
	p.savedAs(`"symbol":"media/symbols/my icon.png"`)
}

func TestIconsOfAPlugin(t *testing.T) {
	taken := object{"change": object{"path": "media/symbols/gauges-fuel.png"}}
	p := open(t, screen{setup: gauges()})
	p.visitTab("displaypad", "displaypad:buttons")
	p.fromNow()
	p.lookOf(3)
	same(t, "the icons", p.tilesOf("Icon"), "None now, Fuel, Refuel, Microphone, Folder, Play, Chat, More icons...")
	same(t, "the pictures asked for", p.askedFor("icons"), []string{`plugins {"icons":{"plugin":"gauges","kind":"symbol","ids":["fuel","refuel"]}}`})
	p.next("importPicture", taken)
	p.fromNow()
	clicking(icon("gauges/fuel"))(p)
	same(t, "the call", p.asked("importPicture"), []string{`importPicture {"plugin":"gauges","id":"fuel","kind":"symbol"}`})
	same(t, "the icons after a click", p.tilesOf("Icon"), "None, Fuel now, Refuel, Microphone, Folder, Play, Chat, More icons...")
	clicking(moreIcons)(p)
	same(t, "the plugin's icons", p.iconsShown()[1], "Gauges: Speed, Fuel chosen, Refuel, Low fuel")
	p.focus("in all icons", "pop:search")
	clicking(popupBack)(p)
	p.savedAs(`"symbol":"media/symbols/gauges-fuel.png"`)
	same(t, "the icon in the card", p.lines(firstCard)[1], "Icon: Fuel")
	p.lookOf(3)
	same(t, "the icons in a new popup", p.tilesOf("Icon"), "None, Fuel now, Refuel, Microphone, Folder, Play, Chat, More icons...")
}

func TestManyIconsOfAPlugin(t *testing.T) {
	var more []object
	for i := range 45 {
		more = append(more, object{"id": fmt.Sprint("v", i), "name": fmt.Sprint("Value ", i), "symbol": true})
	}
	p := open(t, screen{setup: gauges(more...)})
	p.lookOf(0)
	p.fromNow()
	clicking(moreIcons)(p)
	p.forward(time.Second)
	most := func() (all int) {
		t.Helper()
		for _, one := range p.asked("plugins") {
			n := (strings.Count(one, `"`) - strings.Count(`{"icons":{"plugin":"gauges","kind":"symbol","ids":[]}}`, `"`)) / 2
			if n > 20 {
				t.Errorf("one call asks for more than 20 icons: %s", one)
			}
			all += n
		}
		return all
	}
	if all := most(); all == 0 || all >= 49 {
		t.Errorf("%d icons were asked for, want only those in view of 49", all)
	}
	same(t, "the icons", strings.Count(p.iconsShown()[1], ", ")+1, 49)
	p.js(`(function (n) { n.scrollTop = n.scrollHeight; }(document.querySelector(".bfind-list")))`, nil)
	p.drawn()
	p.forward(time.Second)
	var without int
	p.js(`(function (room) { return Array.from(document.querySelectorAll('[data-key^="pop:all:gauges/"]')).filter(function (n) {
		return n.getBoundingClientRect().bottom > room.top && !n.firstElementChild.style.getPropertyValue("--icon");
	}).length; }(document.querySelector(".bfind-list").getBoundingClientRect()))`, &without)
	same(t, "the icons in view without a picture", without, 0)
	most()
	var scrolls []string
	p.js(`Array.from(document.querySelectorAll("dialog.bpop, dialog.bpop *")).filter(function (n) { return n.scrollHeight > n.clientHeight + 1 && /auto|scroll/.test(getComputedStyle(n).overflowY); }).map(function (n) { return n.className; })`, &scrolls)
	same(t, "what scrolls", scrolls, []string{"bfind-list"})
}

func TestIconsThatFail(t *testing.T) {
	p := open(t, screen{})
	p.next("symbols", object{"error": "symbols: mic has no picture"})
	p.lookOf(0)
	same(t, "the icons", p.tilesOf("Icon"), "None now, More icons...")
	same(t, "the line under the icons", p.shownErrors(), []string{"Could not read the icons. Mic has no picture."})
	same(t, "the foot", p.footSays(), "")
	clicking(keyed("pop:step:1"), lookStep)(p)
	same(t, "the icons when the step opens again", p.tilesOf("Icon"), "None now, "+sixIcons+", More icons...")
	same(t, "the line when the step opens again", p.shownErrors(), []string{})

	p.next("useSymbol", object{"error": "useSymbol: The disk is full."})
	clicking(icon("play"))(p)
	same(t, "the line after an icon that can't be used", p.shownErrors(), []string{"Could not use this file. The disk is full."})
	same(t, "the icons after it", p.tilesOf("Icon"), "None now, "+sixIcons+", More icons...")

	p.next("saveDeviceProfile", refusedFor(1, 0, "symbol", "The symbol is gone."))
	clicking(popupSave)(p)
	same(t, "the line for a problem of the icon", p.shownErrors(), []string{"The symbol is gone."})
}

func TestLineOfAFailureGoes(t *testing.T) {
	s := oneButton(object{"steps": []object{{"plugin": "gauges", "action": "refuel"}}})
	s.setup = gauges()
	p := open(t, s)
	p.next("plugins", object{"error": "plugins: no answer"})
	p.lookOf(0)
	same(t, "the line under the icons", p.shownErrors(), []string{"Could not read the icons. No answer."})
	clicking(paint("red"))(p)
	same(t, "the line after a color", p.shownErrors(), []string{"Could not read the icons. No answer."})
	clicking(icon("mic"))(p)
	same(t, "the line after an icon", p.shownErrors(), []string{})
	same(t, "the icon", strings.HasPrefix(p.tilesOf("Icon"), "None, Microphone now, "), true)
}

func TestIconWithANumber(t *testing.T) {
	alongside(t)
	setup := gauges(object{"id": "engine", "name": "Engine", "symbol": true}, object{"id": "engine-2", "name": "Engine two", "symbol": true})
	for file, want := range byName(map[string]string{
		"gauges-engine":     "Engine chosen, Engine two",
		"gauges-engine-2":   "Engine, Engine two chosen",
		"gauges-engine-3":   "Engine chosen, Engine two",
		"gauges-engine-2-2": "Engine, Engine two chosen",
	}) {
		t.Run(file, func(t *testing.T) {
			s := oneButton(object{"symbol": "media/symbols/" + file + ".png"})
			s.setup = setup
			p := open(t, s)
			p.lookOf(0)
			clicking(moreIcons)(p)
			if got := p.iconsShown()[1]; !strings.Contains(got, want) || strings.Count(got, " chosen") != 1 {
				t.Errorf("%q, want %q in it", got, want)
			}
		})
	}
}

func (p *page) nameShown() string { p.t.Helper(); return p.say(".btip") }

func TestNamesOfTheTiles(t *testing.T) {
	p := open(t, screen{setup: gauges()})
	clicking(at(0), changeShows)(p)
	p.setFocus(keyed("pop:step:2"))
	p.press("Enter", 0)
	p.forward(time.Second)
	p.focus("in the step", "pop:icon:none")
	same(t, "the name at None", p.nameShown(), "")
	for _, c := range []struct{ key, name string }{
		{"ArrowRight", "Microphone"}, {"ArrowRight", "Folder"}, {"Tab", "Blue"}, {"ArrowRight", "Orange"}, {"ArrowLeft", "Blue"}, {"ArrowLeft", "Any color"}, {"Tab", "White"}, {"Tab", "Medium"}, {"ArrowRight", "Large"}, {"Tab", ""},
	} {
		p.press(c.key, 0)
		same(t, "the name after "+c.key+" at "+p.seen().Focus, p.nameShown(), c.name)
	}
	p.setFocus(icon("folder"))
	tile, name := p.side(icon("folder")), p.side(".btip")
	if name.Bottom > tile.Top+0.5 && name.Top < tile.Bottom-0.5 || name.Left > tile.Right || name.Right < tile.Left {
		t.Errorf("the name stands at %+v, its tile at %+v", name, tile)
	}
	p.press("Enter", 0)
	p.forward(time.Second)
	same(t, "the name after a choice", p.nameShown(), "Folder")
	p.press("Escape", 0)
	same(t, "the name after Escape", p.nameShown(), "")
	p.popupOpen("after Escape", true)
	p.hover(paint("green"))
	same(t, "the name under the pointer", p.nameShown(), "Green")
	p.pointAway()
	same(t, "the name without the pointer", p.nameShown(), "")
	clicking(icon("play"))(p)
	p.pointAway()
	same(t, "the name after a click", p.nameShown(), "")
	var titles int
	p.js(`document.querySelectorAll("dialog.bpop .btile[title], dialog.bpop .seg [title]").length`, &titles)
	same(t, "the tiles with a second name on hover", titles, 0)
}

func TestNamesWhileItScrolls(t *testing.T) {
	var more []object
	for i := range 45 {
		more = append(more, object{"id": fmt.Sprint("v", i), "name": fmt.Sprint("Value ", i), "symbol": true})
	}
	p := open(t, screen{width: 900, height: 600, setup: gauges(more...)})
	p.lookOf(0)
	p.setFocus(moreIcons)
	p.press("Enter", 0)
	p.forward(time.Second)
	for range 4 {
		p.press("ArrowDown", 0)
	}
	same(t, "the name of the first icon", p.footSays(), "Speed")
	for i, want := range []string{"Value 3", "Value 8", "Value 13", "Value 18", "Value 23"} {
		p.press("ArrowDown", 0)
		p.drawn()
		p.forward(0)
		same(t, fmt.Sprint("the name after ", i+1, " rows"), p.footSays(), want)
		if tile, room := p.side(".bicons .btile.on"), p.side(".bfind-list"); tile.Top < room.Top-0.5 || tile.Bottom > room.Bottom+0.5 {
			t.Errorf("the icon stands from %.0f to %.0f, what shows from %.0f to %.0f", tile.Top, tile.Bottom, room.Top, room.Bottom)
		}
	}
}

func TestLastIconWins(t *testing.T) {
	p := open(t, screen{})
	p.lookOf(0)
	p.next("useSymbol", object{"wait": true})
	clicking(icon("play"), icon("chat"))(p)
	p.release("useSymbol", 1)
	p.forward(time.Second)
	same(t, "the icons after an older answer", p.tilesOf("Icon"), "None, Microphone, Folder, Play, Chat now, Camera, Settings, More icons...")
	p.next("useSymbol", object{"wait": true})
	clicking(icon("play"), icon("none"))(p)
	p.release("useSymbol", 1)
	p.forward(time.Second)
	same(t, "the icons after None and an older answer", p.tilesOf("Icon"), "None now, "+sixIcons+", More icons...")

	p.next("useSymbol", object{"wait": true})
	p.fromNow()
	clicking(icon("play"), popupSave)(p)
	same(t, "the saves before the answer", p.saves(), []string{})
	p.release("useSymbol", 1)
	p.forward(time.Second)
	p.popupOpen("after the answer", false)
	same(t, "the icon in the card", p.lines(firstCard)[1], "Icon: Play")

	p.lookOf(0)
	clicking(moreIcons, standardIcons)(p)
	p.next("useSymbol", object{"wait": true})
	clicking(fromAll("star"), popupBack, anyPaint)(p)
	p.release("useSymbol", 1)
	p.forward(time.Second)
	same(t, "a late icon leaves the other level open", p.visible(keyed("pop:hue")), true)
	clicking(popupBack)(p)
	same(t, "the late icon", strings.Contains(p.tilesOf("Icon"), "Star now"), true)
}

func TestNameOfTheIconInTheCard(t *testing.T) {
	type look struct {
		Name, Picture string
		Hidden        bool
	}
	shown := func(p *page) (out look) {
		p.js(`(function (dd) {
			var tile = dd.querySelector(".bglyph-tile");
			return { name: dd.querySelector(".bvalue-text, .bvalue-none").textContent, picture: tile ? tile.firstElementChild.style.getPropertyValue("--icon").slice(0, 15) : "", hidden: !!tile && tile.getAttribute("aria-hidden") === "true" };
		}(document.querySelectorAll(".bcard:nth-of-type(1) dd")[1]))`, &out)
		return out
	}
	each(t, map[string]struct {
		symbol string
		setup  object
		want   look
	}{
		"none":         {"", nil, look{"None", "", false}},
		"Commander's":  {"media/symbols/folder.png", nil, look{"Folder", `url("data:image`, true}},
		"of a file":    {"media/symbols/rocket.png", nil, look{"rocket", `url("data:image`, true}},
		"of a plugin":  {"media/symbols/gauges-fuel.png", gauges(), look{"Fuel", `url("data:image`, true}},
		"again there":  {"media/symbols/gauges-fuel-2.png", gauges(), look{"Fuel", `url("data:image`, true}},
		"without that": {"media/symbols/gauges-horn.png", gauges(), look{"gauges-horn", `url("data:image`, true}},
	}, func(t *testing.T, c struct {
		symbol string
		setup  object
		want   look
	}) {
		s := oneButton(object{"symbol": c.symbol})
		s.setup = c.setup
		p := open(t, s)
		same(t, "the icon", shown(p), c.want)
		p.next("symbols", object{"error": "symbols: something broke"})
		p.next("deviceProfile", aProfile("b2", aButton(0, "Lights", object{"symbol": "media/symbols/gone.png"})))
		p.wake()
		same(t, "an icon without a picture", shown(p), look{"gone", "", false})
		same(t, "the errors", p.seen().Errors, []string{})
	})
}

func TestBrokenIconInTheCard(t *testing.T) {
	const path = "media/symbols/broken.png"
	const reason = "The icon can't be read. Choose another one."
	each(t, map[string]struct {
		draw object
		want string
	}{
		"only the icon fails": {nil, "Could not use this file. The icon can't be read. Choose another one."},
		"drawing fails too":   {object{"error": "renderButton: " + reason}, "Could not draw this button. The icon can't be read. Choose another one."},
	}, func(t *testing.T, c struct {
		draw object
		want string
	}) {
		s := oneButton(object{"symbol": path})
		s.plans["symbols"] = object{"change": object{"errors": object{path: reason}, "files": object{path: ""}}}
		if c.draw != nil {
			s.plans["renderButton"] = c.draw
		}
		p := open(t, s)
		same(t, "the reason on the card", p.seen().Errors, []string{c.want})
	})
}

func TestColorsOfAButton(t *testing.T) {
	p := open(t, screen{})
	p.lookOf(6)
	same(t, "the colors of a button without one", p.tilesOf("Icon color"), "Blue now, Orange, Green, Red, Purple, Yellow, White, Dark, Any color")
	var values []string
	p.js(`Array.from(document.querySelectorAll('[data-key^="pop:color:"]:not(.bpaint-any) .bpaint')).map(function (n) { return n.style.getPropertyValue("--paint"); })`, &values)
	same(t, "their values", strings.Join(values, " "), "#00AAFF #FF9A3D #3DDC84 #FF4D6D #B388FF #FFD23F #E8EDF7 #10172A")
	p.savedAs(`"title":"Chat","titleX":null,"titleY":null,"titleSize":"",` + plainLook + `"font":"","label":"","color":""`)
	p.lookOf(6)
	clicking(paint("green"))(p)
	same(t, "the colors after a click", p.tilesOf("Icon color"), "Blue, Orange, Green now, Red, Purple, Yellow, White, Dark, Any color")
	p.savedAs(`"color":"#3DDC84"`)
	same(t, "the color in the card", p.lines(firstCard)[2], "Icon color: Green")
}

func TestAnyColor(t *testing.T) {
	p := open(t, screen{})
	p.lookOf(0)
	clicking(anyPaint)(p)
	same(t, "the fields", p.say(".bpop-body"), "Hue / 200\u00b0 / Saturation / 100% / Brightness / 100% / Hex code")
	p.focus("one level deeper", "pop:code")
	same(t, "the code", p.value(keyed("pop:code")), "#00AAFF")
	set := func(words string) {
		p.js(`document.querySelector('[data-key="pop:code"]').select()`, nil)
		p.do("Input.insertText", object{"text": words})
		p.forward(time.Second)
	}
	color := func() string {
		var out string
		p.js(`document.querySelector(".bcolor .bpaint").style.getPropertyValue("--paint")`, &out)
		return out
	}
	set("#12ab9")
	same(t, "the color after half a code", color(), "#00AAFF")
	set("12ab90")
	same(t, "the color after a code", color(), "#12AB90")
	same(t, "the sliders after a code", p.say(".bpop-body"), "Hue / 169\u00b0 / Saturation / 89% / Brightness / 67% / Hex code")
	same(t, "what was typed stays", p.value(keyed("pop:code")), "12ab90")
	p.press("Tab", withShift)
	same(t, "the code after leaving the field", p.value(keyed("pop:code")), "#12AB90")
	p.focus("before the code", "pop:brightness")
	p.press("End", 0)
	same(t, "the color of the brightest", color(), "#1BFFD7")
	same(t, "the code follows", p.value(keyed("pop:code")), "#1BFFD7")
	p.press("Home", 0)
	same(t, "the darkest", color(), "#000000")
	same(t, "the hue and the saturation of black", p.say(".bpop-body"), "Hue / 169\u00b0 / Saturation / 89% / Brightness / 0% / Hex code")
	p.press("End", 0)
	same(t, "the color comes back from black", color(), "#1BFFD7")
	p.setFocus(keyed("pop:saturation"))
	p.press("Home", 0)
	p.setFocus(keyed("pop:hue"))
	p.press("Home", 0)
	same(t, "white", color(), "#FFFFFF")
	p.setFocus(keyed("pop:saturation"))
	p.press("End", 0)
	same(t, "red after a hue that was set on white", color(), "#FF0000")

	p.press("Escape", 0)
	p.popupOpen("after Escape", true)
	p.focus("after Escape", "pop:color:any")
	same(t, "the colors", p.tilesOf("Icon color"), "Blue, Orange, Green, Red, Purple, Yellow, White, Dark, Any color now")
	p.savedAs(`"color":"#FF0000"`)
	same(t, "the color in the card", p.lines(firstCard)[2], "Icon color: #FF0000")
}

func TestColorOnlyInTheFile(t *testing.T) {
	p := open(t, oneButton(object{"color": "#00AAFF80"}))
	p.lookOf(0)
	same(t, "the colors", p.tilesOf("Icon color"), "Blue, Orange, Green, Red, Purple, Yellow, White, Dark, Any color now")
	clicking(anyPaint)(p)
	same(t, "the code", p.value(keyed("pop:code")), "#00AAFF80")
	p.press("Tab", withShift)
	same(t, "the code after leaving the field", p.value(keyed("pop:code")), "#00AAFF80")
	clicking(popupBack)(p)
	p.savedAs(`"color":"#00AAFF80"`)
	p.lookOf(0)
	clicking(paint("blue"))(p)
	p.savedAs(`"color":"#00AAFF"`)
}

func TestSizeAndFont(t *testing.T) {
	p := open(t, screen{})
	p.lookOf(0)
	var sizes []string
	p.js(`(function (all) { return [all[0].parentNode.getAttribute("role"), all[0].parentNode.getAttribute("aria-label")].concat(all.map(function (n) {
		return [n.textContent, n.getAttribute("aria-label"), n.title, n.getAttribute("aria-pressed")].join(" ");
	})); }(Array.from(document.querySelectorAll('[data-key^="pop:size:"]'))))`, &sizes)
	same(t, "the sizes", sizes, []string{"group", "Text size", "A Small  false", "A Medium  true", "A Large  false"})
	var fonts []string
	p.js(`Array.from(document.querySelectorAll('`+fontList+` option')).map(function (n) { return n.value + "=" + n.textContent; })`, &fonts)
	same(t, "the fonts", fonts, []string{"=Barlow Condensed SemiBold", "Orbitron=Orbitron", "Rajdhani SemiBold=Rajdhani SemiBold", "Share Tech Mono=Share Tech Mono", ":more=More fonts..."})
	var label string
	p.js(`document.querySelector('`+fontList+`').labels[0].textContent`, &label)
	same(t, "the label of the fonts", label, "Font")
	clicking(textSize("small"))(p)
	p.setFocus(textSize("small"))
	p.press("ArrowRight", 0)
	p.press("ArrowRight", 0)
	p.focus("after two arrows", "pop:size:large")
	p.setFocus(fontList)
	p.press("ArrowDown", 0)
	p.savedAs(`"titleSize":"large",` + plainLook + `"font":"Orbitron"`)
	same(t, "the font in the card", p.lines(firstCard)[3], "Font: Orbitron")
	p.lookOf(0)
	same(t, "the font in a new popup", p.value(fontList), "Orbitron")
	clicking(textSize("medium"))(p)
	p.setFocus(fontList)
	p.press("Home", 0)
	p.savedAs(`"titleSize":"",` + plainLook + `"font":""`)
}

func TestArrowsOnTheClosedFontList(t *testing.T) {
	p := open(t, screen{})
	p.lookOf(0)
	p.fromNow()
	p.setFocus(fontList)
	p.press("End", 0)
	p.press("ArrowUp", 0)
	p.press("ArrowDown", 0)
	p.forward(time.Second)
	same(t, "the dialogs after the arrows", p.asked("__pickFont"), []string{})
	p.press("Enter", 0)
	p.forward(time.Second)
	same(t, "the dialog after Enter", p.asked("__pickFont"), []string{"__pickFont"})
	same(t, "the font after Cancel", p.value(fontList), "Share Tech Mono")
}

func TestMoreFontsInTheOpenList(t *testing.T) {
	each(t, map[string]string{
		"opened with Alt and Down": `new KeyboardEvent("keydown", { key: "ArrowDown", altKey: true, bubbles: true })`,
		"opened with the spacebar": `new KeyboardEvent("keydown", { key: " ", bubbles: true })`,
		"opened with F4":           `new KeyboardEvent("keydown", { key: "F4", bubbles: true })`,
		"opened with the mouse":    `new MouseEvent("mousedown", { bubbles: true })`,
	}, func(t *testing.T, opens string) {
		p := open(t, screen{})
		p.lookOf(0)
		p.fromNow()
		p.js(`(function (list) {
			list.dispatchEvent(new KeyboardEvent("keydown", { key: "ArrowDown", bubbles: true }));
			list.dispatchEvent(`+opens+`);
			list.selectedIndex = list.options.length - 1;
			list.dispatchEvent(new Event("change", { bubbles: true }));
		}(document.querySelector(`+text(t, fontList)+`)))`, nil)
		p.forward(time.Second)
		same(t, "the dialogs", p.asked("__pickFont"), []string{"__pickFont"})
	})
}

func TestFontFromAFile(t *testing.T) {
	picked := object{"change": object{"path": `C:\Fonts\Mine.ttf`}}
	more := (*page).moreFonts
	p := open(t, oneButton(object{"font": "media/fonts/Old one.ttf"}))
	p.lookOf(0)
	var now string
	p.js(`document.querySelector('`+fontList+`').selectedOptions[0].textContent`, &now)
	same(t, "the font", now, "Old one")
	p.fromNow()
	more(p)
	same(t, "the calls after Cancel", p.asked("__pickFont", "importFont"), []string{"__pickFont"})
	same(t, "the font after Cancel", p.value(fontList), "media/fonts/Old one.ttf")
	same(t, "the errors after Cancel", p.shownErrors(), []string{})
	p.next("__pickFont", picked)
	p.next("importFont", object{"error": "importFont: bad font"})
	more(p)
	same(t, "the line under the font", p.shownErrors(), []string{"Could not use this font file."})
	same(t, "the font after it", p.value(fontList), "media/fonts/Old one.ttf")
	p.next("__pickFont", object{"error": "__pickFont: no dialog"})
	more(p)
	same(t, "the line without a dialog", p.shownErrors(), []string{"Could not open the file dialog. No dialog."})
	p.next("__pickFont", picked)
	p.next("importFont", object{"wait": true, "change": object{"path": "media/fonts/mine.ttf"}})
	p.fromNow()
	more(p)
	same(t, "the call", p.asked("importFont"), []string{`importFont {"path":"C:\\Fonts\\Mine.ttf"}`})
	clicking(popupSave)(p)
	p.popupOpen("before the answer", true)
	p.release("importFont", 1)
	p.forward(time.Second)
	p.popupOpen("after the answer", false)
	same(t, "the font in the card", p.lines(firstCard)[3], "Font: mine")

	p.lookOf(0)
	p.setFocus(fontList)
	p.press("Home", 0)
	var names []string
	p.js(`Array.from(document.querySelectorAll('`+fontList+` option')).map(function (n) { return n.textContent; })`, &names)
	same(t, "the button's own font stays in the list", names[4:], []string{"mine", "More fonts..."})
}

func TestLookOfAPicture(t *testing.T) {
	p := open(t, oneButton(object{"picture": "media/pictures/sky.png"}))
	p.lookOf(0)
	same(t, "the rows", []string{p.tilesOf("Icon"), p.tilesOf("Icon color"), fmt.Sprint(p.visible(fontList))}, []string{"no row", "no row", "false"})
}

func TestLinesOfTheLook(t *testing.T) {
	p := open(t, screen{width: 1150, height: 950})
	p.lookOf(0)
	box := p.side(".bpop-body")
	left, right := p.side(".bpop-stage").Right+16, p.side(popupSave).Right
	icons, colors := p.side(icon("none")), p.side(paint("blue"))
	near(t, "the top of the switches, as the preview", p.side(valueSwitch).Top, p.side(".bpop-stage").Top)
	for what, at := range byName(map[string]side{"the icons": icons, "the colors": colors, "the sizes": p.side(`[aria-label="Text size"]`)}) {
		near(t, "the left edge of "+what, at.Left, left)
	}
	for what, at := range byName(map[string]side{"More icons...": p.side(moreIcons), "any color": p.side(anyPaint), "any text color": p.side(anyInk), "the fonts": p.side(fontList)}) {
		near(t, "the right edge of "+what, at.Right, right)
	}
	near(t, "the width of an icon, as a color", icons.Right-icons.Left, colors.Right-colors.Left)
	near(t, "the height of an icon, as a color", icons.Bottom-icons.Top, colors.Bottom-colors.Top)
	near(t, "between two icons", p.side(icon("mic")).Left-icons.Right, 8)
	near(t, "all icons on one line", p.side(moreIcons).Top, icons.Top)
	near(t, "the height of an icon", icons.Bottom-icons.Top, 36)
	near(t, "between the switches and the icons", p.side(".bstyle .label-caps").Top-p.side(valueSwitch).Bottom, 12)
	near(t, "between the colors and the colors of the text", p.side(ink("blue")).Top-colors.Bottom, 36)
	if bottom := p.side(fontList).Bottom; bottom > box.Bottom-20 {
		t.Errorf("the fonts end at %.0f, want at most %.0f", bottom, box.Bottom-20)
	}
	clicking(moreIcons)(p)
	near(t, "the right edge of the search", p.side(menuSearch).Right, right)
	clicking(popupBack, anyPaint)(p)
	near(t, "the right edge of the code", p.side(keyed("pop:code")).Right, right)
}

func TestLookByKeyboard(t *testing.T) {
	p := open(t, screen{})
	p.lookOf(0)
	round := []string{}
	for range 6 {
		p.press("Tab", 0)
		round = append(round, p.seen().Focus)
	}
	same(t, "Tab goes to", round, []string{"pop:color:blue", "pop:text-color:white", "pop:size:medium", "pop:font", "pop:cancel", "pop:save"})
	p.setFocus(icon("none"))
	for _, step := range []struct{ key, to string }{
		{"ArrowRight", "pop:icon:mic"}, {"ArrowDown", "pop:icon:folder"}, {"ArrowUp", "pop:icon:mic"}, {"ArrowLeft", "pop:icon:none"}, {"ArrowLeft", "pop:icons"}, {"ArrowRight", "pop:icon:none"},
	} {
		p.press(step.key, 0)
		p.focus("after "+step.key, step.to)
	}
	same(t, "moving picks nothing", p.tilesOf("Icon"), "None now, "+sixIcons+", More icons...")
	p.press("ArrowRight", 0)
	p.press(" ", 0)
	p.forward(time.Second)
	same(t, "the space bar picks", strings.Contains(p.tilesOf("Icon"), "Microphone now"), true)
	p.focus("after the space bar", "pop:icon:mic")
	p.setFocus(paint("blue"))
	p.press("ArrowDown", 0)
	p.focus("the next color", "pop:color:orange")
	p.press("Enter", 0)
	same(t, "Enter picks", strings.Contains(p.tilesOf("Icon color"), "Orange now"), true)
}

func TestLookInAContrastTheme(t *testing.T) {
	p := open(t, oneButton(object{"symbol": "media/symbols/folder.png"}))
	p.do("Emulation.setEmulatedMedia", object{"features": []object{{"name": "forced-colors", "value": "active"}, {"name": "prefers-reduced-motion", "value": "reduce"}}})
	p.resize(1150, 950)
	differ := func(what, inner, outer string) {
		t.Helper()
		var is bool
		p.js(`(function (of) { return of('`+inner+`') !== of('`+outer+`'); }(function (s) { return getComputedStyle(document.querySelector(s)).backgroundColor; }))`, &is)
		same(t, what, is, true)
	}
	differ("the small icon in the card shows", ".bglyph-tile .bglyph", "body")
	p.lookOf(0)
	differ("an icon shows", icon("mic")+" .bglyph", popup)
	var stands bool
	p.js(`(function (of) { return of("medium") !== of("small"); }(function (id) { return getComputedStyle(document.querySelector('[data-key="pop:size:' + id + '"]')).outlineStyle; }))`, &stands)
	same(t, "the chosen size stands out", stands, true)
	differ("two colors differ", paint("red")+" .bpaint", paint("green")+" .bpaint")
	if *pictures != "" {
		p.picture(t, "button look contrast theme")
	}
}

func (p *page) contrast(what, front, back string, least float64) {
	p.t.Helper()
	var is float64
	p.js(`(function () {
		var c = document.createElement("canvas").getContext("2d", { willReadFrequently: true });
		function part(rule) {
			var at = rule.split("|"), n = document.querySelector(at[0]), v = getComputedStyle(n)[at[1]];
			return at[1] === "boxShadow" ? v.replace(/ (?:-?[\d.]+px ?)+.*$/, "") : v;
		}
		function light(rules) {
			rules.forEach(function (r) { c.fillStyle = part(r); c.fillRect(0, 0, 1, 1); });
			return Array.from(c.getImageData(0, 0, 1, 1).data).slice(0, 3).map(function (v) { v /= 255; return v <= 0.04045 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4); })
				.reduce(function (s, v, i) { return s + v * [0.2126, 0.7152, 0.0722][i]; }, 0);
		}
		var under = [`+text(p.t, popup+"|backgroundColor")+`, `+text(p.t, back)+`];
		var a = light(under.concat(`+text(p.t, front)+`)), b = light(under);
		return (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05);
	}())`, &is)
	if is < least {
		p.t.Errorf("%s has a contrast of %.2f, want %.1f", what, is, least)
	} else {
		p.t.Logf("%s: %.2f", what, is)
	}
}

func TestLayoutOfTheLook(t *testing.T) {
	alongside(t)
	fresh := func(p *page) {
		clicking(at(9))(p)
		p.write(popupText, "Hello")
		clicking(popupNext)(p)
	}
	cases := map[string]func(*page){
		"step":        func(p *page) { fresh(p); clicking(icon("mic"), paint("orange"))(p) },
		"icons":       func(p *page) { fresh(p); clicking(moreIcons)(p) },
		"color":       func(p *page) { fresh(p); clicking(anyPaint)(p) },
		"own color":   func(p *page) { p.lookOf(0) },
		"plugin":      func(p *page) { p.lookOf(1) },
		"plugin more": func(p *page) { p.lookOf(1); clicking(moreIcons)(p) },
		"problems": func(p *page) {
			fresh(p)
			clicking(popupCancel)(p)
			p.lookOf(0)
			p.next("saveDeviceProfile", object{"file": "save.failed", "change": object{"errors": []object{
				{"page": 1, "position": 0, "field": "symbol", "step": -1, "message": "The symbol is gone."},
				{"page": 1, "position": 0, "field": "color", "step": -1, "message": "The color is unknown."},
				{"page": 1, "position": 0, "field": "font", "step": -1, "message": "The font is gone."},
			}}})
			clicking(popupSave)(p)
		},
	}
	buttons := aProfile("b1",
		aButton(0, "Lights", object{"color": "#1B2540", "symbol": "media/symbols/rocket.png", "font": "media/fonts/A font with a really long name that never ends.ttf"}),
		aButton(1, "Fuel", object{"plugin": "gauges", "pluginValue": "fuel", "pluginText": "{value}", "symbol": "media/symbols/folder.png"}))
	for _, theme := range themes {
		for device, tab := range byName(map[string][2]string{"KB7": {"kb7", "buttons"}, "DisplayPad": {"displaypad", "displaypad:buttons"}}) {
			for name, do := range byName(cases) {
				t.Run(strings.Join([]string{name, device, theme}, " "), func(t *testing.T) {
					t.Parallel()
					p := open(t, screen{theme: theme, width: 1150, height: 950, setup: gauges()})
					p.next("deviceProfile", buttons)
					if device == "KB7" {
						p.wake()
					} else {
						p.visitTab(tab[0], tab[1])
					}
					do(p)
					for _, size := range []struct{ width, height int }{{1150, 950}, {900, 600}} {
						p.resize(size.width, size.height)
						p.pointAway()
						p.layout(t, fmt.Sprintf("button look %s %s %s %d", name, device, theme, size.width))
						var more []float64
						p.js(`[document.querySelector(".bpop-body"), document.querySelector(".bpop-body").parentNode, document.querySelector(".bpop")].map(function (n) { return n.scrollHeight - n.clientHeight; })`, &more)
						if name != "problems" && size.width == 1150 && more[0] > 1 || more[1] > 1 || more[2] > 1 {
							t.Errorf("at %d the body, the middle, and the popup are %v px too high", size.width, more)
						}
						var unlabeled []string
						p.js(`Array.from(testLayout.unlabeled()).filter(function (k) { return k.indexOf("pop:") === 0; })`, &unlabeled)
						same(t, "the fields without a visible label", unlabeled, []string{})
					}
					if name == "step" {
						p.contrast("an icon", icon("folder")+" .bglyph|backgroundColor", icon("folder")+"|backgroundColor", 3)
						p.contrast("the ring of the chosen icon", icon("mic")+"|boxShadow", icon("mic")+"|backgroundColor", 3)
						p.contrast("the sign of any color", anyPaint+"|color", anyPaint+"|backgroundColor", 3)
						p.contrast("None", icon("none")+"|color", icon("none")+"|backgroundColor", 4.5)
						for _, id := range []string{"blue", "orange", "green", "red", "purple", "yellow", "white", "dark"} {
							var line string
							p.js(`getComputedStyle(document.querySelector('`+paint(id)+` .bpaint')).boxShadow`, &line)
							if line == "none" {
								p.contrast("the color "+id, paint(id)+" .bpaint|backgroundColor", paint(id)+"|backgroundColor", 3)
							} else {
								p.contrast("the line of the color "+id, paint(id)+" .bpaint|boxShadow", paint(id)+"|backgroundColor", 3)
							}
						}
					}
				})
			}
		}
	}
}
