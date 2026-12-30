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
		TestPartsOfThePopup, TestWhatAPartGets, TestOneLevelDeeper, TestLoupeInThePopup, TestKindsOfAButton, TestKindsWithoutAPart,
		TestFieldsWithALabel, TestChoicesAndTiles, TestExplanationOfAField, TestPopupStandsInThePage, TestLinesOfThePopup, TestTextOnTwoLines, TestNamesOfTheSteps, TestPopupInAContrastTheme, TestLayoutOfThePopup,
	)
}

const testParts = `(function () {
	window.testLog = [];
	window.testCtx = null;
	window.testPart = function (name, more) {
		return { create: function (ctx) {
			window.testCtx = ctx;
			var node = document.createElement("div");
			var button = document.createElement("button");
			button.dataset.key = "pop:test:" + name;
			button.textContent = name;
			node.appendChild(button);
			testLog.push(name + " made");
			var said = function (what) { return function () { testLog.push(name + " " + what); }; };
			return Object.assign({ node: node, refresh: said("drawn"), end: said("ended"), focus: function () { button.focus(); } }, more && more(ctx, node));
		} };
	};
}()), 0`

func (p *page) log() string {
	p.t.Helper()
	var out []string
	p.js(`testLog.splice(0)`, &out)
	return strings.Join(out, ", ")
}

func TestPartsOfThePopup(t *testing.T) {
	p := open(t, screen{})
	p.js(testParts, nil)
	p.js(`["crop", "words", "look", "does"].forEach(function (n) { CommanderButtonParts[n] = testPart(n); })`, nil)
	clicking(at(0), changeShows)(p)
	same(t, "the parts in step 1", p.log(), "")
	clicking(keyed("pop:step:2"))(p)
	same(t, "the parts in step 2", p.log(), "words made, crop made, look made, words drawn, crop drawn, look drawn")
	p.focus("in step 2", "pop:test:words")
	p.js(`testCtx.edit("color", function (w) { w.color = "#FF0000"; })`, nil)
	same(t, "the parts after a change", p.log(), "words drawn, crop drawn, look drawn")
	p.focus("after a change", "pop:test:words")
	clicking(keyed("pop:step:1"))(p)
	same(t, "the parts after another step", p.log(), "words ended, crop ended, look ended")
	clicking(keyed("pop:step:2"))(p)
	p.log()
	p.resize(1150, 950)
	same(t, "the parts after a resize", p.log(), "words drawn, crop drawn, look drawn")
	p.press("Escape", 0)
	same(t, "the parts after Escape", p.log(), "words ended, crop ended, look ended")
	clicking(changeDoes)(p)
	same(t, "the parts at Change of what it does", p.log(), "does made, does drawn")
	p.fromNow()
	p.js(`testCtx.edit("color", function (w) { w.color = "#FF0000"; })`, nil)
	p.log()
	clicking(popupSave)(p)
	same(t, "the parts after Save", p.log(), "does ended")
	same(t, "the calls", p.savesAsked(), "saveDeviceProfile")
	same(t, "the color", p.lines(firstCard)[2], "Icon color: #FF0000")
}

