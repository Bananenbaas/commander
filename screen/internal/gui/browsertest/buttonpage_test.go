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
		TestButtonPageShowsTheChosenButton, TestButtonPageByKeyboard, TestButtonPagePages, TestButtonPageOlderRead,
		TestButtonPageThatDoesNotLoad, TestButtonPicturesThatFail, TestButtonPicturesDrawnAgain, TestButtonPictureOfAnOlderFile,
		TestButtonCards, TestButtonCardsOfRareButtons, TestButtonPageHeads, TestButtonPageHeadsStandStill, TestButtonPageKeepsTheWidths, TestButtonPageWithoutButtons,
		TestButtonPageLeavesTheDeviceAlone, TestButtonSigns, TestButtonDraft, TestLayoutOfTheButtonPage,
	)
}

const (
	firstCard  = ".bcard:nth-of-type(1)"
	secondCard = ".bcard:nth-of-type(2)"
	plainFont  = "Font: Barlow Condensed SemiBold"
	onPress    = "When to run: When you press it"
)

func (p *page) places() int {
	p.t.Helper()
	var n int
	p.js(`Array.from(document.querySelectorAll('[data-key^="place:"]')).filter(testPage.shows).length`, &n)
	return n
}

func (p *page) lines(card string) []string {
	p.t.Helper()
	var out []string
	p.js(`Array.from(document.querySelectorAll(`+text(p.t, card+" .bline")+`)).map(function (n) {
		var said = function (e) { return Array.from(e.querySelectorAll(":scope > *")).map(function (c) {
			return c.children.length ? Array.from(c.children).map(function (k) { return k.textContent; }).join(" ") : c.textContent;
		}).filter(Boolean).join(" "); };
		return [said(n.querySelector("dt")), said(n.querySelector("dd"))].filter(Boolean).join(": ");
	})`, &out)
	return out
}

func (p *page) wake() {
	p.t.Helper()
	p.js(`window.dispatchEvent(new Event("focus")), 0`, nil)
	p.forward(time.Second)
}

func (p *page) label(selector string) string {
	p.t.Helper()
	var out string
	p.js("document.querySelector("+text(p.t, selector)+`).getAttribute("aria-label")`, &out)
	return out
}

func aButton(position int, title string, more object) object {
	b := object{
		"page": 1, "position": position, "title": title, "titleX": nil, "titleY": nil, "titleOnKey": false, "titleSize": "", "font": "", "label": "", "color": "",
		"symbol": "", "picture": "", "pictureZoom": nil, "pictureX": nil, "pictureY": nil, "steps": []object{{"keys": []string{"A"}}},
		"hold": false, "confirmMs": 0, "state": "", "plugin": "", "pluginValue": "", "pluginText": "",
		"frame": true, "hideTitle": false, "symbolSize": nil, "titleColor": "#FFFFFF",
	}
	for key, v := range more {
		b[key] = v
	}
	return b
}

func aProfile(version string, buttons ...object) object {
	return object{"change": object{"version": version, "buttons": append([]object{}, buttons...)}}
}

func TestButtonPageShowsTheChosenButton(t *testing.T) {
	p := open(t, screen{})
	same(t, "the places on page 1", p.places(), 12)
	p.click(keyed("place:5"))
	p.forward(time.Second)
	same(t, "what it shows", p.lines(firstCard), []string{"Text: Reset", "Icon: None", "Icon color: #FF5C5C", plainFont})
	same(t, "what it does", p.lines(secondCard), []string{"Press keys: Alt Y", "When to run: After you hold it for 1.5 s"})
	p.choose(keyed("place:8"))
	same(t, "what an empty place shows", p.say(firstCard), "What this button shows / Nothing / Change")
	same(t, "what an empty place does", p.say(secondCard), "What this button does / Nothing / Change")
	p.click(keyed("bpage:3"))
	p.forward(time.Second)
	same(t, "the places on page 3", p.places(), 11)
	same(t, "the calls that save", p.savesAsked(), "")
}