func TestWhatAPartGets(t *testing.T) {
	ask := func(p *page, script string) string {
		t.Helper()
		var out string
		p.js(`JSON.stringify((function (ctx) { return `+script+`; }(testCtx)))`, &out)
		return out
	}
	p := open(t, screen{})
	p.js(testParts, nil)
	p.js(`CommanderButtonParts.does = testPart("does", function (ctx) {
		return { refresh: function () { testLog.push([ctx.errors("action"), ctx.errors("action", 0), ctx.errors("mode")].join("/")); } };
	})`, nil)
	clicking(at(3), changeDoes)(p)
	for script, want := range byName(map[string]string{
		`[ctx.place, ctx.isNew, ctx.device.id, typeof ctx.api.call, typeof ctx.pictures.get, typeof ctx.words.popup.save]`: `[{"page":1,"position":3},false,"kb7","function","function","string"]`,
		`ctx.step()`:                   `3`,
		`ctx.states()`:                 `["Radio"]`,
		`ctx.games()[0]`:               `"Desktop"`,
		`Array.isArray(ctx.plugins())`: `true`,
		`ctx.work.steps`:               `[{"keys":["LAlt","R"]},{"state":"Radio"}]`,
		`[ctx.button().title, ctx.button().position, ctx.list().length, ctx.list()[3].title]`: `["Radio",3,9,"Radio"]`,
	}) {
		same(t, script, ask(p, script), want)
	}
	p.log()
	same(t, "the list after a change", ask(p, `(ctx.edit("title", function (w) { w.text = "Set"; }), [ctx.list()[3].title, ctx.list().length])`), `["Set",9]`)
	same(t, "the errors at first", p.log(), "//")
	same(t, "an option the steps don't allow", ask(p, `(ctx.edit("action", function (w) { w.when = "while"; w.steps = [{ waitMs: 5 }]; }), ctx.work.when)`), `"press"`)
	p.log()

	p.next("saveDeviceProfile", object{"file": "save.failed", "change": object{"errors": []object{
		{"page": 1, "position": 3, "field": "action", "step": 0, "message": "The first step."},
		{"page": 1, "position": 3, "field": "action", "step": -1, "message": "All steps."},
		{"page": 1, "position": 3, "field": "mode", "step": -1, "message": "The way."},
		{"page": 1, "position": 3, "field": "label", "step": -1, "message": "The label."},
	}}})
	clicking(popupSave)(p)
	same(t, "the errors after a save", p.log(), "All steps./The first step./The way.")
	same(t, "what no part shows", p.footSays(), "The label.")
	p.js(`testCtx.edit("state", function () {})`, nil)
	same(t, "the errors after a change of the status light", p.log(), "/The first step./The way.")
	p.js(`testCtx.edit("action", function () {})`, nil)
	same(t, "the errors after a change of the steps", p.log(), "//The way.")
	p.js(`testCtx.say("Recording.")`, nil)
	same(t, "the line a part says", p.footSays(), "Recording.")
	p.js(`testCtx.say("")`, nil)
	same(t, "the line when it says nothing more", p.footSays(), "The label.")
	p.js(`testCtx.say("Recording."), testCtx.edit("title", function () {})`, nil)
	same(t, "the line after a change", p.footSays(), "The label.")
}

func TestOneLevelDeeper(t *testing.T) {
	const down = `testCtx.deeper("icons", testPart("icons").create, "pop:test:look")`
	p := open(t, screen{})
	p.js(testParts, nil)
	p.js(`CommanderButtonParts.look = testPart("look")`, nil)
	clicking(at(8))(p)
	p.write(popupText, "Hello")
	clicking(popupNext)(p)
	p.log()
	p.js(down, nil)
	same(t, "the parts one level deeper", p.log(), "icons made, icons drawn")
	p.focus("one level deeper", "pop:test:icons")
	same(t, "the step's own part shows", p.visible(keyed("pop:test:look")), false)
	same(t, "the steps", p.steps()[1], "2 How this button looks now")
	same(t, "the foot", p.foot(), "Cancel, Back, Next blue off")
	p.press("Escape", 0)
	p.popupOpen("after Escape", true)
	same(t, "the parts after Escape", p.log(), "icons ended, look drawn")
	p.focus("after Escape", "pop:test:look")
	same(t, "the foot after Escape", p.foot(), "Cancel, Back, Next blue")
	p.js(down, nil)
	clicking(popupBack)(p)
	same(t, "the step after Back", p.steps()[1], "2 How this button looks now")
	p.focus("after Back", "pop:test:look")
	p.js(down, nil)
	p.log()
	p.js(`testCtx.edit("symbol", function (w) { w.symbol = "a.png"; }), testCtx.up()`, nil)
	same(t, "the parts after a choice", p.log(), "icons drawn, icons ended, look drawn")
	p.focus("after a choice", "pop:test:look")
	p.js(down, nil)
	p.js(`testCtx.deeper("color", testPart("color").create, "pop:test:look")`, nil)
	same(t, "one level in place of the other", p.log(), "icons made, icons drawn, icons ended, color made, color drawn")
	p.js(`window.testOwn = ["Escape", "Enter"], document.querySelector(".bpop-body").addEventListener("keydown", function (e) {
		if (testOwn.indexOf(e.key) >= 0) { testOwn.splice(testOwn.indexOf(e.key), 1); testLog.push("own " + e.key); e.preventDefault(); }
	}, true)`, nil)
	p.press("Escape", 0)
	p.press("Enter", 0)
	same(t, "keys a part takes for itself", p.log(), "own Escape, own Enter")
	same(t, "the foot after them", p.foot(), "Cancel, Back, Next blue off")
	clicking(keyed("pop:step:1"))(p)
	same(t, "the parts after another step", p.log(), "color ended, look ended")
	clicking(popupCancel)(p)

	clicking(at(0), changeShows, keyed("pop:step:2"))(p)
	p.js(down, nil)
	same(t, "the foot at Change", p.foot(), "Cancel, Back, Save blue")
	p.fromNow()
	clicking(popupSave)(p)
	same(t, "the calls", p.savesAsked(), "saveDeviceProfile")
	p.popupOpen("after Save", false)
}

func TestLoupeInThePopup(t *testing.T) {
	p := open(t, screen{})
	p.js(testParts, nil)
	p.js(`window.testLarge = true, CommanderButtonLoupe.create = testPart("loupe", function () {
		return { closeFirst: function () { var was = testLarge; testLarge = false; return was; } };
	}).create`, nil)
	clicking(at(0), changeShows)(p)
	same(t, "the small view", p.log(), "loupe made, loupe drawn")
	same(t, "it stands beside the fields", p.visible(".bpop-side "+keyed("pop:test:loupe")), true)
	p.js(`testCtx.edit("title", function (w) { w.text = "Set"; })`, nil)
	same(t, "the small view after a change", p.log(), "loupe drawn")
	p.press("Escape", 0)
	p.popupOpen("after the first Escape", true)
	p.press("Escape", 0)
	p.popupOpen("after the second Escape", false)
	same(t, "the small view at the end", strings.HasSuffix(p.log(), "loupe ended"), true)
}

func (p *page) tiles() string {
	p.t.Helper()
	var out []string
	p.js(`Array.from(document.querySelectorAll('[data-key^="pop:kind:"]')).filter(testPage.shows).map(function (n) {
		return n.textContent + (n.getAttribute("aria-pressed") === "true" ? " now" : "");
	})`, &out)
	return strings.Join(out, ", ")
}

func TestKindsOfAButton(t *testing.T) {
	const parts = `CommanderButtonParts.picture = testPart("picture", function () { return { begin: function () { testLog.push("picture begins"); } }; }),
		CommanderButtonParts.value = testPart("value", function () { return { begin: function () { testLog.push("value begins"); } }; }), 0`
	kind := func(name string) string { return keyed("pop:kind:" + name) }
	p := open(t, screen{})
	p.js(testParts, nil)
	p.js(parts, nil)
	clicking(at(0), changeShows)(p)
	same(t, "the kinds on the KB7", p.tiles(), "Text now, Plugin, Picture")
	clicking(popupCancel)(p)

	p.visitTab("displaypad", "displaypad:buttons")
	clicking(at(0), changeShows)(p)
	same(t, "the kinds on the DisplayPad", p.tiles(), "Text now, Plugin, Picture")
	p.log()
	clicking(kind("picture"))(p)
	same(t, "the parts after Picture", p.log(), "picture made, picture drawn, picture begins")
	same(t, "the kinds after Picture", p.tiles(), "Text, Plugin, Picture now")
	same(t, "the text field after Picture", p.visible(popupText), false)
	var show string
	p.js(`testCtx.work.show`, &show)
	same(t, "what the button shows before one is chosen", show, "text")
	p.js(`testCtx.edit("picture", function (w) { w.show = "picture"; w.picture.path = "media/pictures/a.png"; })`, nil)
	p.log()
	clicking(kind("text"))(p)
	same(t, "the parts after Text", p.log(), "picture ended")
	same(t, "the text after Text", p.value(popupText), "Power")
	p.focus("after Text", "pop:text")
	clicking(kind("picture"))(p)
	same(t, "the parts with a picture that was chosen", p.log(), "picture made, picture drawn")
	p.js(`testCtx.work.show`, &show)
	same(t, "what the button shows with it", show, "picture")
	clicking(kind("plugin"))(p)
	same(t, "the parts after Plugin", p.log(), "picture ended, value made, value drawn, value begins")
	p.setFocus(kind("plugin"))
	p.press("ArrowRight", 0)
	p.focus("after ArrowRight", "pop:kind:picture")
	same(t, "the kinds after ArrowRight", p.tiles(), "Text, Plugin now, Picture")
	clicking(popupCancel)(p)

	clicking(at(3), changeShows)(p)
	same(t, "the kinds at a button with a value", p.tiles(), "Text, Plugin now, Picture")
	same(t, "its parts", p.log(), "value ended, value made, value drawn")
}