func TestButtonPageByKeyboard(t *testing.T) {
	each(t, map[string]struct {
		page, tab, before, down, last, next string
	}{
		"KB7":        {"kb7", "buttons", "tab:buttons", "place:3", "place:2", "bpage:1"},
		"DisplayPad": {"displaypad", "displaypad:buttons", "displaypad:service:off", "place:6", "place:5", ""},
	}, func(t *testing.T, c struct {
		page, tab, before, down, last, next string
	}) {
		p := open(t, screen{})
		p.visitTab(c.page, c.tab)
		p.setFocus(keyed(c.before))
		p.press("Tab", 0)
		p.focus("after Tab", "place:0")
		p.press("ArrowLeft", 0)
		p.focus("after ArrowLeft on the first place", "place:0")
		p.press("ArrowUp", 0)
		p.focus("after ArrowUp on the first place", "place:0")
		p.press("ArrowRight", 0)
		p.focus("after ArrowRight", "place:1")
		same(t, "the chosen place", p.say(".bplace[aria-pressed=true]"), p.say(keyed("place:1")))
		p.press("ArrowLeft", 0)
		p.press("ArrowDown", 0)
		p.focus("after ArrowDown", c.down)
		p.press("ArrowUp", 0)
		for range 7 {
			p.press("ArrowRight", 0)
		}
		p.focus("at the end of the row", c.last)
		p.press("Tab", 0)
		if got := p.seen().Focus; strings.HasPrefix(got, "place:") || c.next != "" && got != c.next {
			t.Errorf("Tab went to %q, want %q", got, c.next)
		}
	})
}

func TestButtonPagePages(t *testing.T) {
	p := open(t, screen{})
	same(t, "the row of pages", p.say(".bpages"), "Page / 1 / 2 / 3")
	p.click(keyed("place:4"))
	p.click(keyed("bpage:2"))
	p.forward(time.Second)
	p.focus("after page 2 was clicked", "bpage:2")
	same(t, "the chosen place of page 2", p.label(".bplace[aria-pressed=true]"), "Row 1, column 1: Notes")
	same(t, "what it does", p.lines(secondCard), []string{`Open a file: C:\Example\notes.txt`, onPress})
	p.press("ArrowRight", 0)
	p.focus("after ArrowRight", "bpage:3")
	p.press("ArrowRight", 0)
	p.focus("after ArrowRight on the last page", "bpage:1")
	same(t, "the page", p.label(".bplaces"), "Buttons on page 1")
	p.visitTab("displaypad", "displaypad:buttons")
	var rows int
	p.js(`document.querySelectorAll('#main [data-key^="bpage:"], #main .bpages').length`, &rows)
	same(t, "the pages of the DisplayPad", rows, 0)
	if said := p.say("#main"); strings.Contains(said, "Page") {
		t.Errorf("the DisplayPad says something about pages: %s", said)
	}
	same(t, "the places of the DisplayPad", p.places(), 12)
	same(t, "their name", p.label(".bplaces"), "Buttons")
}

func TestButtonPageOlderRead(t *testing.T) {
	older := aProfile("b0", aButton(0, "Older", nil))
	older["wait"] = true
	p := open(t, screen{plans: map[string]object{"deviceProfile": older}})
	same(t, "the places before an answer", p.places(), 0)
	p.wake()
	same(t, "the first place", p.label(keyed("place:0")), "Row 1, column 1: Lights")
	p.release("deviceProfile", 1)
	p.forward(time.Second)
	same(t, "the first place after the older answer", p.label(keyed("place:0")), "Row 1, column 1: Lights")
	same(t, "what it shows", p.lines(firstCard)[0], "Text: Lights")
}

func TestButtonPageThatDoesNotLoad(t *testing.T) {
	locked := object{"error": "deviceProfile: the file is used by another program"}
	p := open(t, screen{plans: map[string]object{"deviceProfile": locked}})
	same(t, "the errors", p.seen().Errors, []string{"Could not read the game profile Space Trader. The file is used by another program."})
	same(t, "the places", p.places(), 0)
	p.wake()
	same(t, "the errors once it loads", p.seen().Errors, []string{})
	same(t, "the places once it loads", p.places(), 12)
	p.next("deviceProfile", locked)
	p.wake()
	same(t, "the errors when it stops loading", p.seen().Errors, []string{"Could not read the game profile Space Trader. The file is used by another program."})
	same(t, "the places when it stops loading", p.places(), 0)
}

func TestButtonPicturesThatFail(t *testing.T) {
	p := open(t, screen{plans: map[string]object{"renderButton": {"error": "renderButton: the symbol can't be read: it is gone"}}})
	same(t, "the place", p.say(keyed("place:0")), "!")
	same(t, "the errors", p.seen().Errors, []string{"Could not draw this button. The symbol can't be read: it is gone."})
	same(t, "the first card", p.lines(firstCard)[0], "Text: Lights")
	p.click(keyed("place:1"))
	p.forward(time.Second)
	same(t, "the errors at another button", p.seen().Errors, []string{})
}

func (p *page) pictureOf(place string) bool {
	p.t.Helper()
	var has bool
	p.js(`(function (n) { return testPage.shows(n) && /^data:image/.test(n.getAttribute("src") || ""); }(document.querySelector(`+text(p.t, keyed(place)+" img")+`)))`, &has)
	return has
}

func TestButtonPicturesDrawnAgain(t *testing.T) {
	p := open(t, screen{})
	p.fromNow()
	p.wake()
	same(t, "the pictures asked for the same file", len(p.asked("renderButton")), 0)
	p.next("deviceProfile", object{"change": object{"version": "b2"}})
	p.next("renderButton", object{"wait": true})
	p.fromNow()
	p.wake()
	same(t, "the pictures asked for a changed file", len(p.asked("renderButton")), 8)
	same(t, "the picture while it is drawn again", p.pictureOf("place:0"), true)
	p.release("renderButton", 1)
	same(t, "the picture after that", p.pictureOf("place:0"), true)
}

func TestButtonPictureOfAnOlderFile(t *testing.T) {
	p := open(t, screen{plans: map[string]object{"renderButton": {"wait": true, "error": "renderButton: the symbol can't be read"}}})
	same(t, "the place without a picture", p.say(keyed("place:0")), "Lights")
	p.next("deviceProfile", object{"change": object{"version": "b2"}})
	p.wake()
	same(t, "the picture of the newer file", p.pictureOf("place:0"), true)
	p.release("renderButton", 1)
	p.forward(time.Second)
	same(t, "the place after the older answer", p.say(keyed("place:0")), "")
	same(t, "the picture after the older answer", p.pictureOf("place:0"), true)
}

func TestButtonCards(t *testing.T) {
	type cards struct {
		on, place   string
		shows, does []string
	}
	written := func(name, color string) []string {
		return []string{"Text: " + name, "Icon: None", "Icon color: " + color, plainFont}
	}
	each(t, map[string]struct {
		page, tab string
		cards     []cards
	}{
		"KB7": {"kb7", "buttons", []cards{
			{"1", "0", written("Lights", "Blue"), []string{"Press keys: L", onPress}},
			{"1", "1", written("Horn", "Orange"), []string{"Press keys: H", "When to run: While you hold it"}},
			{"1", "2", written("Map", "#7A3DFF"), []string{"1 Press keys: M", "2 Wait: 400 ms", "3 Press keys: M", onPress}},
			{"1", "3", written("Radio", "Green"), []string{"1 Press keys: Alt R", "2 Turn a status light on or off: Radio", onPress}},
			{"1", "4", written("Camera", "Blue"), []string{"Press keys: Tab", onPress}},
			{"1", "6", written("Chat", "Blue"), []string{"1 Start a program: chat.exe --minimized", "2 Open a website: https://example.invalid/chat", onPress}},
			{"2", "0", written("Notes", "#7A3DFF"), []string{`Open a file: C:\Example\notes.txt`, onPress}},
			{"2", "1", written("Record", "Blue"), []string{"Press keys: Ctrl F9", onPress}},
		}},
		"DisplayPad": {"displaypad", "displaypad:buttons", []cards{
			{"", "0", written("Power", "#FF5C5C"), []string{"Press keys: U", onPress}},
			{"", "1", written("Shields", "Blue"), []string{"Press keys: O", onPress}},
			{"", "2", written("Engines", "Green"), []string{"Press keys: I", onPress}},
			{"", "3", []string{"Plugin: Fuel", "Icon: None", "Icon color: Orange", plainFont}, []string{"Plugin action: Refuel", onPress}},
			{"", "4", written("Chat", "#7A3DFF"), []string{"1 Start a program: chat.exe --minimized", "2 Open a website: https://example.invalid/chat", onPress}},
			{"", "6", written("Map", "Blue"), []string{"Press keys: F2", onPress}},
			{"", "11", written("Desktop", "#7A3DFF"), []string{"Switch game profile: Desktop", onPress}},
		}},
	}, func(t *testing.T, c struct {
		page, tab string
		cards     []cards
	}) {
		p := open(t, screen{})
		p.visitTab(c.page, c.tab)
		for _, one := range c.cards {
			if one.on != "" {
				p.click(keyed("bpage:" + one.on))
			}
			p.click(keyed("place:" + one.place))
			p.forward(time.Second)
			same(t, "what "+one.on+"/"+one.place+" shows", p.lines(firstCard), one.shows)
			same(t, "what "+one.on+"/"+one.place+" does", p.lines(secondCard), one.does)
		}
	})
}