func TestKindsWithoutAPart(t *testing.T) {
	p := open(t, screen{})
	p.js(`CommanderButtonParts.picture = null`, nil)
	clicking(at(0), changeShows)(p)
	same(t, "the kinds", p.tiles(), "Text now, Plugin")
	clicking(popupCancel)(p)
	p.visitTab("displaypad", "displaypad:buttons")
	clicking(at(3), changeShows)(p)
	same(t, "the kinds at a button with a value", p.tiles(), "Text, Plugin now")
	same(t, "the text field", p.visible(popupText), false)
	p.fromNow()
	clicking(popupSave)(p)
	if got := p.asked("saveDeviceProfile"); len(got) != 1 || !strings.Contains(got[0], `"plugin":"gauges"`) {
		t.Errorf("the save is %q", got)
	}
	clicking(changeShows, keyed("pop:kind:text"))(p)
	same(t, "the text after Text", p.value(popupText), "Fuel")
	same(t, "the kinds after Text", p.tiles(), "Text now, Plugin")
}

const testBox = `(function () {
	var box = document.createElement("div");
	box.className = "test-box";
	document.querySelector(".bpage").appendChild(box);
	window.testPut = function (n) { box.replaceChildren(n); };
	window.testPicked = [];
	window.F = window.CommanderFields;
}()), 0`

func (p *page) picked() string {
	p.t.Helper()
	var out []string
	p.js(`testPicked.splice(0).map(String)`, &out)
	return strings.Join(out, ", ")
}

func TestFieldsWithALabel(t *testing.T) {
	pick := `function (v) { testPicked.push(v); }`
	p := open(t, screen{})
	p.js(testBox, nil)
	unlabeled := func() []string {
		var out []string
		p.js("testLayout.unlabeled()", &out)
		return out
	}
	p.js(`window.one = F.row("Name", F.text({ key: "t:name", onInput: `+pick+` })), testPut(one.node), 0`, nil)
	same(t, "the fields without a label", unlabeled(), []string{})
	var named string
	p.js(`document.querySelector('[data-key="t:name"]').labels[0].textContent`, &named)
	same(t, "the label", named, "Name")
	p.write(keyed("t:name"), "ab")
	same(t, "what was typed", p.picked(), "ab")
	p.js(`one.say("Too long.")`, nil)
	same(t, "the row with an error", p.say(".test-box"), "Name / Too long.")
	p.js(`one.say("")`, nil)
	same(t, "the row without one", p.say(".test-box"), "Name")
	p.js(`document.querySelector('[data-key="t:name"]').setSelectionRange(1, 1), F.setValue(document.querySelector('[data-key="t:name"]'), "ab")`, nil)
	var caret int
	p.js(`document.querySelector('[data-key="t:name"]').selectionStart`, &caret)
	same(t, "the caret after the same text is set", caret, 1)

	p.js(`window.list = F.list({ key: "t:list", onPick: `+pick+` }), testPut(F.row("Font", list.node).node),
		list.set([{ id: "a", name: "A" }, { id: "b", name: "B" }], "gone")`, nil)
	same(t, "a value that isn't in the list", p.value(keyed("t:list")), "gone")
	p.setFocus(keyed("t:list"))
	p.press("Home", 0)
	same(t, "what was picked from the list", p.picked(), "a")

	p.js(`window.slide = F.slider({ key: "t:slide", min: 0, max: 10, step: 1, say: function (v) { return v + " s"; }, onInput: `+pick+` }),
		testPut(F.row("How long to hold", slide.node).node), slide.set(4)`, nil)
	same(t, "the slider's value", p.say(".test-box"), "How long to hold / 4 s")
	same(t, "the slider without a label", unlabeled(), []string{})
	p.setFocus(keyed("t:slide"))
	p.press("ArrowRight", 0)
	same(t, "what was slid to", p.picked()+" "+p.say(".test-box"), "5 How long to hold / 5 s")

	p.js(`testPut(F.small({ key: "t:small", text: "Browse", sign: "plus", onClick: `+pick+` })), 0`, nil)
	p.click(keyed("t:small"))
	same(t, "a click on a small button", len(p.picked()) > 0, true)

	p.js(`document.querySelector(".test-box").innerHTML = '<label>Seen<input data-key="t:in"></label><input data-key="t:none" placeholder="Name" aria-label="Name">' +
		'<label hidden for="t-hid">Hidden</label><select id="t-hid" data-key="t:hidden"></select><span id="t-say">Said</span><textarea data-key="t:by" aria-labelledby="t-say"></textarea>'`, nil)
	same(t, "the fields without a visible label", unlabeled(), []string{"t:none", "t:hidden"})
}

func TestChoicesAndTiles(t *testing.T) {
	pick := `function (v) { testPicked.push(v); }`
	p := open(t, screen{})
	p.js(testBox, nil)
	p.js(`window.way = F.choice({ key: "t:way", options: [{ id: "a", name: "A" }, { id: "b", name: "B" }, { id: "c", name: "C" }], onPick: `+pick+` }),
		testPut(F.row("When", way.node).node), way.set("b")`, nil)
	pressed := func() string {
		var out []string
		p.js(`Array.from(document.querySelectorAll(".test-box button")).map(function (n) { return n.dataset.key.slice(2) + " " + n.getAttribute("aria-pressed") + " " + n.tabIndex; })`, &out)
		return strings.Join(out, ", ")
	}
	same(t, "the choices", pressed(), "way:a false -1, way:b true 0, way:c false -1")
	var named string
	p.js(`(function (n) { return n.getAttribute("role") + " " + document.getElementById(n.getAttribute("aria-labelledby")).textContent; }(document.querySelector(".test-box [role=group]")))`, &named)
	same(t, "the name of the choices", named, "group When")
	p.setFocus(keyed("t:way:b"))
	p.press("ArrowRight", 0)
	same(t, "what ArrowRight picks", p.picked()+" "+p.seen().Focus, "c t:way:c")
	p.press("ArrowRight", 0)
	same(t, "what ArrowRight picks at the end", p.picked(), "a")
	p.press("ArrowDown", 0)
	same(t, "what ArrowDown picks in one row", p.picked(), "b")
	p.js(`way.set("none")`, nil)
	same(t, "the choices without one chosen, with the focus on one", pressed(), "way:a false -1, way:b false 0, way:c false -1")
	p.js(`document.activeElement.blur()`, nil)
	same(t, "the choices without one chosen", pressed(), "way:a false 0, way:b false -1, way:c false -1")

	p.js(`window.row = F.tiles({ arrows: "move" }), row.node.style.cssText = "display: grid; grid-template-columns: repeat(3, 44px)",
		row.put(["a", "b", "c", "d", "e"].map(function (id) { return F.tile({ key: "t:" + id, id: id, name: id.toUpperCase(), sign: "text", onPick: `+pick+` }); })),
		testPut(F.row("Icon", row.node).node), row.set("b")`, nil)
	same(t, "the tiles", pressed(), "a false -1, b true 0, c false -1, d false -1, e false -1")
	var tile string
	p.js(`(function (n) { return n.getAttribute("aria-label") + " " + n.title + " " + n.textContent; }(document.querySelector('[data-key="t:a"]')))`, &tile)
	same(t, "a tile with only a sign", tile, "A  ")
	p.setFocus(keyed("t:b"))
	for _, step := range []struct{ key, to string }{{"ArrowDown", "t:e"}, {"ArrowDown", "t:e"}, {"ArrowUp", "t:b"}, {"ArrowRight", "t:c"}, {"ArrowDown", "t:e"}, {"ArrowRight", "t:a"}} {
		p.press(step.key, 0)
		p.focus("after "+step.key, step.to)
	}
	same(t, "what moving over the tiles picks", p.picked(), "")
	p.press("Enter", 0)
	same(t, "what Enter picks", p.picked(), "a")
}