func TestButtonCardsOfRareButtons(t *testing.T) {
	step := func(s object) []object { return []object{s} }
	each(t, map[string]struct {
		more        object
		shows, does []string
	}{
		"a picture": {
			object{"picture": `media/pictures/evening.sky.png`, "steps": step(object{"open": `D:\Files`})},
			[]string{"Picture: evening.sky"}, []string{`Open a folder: D:\Files`, onPress},
		},
		"an icon and a font of its own": {
			object{"symbol": "media/symbols/rocket.png", "font": "media/fonts/Example.ttf", "color": "#ff4d6d", "steps": step(object{"open": "www.example.invalid"})},
			[]string{"Text: X", "Icon: rocket", "Icon color: Red", "Font: Example"}, []string{"Open a website: www.example.invalid", onPress},
		},
		"a plugin that is gone": {
			object{"plugin": "gone", "pluginValue": "speed", "pluginText": "{value}", "steps": step(object{"plugin": "gone", "action": "fire"})},
			[]string{"Plugin: speed", "Icon: None", "Icon color: Blue", plainFont}, []string{"Plugin action: fire", onPress},
		},
		"no steps": {
			object{"title": "", "steps": []object{}},
			[]string{"Text: None", "Icon: None", "Icon color: Blue", plainFont}, nil,
		},
		"only a status light": {
			object{"steps": []object{}, "state": "Radio"},
			[]string{"Text: X", "Icon: None", "Icon color: Blue", plainFont}, []string{"Turn a status light on or off: Radio", onPress},
		},
		"a step without a form": {
			object{"steps": step(object{}), "confirmMs": 1250},
			[]string{"Text: X", "Icon: None", "Icon color: Blue", plainFont}, []string{"A step Commander can't show", "When to run: After you hold it for 1.25 s"},
		},
		"arguments": {
			object{"steps": step(object{"run": "a.exe", "args": []string{"two words", "x"}}), "confirmMs": 2000},
			[]string{"Text: X", "Icon: None", "Icon color: Blue", plainFont}, []string{`Start a program: a.exe "two words" x`, "When to run: After you hold it for 2 s"},
		},
		"nothing to open": {
			object{"steps": step(object{"open": ""})},
			[]string{"Text: X", "Icon: None", "Icon color: Blue", plainFont}, []string{"Open a website, file, or folder: None", onPress},
		},
	}, func(t *testing.T, c struct {
		more        object
		shows, does []string
	}) {
		p := open(t, screen{plans: map[string]object{"deviceProfile": aProfile("b1", aButton(0, "X", c.more))}})
		same(t, "what it shows", p.lines(firstCard), c.shows)
		same(t, "what it does", p.lines(secondCard), c.does)
	})
}

func TestButtonPageHeads(t *testing.T) {
	lead := func(p *page) string {
		var out string
		p.js(`document.querySelector("#main .lead").textContent`, &out)
		return out
	}
	p := open(t, screen{})
	const kb7 = "Turtle Beach Command Series \u00b7 touchscreen, per-key lighting, volume mixer \u00b7 3 of 5 profiles in use"
	same(t, "the line of the KB7", lead(p), kb7+" \u00b7 9 of 15 pictures in use")
	var under int
	p.js(`document.querySelectorAll("#main .kb7count").length`, &under)
	same(t, "the lines under the profiles", under, 0)
	p.visitTab("kb7", "lighting")
	same(t, "the line on another tab", lead(p), kb7+" \u00b7 9 of 15 pictures in use")
	p.next("deviceProfile", object{"change": object{"picturesUsed": 10, "version": "b2"}})
	p.wake()
	same(t, "the line after a change", lead(p), kb7+" \u00b7 10 of 15 pictures in use")

	for _, tab := range []string{"displaypad:buttons", "displaypad:screen", "displaypad:advanced"} {
		p.visitTab("displaypad", tab)
		same(t, "the line of the DisplayPad", lead(p), "Mountain DisplayPad \u00b7 12 buttons with a screen each")
		var above bool
		p.js(`(function (chips, tabs) {
			return testPage.shows(chips) && chips.getBoundingClientRect().bottom < tabs.getBoundingClientRect().top;
		}(document.querySelector('#main [aria-label="Game profiles"]'), document.querySelector('#main [role="tablist"]')))`, &above)
		same(t, "the profiles stand above the tabs on "+tab, above, true)
	}
	p.visitTab("displaypad", "displaypad:buttons")
	p.click(`#main [data-key="displaypad:game:profiles/deep-dive.toml"]`)
	p.forward(time.Second)
	p.focus("after another profile was clicked", "displaypad:game:profiles/deep-dive.toml")
	same(t, "the tab", p.seen().Tab, "displaypad:buttons")
	same(t, "the places", p.places(), 12)
}