func TestTextOnTwoLines(t *testing.T) {
	p := open(t, screen{width: 1150, height: 950})
	p.next("deviceProfile", aProfile("n1", aButton(0, "Fuel\nPump", nil), aButton(1, "Horn", nil)))
	p.wake()
	clicking(at(1), changeShows)(p)
	one := p.side(popupText)
	clicking(popupCancel, at(0), changeShows)(p)
	two := p.side(popupText)
	same(t, "the text", p.value(popupText), "Fuel\nPump")
	if two.Bottom-two.Top < one.Bottom-one.Top+15 {
		t.Errorf("a text on two lines stands in %.0f px, one on one line in %.0f px", two.Bottom-two.Top, one.Bottom-one.Top)
	}
	var unlabeled []string
	p.js("testLayout.unlabeled()", &unlabeled)
	same(t, "the fields without a visible label", unlabeled, []string{})
	p.setFocus(popupText)
	p.press("End", withCtrl)
	p.do("Input.insertText", object{"text": "x"})
	p.forward(0)
	p.press("Enter", withShift)
	p.forward(time.Second)
	p.popupOpen("after Enter", false)
	p.savedButton(0, object{"title": "Fuel\nPumpx"})
	clicking(changeShows)(p)
	p.retype(popupText, "Fuel")
	near(t, "the height with the text on one line", p.side(popupText).Bottom-p.side(popupText).Top, one.Bottom-one.Top)
}

func TestNamesOfTheSteps(t *testing.T) {
	names := func(p *page) (out []string) {
		p.js(`Array.from(document.querySelectorAll('[data-key^="pop:step:"]')).map(function (n) { return n.getAttribute("aria-label") || n.textContent; })`, &out)
		return out
	}
	p := open(t, screen{})
	clicking(at(8))(p)
	same(t, "the names of the steps", names(p), []string{"1 What this button shows", "2 How this button looks", "3 What this button does"})
	clicking(popupCancel, at(0), changeShows)(p)
	same(t, "the names without a number", names(p), []string{"What this button shows", "How this button looks"})
}

func TestExplanationOfAField(t *testing.T) {
	const help, words = `[data-key="pop:test:help"]`, "Waits this long before the next step."
	p := open(t, screen{})
	p.js(`CommanderButtonParts.does = { create: function () {
		var node = document.createElement("div");
		var other = document.createElement("button");
		other.dataset.key = "pop:test:other";
		other.textContent = "Other";
		node.append(other, CommanderFields.help({ key: "pop:test:help", text: "`+words+`" }).node);
		return { node: node, refresh: function () {}, focus: function () { other.focus(); }, end: function () {} };
	} }, 0`, nil)
	tip := func() string { return p.say(".btip") }
	clicking(at(0), changeDoes)(p)
	same(t, "the explanation at first", tip(), "")
	p.hover(help)
	same(t, "the explanation under the pointer", tip(), words)
	p.press("Escape", 0)
	same(t, "the explanation after Escape", tip(), "")
	p.popupOpen("after Escape", true)
	p.pointAway()
	p.press("Tab", 0)
	p.focus("after Tab", "pop:test:help")
	same(t, "the explanation with the focus", tip(), words)
	var said string
	p.js(`(function (n) { return n.getAttribute("aria-label") + "|" + document.getElementById(n.getAttribute("aria-describedby")).textContent; }(document.querySelector('`+help+`')))`, &said)
	same(t, "what a screen reader hears", said, "?|"+words)
	p.press("Escape", 0)
	same(t, "the explanation after Escape again", tip(), "")
	p.press("Enter", 0)
	same(t, "the explanation after Enter", tip(), words)
	p.press("Tab", withShift)
	same(t, "the explanation without the focus", tip(), "")
	p.click(help)
	p.forward(0)
	same(t, "the explanation after a click", tip(), words)
	at, inside := p.side(".btip"), p.side(popup)
	if at.Left < 8 || at.Right > 1432 || at.Top < 8 || inside.Left == 0 {
		t.Errorf("the explanation stands at %+v", at)
	}
	p.press("Escape", 0)
	p.press("Escape", 0)
	p.popupOpen("after the second Escape", false)
}

func TestPopupStandsInThePage(t *testing.T) {
	p := open(t, screen{})
	stands := func(where string) {
		t.Helper()
		var room side
		p.js(`(function (r) {
			return { left: Math.max(0, r.left), top: Math.max(0, r.top), right: Math.min(innerWidth, r.right), bottom: Math.min(innerHeight, r.bottom) };
		}(document.getElementById("main").getBoundingClientRect()))`, &room)
		box := p.side(popup)
		near(t, where+"the middle from left to right", (box.Left+box.Right)/2, (room.Left+room.Right)/2)
		near(t, where+"the middle from top to bottom", (box.Top+box.Bottom)/2, (room.Top+room.Bottom)/2)
		near(t, where+"the width", box.Right-box.Left, min(880, room.Right-room.Left-48))
		near(t, where+"the height", box.Bottom-box.Top, min(600, room.Bottom-room.Top-32))
	}
	for _, key := range []string{"Home", "End"} {
		p.setFocus(grip)
		p.press(key, 0)
		p.forward(time.Second)
		clicking(at(0), changeShows)(p)
		for _, size := range []struct{ width, height int }{{900, 600}, {1150, 950}, {1920, 1060}, {3440, 1440}} {
			p.resize(size.width, size.height)
			stands(fmt.Sprint(key, " ", size.width, ": "))
		}
		clicking(popupCancel)(p)
	}
}

func TestLinesOfThePopup(t *testing.T) {
	p := open(t, screen{width: 1150, height: 950})
	p.js(testParts, nil)
	p.js(`CommanderButtonParts.picture = testPart("picture")`, nil)
	clicking(at(5), changeShows)(p)
	p.press("Escape", 0)
	clicking(at(8))(p)
	box, large, text := p.side(popup), p.side(".bpop-stage"), p.side(popupText)
	first, middle, last := p.side(keyed("pop:kind:text")), p.side(kindPlugin), p.side(keyed("pop:kind:picture"))
	cancel, next := p.side(popupCancel), p.side(popupNext)
	near(t, "the left edge", box.Left, 268)
	near(t, "the top", box.Top, 175)
	near(t, "the width", box.Right-box.Left, 858)
	near(t, "the height", box.Bottom-box.Top, 600)
	near(t, "the left edge of the preview", large.Left, 289)
	near(t, "the top of the preview", large.Top, 245)
	near(t, "the width of the preview", large.Right-large.Left, 291)
	near(t, "the height of the preview", large.Bottom-large.Top, 303)
	near(t, "the picture fills the preview", p.side(".bpop-stage img").Right-p.side(".bpop-stage img").Left, 289)
	near(t, "between the preview and the kinds", first.Left-large.Right, 16)
	near(t, "the top of the kinds, as the preview", first.Top, large.Top)
	near(t, "the bottom of the text, as the preview", text.Bottom, large.Bottom)
	near(t, "the height of the text", text.Bottom-text.Top, 44)
	near(t, "the left edge of the text, as the kinds", text.Left, first.Left)
	near(t, "the right edge of the kinds", last.Right, 1105)
	near(t, "the right edge of the text, as the kinds", text.Right, last.Right)
	near(t, "between two kinds", middle.Left-first.Right, 8)
	near(t, "between the next two kinds", last.Left-middle.Right, 8)
	near(t, "the left edge of Cancel, as the preview", cancel.Left, large.Left)
	near(t, "the right edge of Next, as the kinds", next.Right, last.Right)
	near(t, "the top of Cancel", cancel.Top, 722)
	near(t, "the width of Next", next.Right-next.Left, 104)
	clicking(popupNext)(p)
	near(t, "Next stays where it is", p.side(popupNext).Left, next.Left)
	near(t, "between Back and Next", next.Left-p.side(popupBack).Right, 8)
	clicking(popupNext)(p)
	near(t, "Save stands where Next stood", p.side(popupSave).Left, next.Left)

	p.resize(900, 600)
	clicking(popupBack, popupBack)(p)
	large, text = p.side(".bpop-stage"), p.side(popupText)
	near(t, "the height of the preview in a small window", large.Bottom-large.Top, 96)
	if text.Top < large.Bottom || text.Bottom > p.side(".bpop-foot").Top {
		t.Errorf("the text stands from %.0f to %.0f, under the preview until %.0f and above the foot from %.0f", text.Top, text.Bottom, large.Bottom, p.side(".bpop-foot").Top)
	}
}