func TestButtonPageHeadsStandStill(t *testing.T) {
	where := func(p *page) string {
		var out string
		p.js(`Array.from(document.querySelectorAll('#main .lead, #main .phead ~ .chips, #main .chips.above, #main [role="tab"]')).map(function (n) {
			var r = n.getBoundingClientRect();
			return [n.textContent, Math.round(r.left), Math.round(r.top)].join(" ");
		}).join("\n")`, &out)
		return out
	}
	for name, tabs := range byName(map[string][]string{
		"kb7":        {"buttons", "lighting", "mixer", "screen", "advanced"},
		"displaypad": {"displaypad:buttons", "displaypad:screen", "displaypad:advanced"},
	}) {
		p := open(t, screen{width: 1150, height: 950})
		p.visitTab(name, tabs[0])
		first := where(p)
		for _, tab := range tabs[1:] {
			p.click(keyed("tab:" + tab))
			p.forward(time.Second)
			same(t, "the head on "+tab, where(p), first)
		}
	}
}

func TestButtonPageKeepsTheWidths(t *testing.T) {
	p := open(t, screen{width: 1920, height: 1060, state: "owed"})
	width := func(selector string) int {
		var out int
		p.js("Math.round(document.querySelector("+text(t, selector)+").getBoundingClientRect().width)", &out)
		return out
	}
	page, notice, tabs := width(".bpage"), width("#main .banner"), width("#main .tabs")
	same(t, "the width of the page", page, 1100)
	p.visitTab("kb7", "mixer")
	same(t, "the width of the row of tabs on another tab", width("#main .tabs"), tabs)
	same(t, "the width of a notice on another tab", width("#main .banner"), notice)
}

func TestButtonPageWithoutButtons(t *testing.T) {
	p := open(t, screen{})
	p.visitTab("displaypad", "displaypad:buttons")
	p.next("deviceProfile", aProfile("n1"))
	p.click(`#main [data-key="displaypad:game:profiles/deep-dive.toml"]`)
	p.forward(time.Second)
	same(t, "the line under the cards", p.say(".bnote"), "This profile has no buttons yet. Until you add one, the DisplayPad shows Desktop's buttons. / "+dragHint)
	p.click(`#main [data-key="displaypad:game:desktop"]`)
	p.forward(time.Second)
	same(t, "the line at a profile with buttons", p.say(".bnote"), dragHint)
}

func TestButtonPageLeavesTheDeviceAlone(t *testing.T) {
	p := open(t, screen{})
	p.fromNow()
	for _, key := range []string{"place:0", "place:9", "bpage:2", "place:1"} {
		p.choose(keyed(key))
		for _, open := range []string{"Enter", " "} {
			p.press(open, 0)
			p.forward(time.Second)
			p.press("Escape", 0)
			p.forward(time.Second)
		}
	}
	p.press("s", withCtrl)
	p.forward(time.Second)
	same(t, "the calls that save", p.savesAsked(), "")
	p.bar("after all that", "")
	for _, c := range p.calls()[p.from:] {
		if c.Call != "renderButton" && c.Call != "__height" {
			t.Errorf("the page asked %s", c.Call)
		}
	}
}

func TestButtonSigns(t *testing.T) {
	p := open(t, screen{})
	var empty []string
	p.js(`["help", "plus", "text", "plugin", "picture", "more", "up", "down", "remove", "bin", "drop", "warning"].filter(function (name) {
		var svg = window.CommanderSigns.sign(name);
		svg.style.width = svg.style.height = "24px";
		document.querySelector(".bpage").appendChild(svg);
		var is = svg.getBBox();
		svg.remove();
		return svg.getAttribute("aria-hidden") !== "true" || is.width < 6 || is.height < 10 || is.x < 0 || is.y < 0 || is.x + is.width > 24 || is.y + is.height > 24;
	})`, &empty)
	same(t, "the signs that draw nothing or stand outside their box", empty, []string{})
}

func TestButtonDraft(t *testing.T) {
	p := open(t, screen{})
	for script, want := range byName(map[string]string{
		`D.hasPlace(d, 1, 11)`:                                          `true`,
		`D.hasPlace(d, 1, 12)`:                                          `false`,
		`D.hasPlace(d, 1, -1)`:                                          `false`,
		`D.hasPlace(d, 3, 11)`:                                          `false`,
		`D.hasPlace(d, 4, 0)`:                                           `false`,
		`D.find([b], 2, 5).title`:                                       `"T"`,
		`D.find([b], 1, 5)`:                                             `null`,
		`D.sorted([b, D.newButton(d, 1, 7)]).map(at)`:                   `["1:7","2:5"]`,
		`D.same([b], [Object.assign({ position: 5, page: 2 }, b)])`:     `true`,
		`D.same([b], [Object.assign({}, b, { title: "U" })])`:           `false`,
		`D.lookKey(b) === D.lookKey(Object.assign({}, b, moved))`:       `true`,
		`D.lookKey(b) === D.lookKey(Object.assign({}, b, { font: 1 }))`: `false`,
		`[D.newButton(d, 1, 0).titleX, D.newButton(e, 1, 0).titleX]`:    `[null,0.5]`,
		`D.newButton(d, 1, 0).color`:                                    `"#00AAFF"`,
		`[{ keys: [] }, { waitMs: 0 }, { run: "" }, { open: "" }, { plugin: "" }, { game: "" }, {}].map(D.stepKind)`: `["keys","wait","run","open","plugin","game",""]`,
		`D.splitArgs(' a "b c"  "" d"e f" ')`:                                             `["a","b c","","de f"]`,
		`D.joinArgs(["a", "b c", "", 'd"e'])`:                                             `"a \"b c\" \"\" \"d\"\"e\""`,
		`D.splitArgs(D.joinArgs(["a", "b c", "", 'd"e', '"', '""', 'C:\\x y\\', ' " ']))`: `["a","b c","","d\"e","\"","\"\"","C:\\x y\\"," \" "]`,
		`D.splitArgs('--x="" "a b')`:                                                      `["--x=","a b"]`,
		`D.joinArgs(null)`:                                                                `""`,
	}) {
		var got string
		p.js(`(function () {
			var D = window.CommanderButtonDraft;
			var d = { id: "x", columns: 3, rows: 4, pages: [1, 2, 3], missing: [{ page: 3, position: 11 }], newTitle: null };
			var e = Object.assign({}, d, { newTitle: { x: 0.5, y: 0.25 } });
			var b = Object.assign(D.newButton(d, 2, 5), { title: "T" });
			var moved = { page: 1, position: 1, steps: [{ keys: ["A"] }], hold: true };
			var at = function (x) { return x.page + ":" + x.position; };
			return JSON.stringify(`+script+`);
		}())`, &got)
		same(t, script, got, want)
	}
}

func TestLayoutOfTheButtonPage(t *testing.T) {
	alongside(t)
	seen := []struct{ width, height int }{{1150, 950}, {900, 600}, {1410, 1284}, {2560, 1440}}
	for _, theme := range themes {
		for _, at := range buttonPages {
			t.Run(at.name+" "+theme, func(t *testing.T) {
				t.Parallel()
				p := open(t, screen{theme: theme})
				p.buttonPage(at.name, at.page, at.tab)
				for _, size := range seen {
					p.resize(size.width, size.height)
					for what, key := range byName(map[string]string{"button": at.full, "empty": at.empty}) {
						p.choose(keyed(key))
						p.pointAway()
						p.js(`document.getElementById("main").scrollTop = 0`, nil)
						p.layout(t, fmt.Sprintf("button page %s %s %s %d", at.name, what, theme, size.width))
					}
				}
			})
		}
	}
}