func TestPopupInAContrastTheme(t *testing.T) {
	p := open(t, screen{width: 1150, height: 950})
	p.js(testParts, nil)
	p.js(`CommanderButtonParts.picture = testPart("picture")`, nil)
	p.do("Emulation.setEmulatedMedia", object{"features": []object{{"name": "forced-colors", "value": "active"}, {"name": "prefers-reduced-motion", "value": "reduce"}}})
	clicking(at(0), changeShows)(p)
	var is []bool
	p.js(`(function (of) {
		return [of("pop:step:1").borderBottomColor !== of("pop:step:2").borderBottomColor, of("pop:kind:text").outlineStyle !== of("pop:kind:picture").outlineStyle];
	}(function (key) { return getComputedStyle(document.querySelector('[data-key="' + key + '"]')); }))`, &is)
	same(t, "the step and the kind of now stand out", is, []bool{true, true})
	if *pictures != "" {
		p.picture(t, "button popup contrast theme")
	}
}

func TestLayoutOfThePopup(t *testing.T) {
	alongside(t)
	long := aButton(0, strings.Repeat("Quantum drive ", 12), nil)
	cases := map[string]func(*page){
		"step 1":      clicking(at(8)),
		"step 1 text": func(p *page) { clicking(at(8))(p); p.write(popupText, "Hello"); p.forward(time.Second) },
		"step 2":      func(p *page) { clicking(at(8))(p); p.write(popupText, "Hello"); clicking(popupNext)(p) },
		"step 3": func(p *page) {
			clicking(at(8))(p)
			p.write(popupText, "Hello")
			clicking(popupNext, popupNext, popupSave)(p)
		},
		"change shows": clicking(at(1), changeShows),
		"change does":  clicking(at(1), changeDoes),
		"long text":    clicking(at(0), changeShows),
		"failed": func(p *page) {
			p.lightsX()
			p.next("saveDeviceProfile", object{"file": "save.failed", "change": object{"error": strings.Repeat("The drive is full. ", 6)}})
			clicking(popupSave)(p)
		},
		"problem": func(p *page) {
			p.lightsX()
			p.next("saveDeviceProfile", object{"file": "save.failed", "change": object{"errors": []object{{"page": 1, "position": 0, "field": "title", "step": -1, "message": "The text is too long."}}}})
			clicking(popupSave)(p)
		},
		"saving": func(p *page) {
			p.lightsX()
			p.next("saveDeviceProfile", object{"wait": true})
			clicking(popupSave)(p)
		},
	}
	for _, theme := range themes {
		for name, do := range byName(cases) {
			t.Run(name+" "+theme, func(t *testing.T) {
				t.Parallel()
				s := screen{theme: theme, width: 1150, height: 950}
				if name == "long text" {
					s.plans = map[string]object{"deviceProfile": aProfile("b1", long)}
				}
				p := open(t, s)
				do(p)
				for _, size := range []struct{ width, height int }{{1150, 950}, {900, 600}} {
					p.resize(size.width, size.height)
					p.pointAway()
					p.layout(t, fmt.Sprintf("button popup %s %s %d", name, theme, size.width))
					var unlabeled []string
					p.js(`Array.from(testLayout.unlabeled()).filter(function (k) { return k.indexOf("pop:") === 0; })`, &unlabeled)
					same(t, "the fields without a visible label", unlabeled, []string{})
				}
			})
		}
	}
}
