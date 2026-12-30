// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

func init() {
	keyCodes["Backspace"] = 8
	comparedTests = append(comparedTests,
		TestOffersOfThePlugins, TestOffersOfPluginsThatDoNotRun, TestSearchInTheOffers, TestSearchKeepsTheBestHits,
		TestMenuOpensWithTheGroups, TestMenuOfOnePlugin, TestMenuOfActions, TestMenuSearch, TestMenuShowsWhatIsChosen, TestMenuOfPluginsThatDoNotRun, TestMenuWithoutAnything,
		TestKeysInTheMenu, TestEscapeInTheMenu, TestEscapeBesideTheMenu, TestMenuAsksForValues, TestMenuAsksForIconsInView, TestMenuWhenThePluginsChange, TestLongWordsInTheMenu, TestMenuIsQuick, TestMenuForAScreenReader, TestMenuInAContrastTheme, TestLayoutOfTheMenu,
	)
}

const testOffers = `(function () {
	window.said = function (sets) {
		return sets.map(function (s) {
			return [s.plugin + (s.running ? "" : " off")].concat(s.groups.map(function (g) {
				return (g.name || "-") + " [" + g.lines.map(function (l) {
					return l.id + "=" + l.name + (l.choices.length ? "(" + l.choices.map(function (c) {
						return c.id + "=" + c.choice + (c.relative ? " steps" : "");
					}).join(", ") + ")" : "");
				}).join("; ") + "]";
			})).join(" ");
		});
	};
	window.offering = function (entries, more) {
		return [Object.assign({ id: "p", name: "P", on: true, status: "Running", values: [], actions: entries, signals: [] }, more)];
	};
	window.sets = function (entries, more) { return said(CommanderOffers.sets(offering(entries, more), "actions")); };
	window.entry = function (id, group, set, choice, more) {
		return Object.assign({ id: id, name: "N" + id }, group ? { group: group } : {}, set ? { set: set } : {}, choice ? { choice: choice } : {}, more);
	};
}()), 0`

func (p *page) json(script string) string {
	p.t.Helper()
	var out string
	p.js("JSON.stringify("+script+")", &out)
	return out
}

func TestOffersOfThePlugins(t *testing.T) {
	p := open(t, screen{})
	p.js(testOffers, nil)
	for script, want := range byName(map[string]string{
		`sets([entry("a", "G"), entry("b"), entry("c", "G"), entry("d")])`:                                                                      `["p - [b=Nb; d=Nd] G [a=Na; c=Nc]"]`,
		`sets([entry("a", "G"), entry("b", "H"), entry("c", "G")])`:                                                                             `["p G [a=Na; c=Nc] H [b=Nb]"]`,
		`sets([entry("a", "G", "S", "On"), entry("b", "G"), entry("c", "G", "S", "Off")])`:                                                      `["p G [a=S(a=On, c=Off); b=Nb]"]`,
		`sets([entry("a", "G", "S", "On"), entry("b", "H", "S", "Off"), entry("c", "G", "S", "Off"), entry("d", "H", "S", "On")])`:              `["p G [a=S(a=On, c=Off)] H [b=S(b=Off, d=On)]"]`,
		`sets([entry("a", "G", "S"), entry("b", "G", "", "On"), entry("c", "G", "S")])`:                                                         `["p G [a=Na; b=Nb; c=Nc]"]`,
		`sets([entry("a", "G", "S", "On")])`:                                                                                                    `["p G [a=Na]"]`,
		`sets([entry("a", "G", "S", "On"), entry("b", "G", "S", "On")])`:                                                                        `["p G [a=Na; b=Nb]"]`,
		`sets([entry("a", "G", "S", "On"), entry("b", "G", "S", "On"), entry("c", "G", "S", "Off")])`:                                           `["p G [a=S(a=On, c=Off); b=Nb]"]`,
		`sets([entry("a", "G", "S", "Next", { relative: true }), entry("b", "G", "S", "Left")])`:                                                `["p G [a=S(a=Next steps, b=Left)]"]`,
		`sets([entry("a", "constructor", "toString", "valueOf"), entry("b", "constructor", "toString", "__proto__"), entry("c", "__proto__")])`: `["p constructor [a=toString(a=valueOf, b=__proto__)] __proto__ [c=Nc]"]`,
	}) {
		same(t, script, p.json(script), want)
	}
	same(t, "what a line has", p.json(`CommanderOffers.sets(offering([
		entry("a", "G", "S", "On", { symbol: true, picture: true }), entry("b", "G", "S", "Off", { confirm: true, picture: true }), entry("c", "G", "", "", { example: ["1", "2"], picture: true }), entry("d", "G")
	]), "actions")[0].groups[0].lines`),
		`[{"plugin":"p","source":"P","group":"G","id":"a","name":"S","example":[],"icon":"symbol","confirm":true,"choices":[`+
			`{"id":"a","name":"Na","choice":"On","relative":false,"icon":"symbol","confirm":false},{"id":"b","name":"Nb","choice":"Off","relative":false,"icon":"picture","confirm":true}]},`+
			`{"plugin":"p","source":"P","group":"G","id":"c","name":"Nc","example":["1","2"],"icon":"picture","confirm":false,"choices":[]},`+
			`{"plugin":"p","source":"P","group":"G","id":"d","name":"Nd","example":[],"icon":"","confirm":false,"choices":[]}]`)
}

func TestOffersOfPluginsThatDoNotRun(t *testing.T) {
	p := open(t, screen{})
	p.js(testOffers, nil)
	for script, want := range byName(map[string]string{
		`sets([entry("a")], { on: false, status: "Off" })`:             `["p off - [a=Na]"]`,
		`sets([entry("a")], { status: "Stopped" })`:                    `["p off - [a=Na]"]`,
		`sets([], { on: false, status: "Off" })`:                       `["p off"]`,
		`sets([])`:                                                     `[]`,
		`said(CommanderOffers.sets(offering([entry("a")]), "values"))`: `[]`,
		`said(CommanderOffers.sets([{ id: "x" }], "values"))`:          `["x off"]`,
	}) {
		same(t, script, p.json(script), want)
	}
}

const testSearch = `(function () {
	var lines = [];
	function add(group, name, example, choices) {
		lines.push({ plugin: "p", source: "SC Link", group: group, id: "i" + lines.length, name: name, example: example || [], choices: (choices || []).map(function (c, i) {
			return { id: "c" + i, name: name + " " + c, choice: c, relative: false };
		}) });
	}
	add("Flight", "Speed", ["163 m/s"]);
	add("Flight", "G-force", ["1.2 G"]);
	add("Flight", "Peak G-force", ["6.4 G"]);
	add("Shields, hull, and fuel", "Hull", ["93%"]);
	add("Shields, hull, and fuel", "Front shield", ["85%"]);
	add("Shields, hull, and fuel", "Hydrogen fuel", ["72%"]);
	add("Contracts", "Next stop", ["Fuel depot", "Lorville"]);
	add("Ship", "Fuel");
	add("Ship", "Ship lights", [], ["Toggle", "On", "Off"]);
	add("Ship", "Speed limiter", [], ["Toggle", "On", "Off", "Faster"]);
	add("Emotes", "Wave");
	add("Emotes", "Überraschung");
	window.testLines = lines;
	window.found = function (text) {
		return CommanderOfferSearch.find(lines, text).hits.map(function (h) { return h.line.name + (h.choice ? "/" + h.choice.choice : "") + " " + h.score; }).join(", ");
	};
	window.best = function (text) {
		return CommanderOfferSearch.best(CommanderOfferSearch.find(lines, text), text).map(function (h) { return h.line.name; }).join(", ");
	};
}()), 0`

func TestSearchInTheOffers(t *testing.T) {
	p := open(t, screen{})
	p.js(testSearch, nil)
	for words, want := range byName(map[string]string{
		"fuel":           "Fuel 0, Hydrogen fuel 1, Next stop 2, Hull 3, Front shield 3",
		"FUEL ":          "Fuel 0, Hydrogen fuel 1, Next stop 2, Hull 3, Front shield 3",
		"g force":        "G-force 0, Peak G-force 1",
		"gforce":         "G-force 1, Peak G-force 1",
		"g-f":            "G-force 1, Peak G-force 1",
		"lights off":     "Ship lights/Off 2",
		"off ship light": "Ship lights/Off 2",
		"limiter fast":   "Speed limiter/Faster 2",
		"wave":           "Wave 0",
		"shields":        "Front shield 1, Hull 3, Hydrogen fuel 3",
		"lorville":       "Next stop 2",
		"sc link wave":   "Wave 3",
		"uberraschung":   "Überraschung 0",
		"flight speed":   "Speed 3",
		"zebra":          "",
		"   ":            "",
		"...":            "",
	}) {
		var got string
		p.js("found("+text(t, words)+")", &got)
		same(t, "found for "+words, got, want)
	}
	for script, want := range byName(map[string]string{
		`CommanderOfferSearch.parts("Hydrogen fuel", CommanderOfferSearch.find(testLines, "fue").words)`: `[{"text":"Hydrogen ","hit":false},{"text":"fuel","hit":true}]`,
		`CommanderOfferSearch.parts("G-force", CommanderOfferSearch.find(testLines, "g for").words)`:     `[{"text":"G","hit":true},{"text":"-","hit":false},{"text":"force","hit":true}]`,
		`CommanderOfferSearch.parts("Speed", [])`:                                                        `[{"text":"Speed","hit":false}]`,
		`CommanderOfferSearch.parts("", [])`:                                                             `[]`,
	}) {
		same(t, script, p.json(script), want)
	}
}

func TestSearchKeepsTheBestHits(t *testing.T) {
	p := open(t, screen{})
	p.js(testSearch, nil)
	for words, want := range byName(map[string]string{
		"fuel":   "Fuel, Hydrogen fuel, Next stop",
		"ship":   "Ship lights, Fuel, Speed limiter",
		"emotes": "Wave, Überraschung",
		"emo":    "Wave, Überraschung",
	}) {
		var got string
		p.js("best("+text(t, words)+")", &got)
		same(t, "shown for "+words, got, want)
	}
}

const (
	menuSearch = `[data-key="pop:search"]`
	menuAll    = `[data-key="pop:groups"]`
	menuClear  = `[data-key="pop:clear"]`
	emptyOnPad = 8
	ownSteps   = `[{ id: "keys", name: "Press keys", help: "Presses a key or a key combination, as if you typed it." }, { id: "run", name: "Start a program", help: "Starts a program." },
		{ id: "open", name: "Open a website, file, or folder", help: "Opens a website in your browser, a file in its usual program, or a folder in File Explorer." }, { id: "wait", name: "Wait", help: "Waits this long before the next step." }]`

	testMenus = `(function () {
		window.testPicked = [];
		window.testChosen = null;
		window.testMenu = function (o) {
			return function (ctx) {
				window.testCtx = ctx;
				return CommanderButtonParts.menu.create(ctx, Object.assign({ chosen: testChosen, own: [], onPick: function (line, choice) {
					testPicked.push(line.name + (typeof choice === "string" ? "/" + (choice || line.id) : choice ? "/" + choice.choice + "/" + choice.id : "/" + line.id));
				} }, o));
			};
		};
		CommanderButtonParts.value = { create: function (ctx) {
			var part = testMenu({ what: "all", canShow: true })(ctx);
			part.node.classList.add("bfill");
			return part;
		} };
		CommanderButtonParts.does = testPart("does");
	}()), 0`
)

func withPlugins(plugins ...object) object {
	return object{"state": object{"plugins": plugins}, "plugins.values": object{"values": valuesOfNow}}
}

func openMenus(t *testing.T, s screen, plugins ...object) *page {
	t.Helper()
	s.setup = withPlugins(plugins...)
	if s.width == 0 {
		s.width, s.height = 1150, 950
	}
	p := open(t, s)
	p.js(testParts, nil)
	p.js(testMenus, nil)
	return p
}

func (p *page) valuesMenu() {
	p.t.Helper()
	p.visitTab("displaypad", "displaypad:buttons")
	clicking(at(emptyOnPad), keyed("pop:kind:plugin"))(p)
}

func (p *page) actionsMenu(own string) {
	p.t.Helper()
	clicking(at(0), changeDoes)(p)
	p.js(`testCtx.deeper("menu", testMenu({ what: "actions", own: `+own+` }), "pop:test:does")`, nil)
	p.forward(time.Second)
}

func (p *page) offers() []string {
	p.t.Helper()
	var out []string
	p.js(`(function (input) {
		return Array.from(document.querySelectorAll('.bfind [role="option"]')).filter(testPage.shows).map(function (n) {
			return Array.from(n.children).filter(function (c) { return !c.matches("svg, .bfind-icon"); }).map(function (c) { return c.textContent.trim(); }).filter(Boolean).join(" | ") +
				(n.getAttribute("aria-selected") === "true" ? " chosen" : "") + (input.getAttribute("aria-activedescendant") === n.id ? " now" : "");
		});
	}(document.querySelector('[data-key="pop:search"]')))`, &out)
	return out
}

func (p *page) offerNow() string {
	p.t.Helper()
	for _, one := range p.offers() {
		if name, ok := strings.CutSuffix(one, " now"); ok {
			return name
		}
	}
	return ""
}

func (p *page) heads() string {
	p.t.Helper()
	var out []string
	p.js(`Array.from(document.querySelectorAll(".bfind-head")).filter(testPage.shows).map(function (n) {
		return Array.from(n.querySelectorAll(".bfind-title, .bfind-by, .bfind-says")).map(function (c) { return c.textContent.trim(); }).filter(Boolean).join(" | ");
	})`, &out)
	return strings.Join(out, " / ")
}

func (p *page) searchFor(words string) {
	p.t.Helper()
	p.js(`document.querySelector('[data-key="pop:search"]').select()`, nil)
	p.do("Input.insertText", object{"text": words})
	p.forward(0)
}

var musicLines = []string{"Track | Night Drive", "Volume | 35%", "Shuffle | Nothing right now", "Play | Runs right away", "Pause | Runs right away", "Repeat | You choose"}

func TestMenuOpensWithTheGroups(t *testing.T) {
	p := openMenus(t, screen{}, thePlugin(), smallPlugin())
	p.valuesMenu()
	p.focus("in the menu", "pop:search")
	p.unfold("sc", "music")
	same(t, "the headings", p.heads(), "SC Link (unofficial) / Music | What you'd see now | When you press it")
	got := p.offers()
	same(t, "the first groups", got[:3], []string{"Flight | 13", "Shields, hull, and fuel | 11", "Quantum travel | 6"})
	same(t, "the lines without a group", got[len(got)-6:], musicLines)
	var unlabeled []string
	p.js("testLayout.unlabeled()", &unlabeled)
	same(t, "the fields without a label", unlabeled, []string{})
	p.press("Enter", 0)
	same(t, "what Enter picks when nothing is marked", p.picked(), "")
	p.popupOpen("after Enter", true)
	clicking(keyed("pop:group:sc:Flight"))(p)
	same(t, "the headings in a group", p.heads(), "Flight | SC Link (unofficial) | What you'd see now | When you press it")
	same(t, "the lines of a group", p.offers()[:3], []string{"Speed | 141 m/s now", "Speed, or time left in quantum | 141 m/s", "Altitude above ground | 2.1 km"})
	p.focus("in a group", "pop:search")
	clicking(menuAll)(p)
	same(t, "the first group after All groups", p.offers()[0], "Flight | 13 now")
	p.focus("after All groups", "pop:search")
}

func TestMenuOfOnePlugin(t *testing.T) {
	p := openMenus(t, screen{}, smallPlugin())
	p.valuesMenu()
	same(t, "the headings", p.heads(), "Music | What you'd see now | When you press it")
	same(t, "the lines", p.offers(), musicLines)
	clicking(keyed("pop:line:music:volume"))(p)
	same(t, "what was picked", p.picked(), "Volume/volume")
}

func TestMenuOfActions(t *testing.T) {
	p := openMenus(t, screen{}, thePlugin())
	p.actionsMenu(ownSteps)
	same(t, "the headings", p.heads(), "Commander / SC Link (unofficial)")
	same(t, "the first lines", p.offers()[:6], []string{"Press keys", "Start a program", "Open a website, file, or folder", "Wait", "Systems | 25", "Flight | 5"})
	p.press("ArrowDown", 0)
	same(t, "the explanation of a step", p.footSays(), "Presses a key or a key combination, as if you typed it.")
	for range 4 {
		p.press("ArrowDown", 0)
	}
	same(t, "the explanation of a group", p.footSays(), "")
	clicking(keyed("pop:group:sc:Modes"))(p)
	same(t, "the line of a set", p.offers(), []string{"Operator mode | Flight, Guns, Quantum, Scanning, Mining, Salvage, Refuel, Next, Previous now"})
	same(t, "the headings of a set", p.heads(), "Modes | SC Link (unofficial) | What it can do")
	p.press("Enter", 0)
	same(t, "what was picked", p.picked(), "Operator mode/Flight/operator_mode_flight")
	clicking(menuAll, keyed("pop:group:sc:Danger zone"))(p)
	same(t, "the dangerous lines", p.offers(), []string{"Self-destruct | Runs after you hold the button now", "Eject | Runs after you hold the button", "Emergency exit | Runs after you hold the button", "Jettison volatile cargo | Runs right away"})
	same(t, "the headings of the dangerous lines", p.heads(), "Danger zone | SC Link (unofficial) | How it runs")
	var signs int
	p.js(`document.querySelectorAll(".bfind [role=option] svg.bfind-warning").length`, &signs)
	same(t, "the signs at the dangerous lines", signs, 3)
	clicking(menuAll, keyed("pop:own:run"))(p)
	same(t, "what was picked of Commander's own", p.picked(), "Start a program/run")
	same(t, "calls for values", p.asked("plugins"), []string{})
}

func TestMenuSearch(t *testing.T) {
	p := openMenus(t, screen{}, thePlugin(), smallPlugin())
	p.valuesMenu()
	p.searchFor("fuel")
	same(t, "the lines", p.offers(), []string{"Hydrogen fuel | 68% now", "Quantum fuel | 41%", "Boost fuel | 100%", "Boost fuel low | No"})
	same(t, "the headings", p.heads(), "Shields, hull, and fuel | SC Link (unofficial) | What you'd see now")
	p.forward(time.Second)
	var cut []float64
	p.js(`Array.from(document.querySelectorAll(".bfind-title, .bfind-by")).map(function (n) {
		var whole = document.createRange();
		whole.selectNodeContents(n);
		return Math.max(0, whole.getBoundingClientRect().width - n.getBoundingClientRect().width);
	})`, &cut)
	if cut[0] > 0.02 || cut[1] == 0 {
		t.Errorf("%v px of the group's name and %v px of the plugin's name are cut, want only the plugin's", cut[0], cut[1])
	}
	p.js(`(function (n) {
		n.style.flex = "none";
		n.style.width = n.getBoundingClientRect().width - 0.4 + "px";
		testCtx.edit("title", function () {});
	}(document.querySelector(".bfind-title")))`, nil)
	same(t, "a name that is cut by less than a pixel, on hover", p.attribute(".bfind-title", "title"), "Shields, hull, and fuel")
	var marked []string
	p.js(`Array.from(document.querySelectorAll(".bfind mark")).map(function (n) { return n.textContent; })`, &marked)
	same(t, "the words that were found", marked, []string{"fuel", "fuel", "fuel", "fuel"})
	p.searchFor("aligning")
	same(t, "a line found by its example", p.offers(), []string{"Quantum drive status | Example: Aligning now"})
	p.searchFor("music")
	same(t, "the lines of a plugin", p.offers(), append([]string{"Track | Night Drive now"}, musicLines[1:]...))
	p.searchFor("zebra")
	same(t, "nothing found", p.say(".bfind-list"), "Nothing found for \"zebra\". / Clear search")
	p.press("Enter", 0)
	p.press("ArrowDown", 0)
	same(t, "what was picked", p.picked(), "")
	clicking(menuClear)(p)
	p.unfold("sc")
	same(t, "the groups after Clear search", p.offers()[0], "Flight | 13")
	p.focus("after Clear search and a heading", "pop:search")
	same(t, "the search after Clear search", p.value(menuSearch), "")
	clicking(popupCancel)(p)

	p.visitTab("kb7", "buttons")
	p.actionsMenu(ownSteps)
	p.searchFor("lights off")
	same(t, "a choice that was found", p.offers(), []string{"Ship lights | Off now"})
	p.press("Enter", 0)
	same(t, "the choice that was picked", p.picked(), "Ship lights/Off/ship_lights_off")
	p.searchFor("website")
	same(t, "a step of Commander's own", p.offers(), []string{"Open a website, file, or folder | Opens a website in your browser, a file in its usual program, or a folder in File Explorer. now"})
	p.searchFor("wave")
	p.click(`.bfind [role="option"]`)
	same(t, "what a click picks", p.picked(), "Wave/wave")
	p.popupOpen("after picking", true)
}

func TestMenuShowsWhatIsChosen(t *testing.T) {
	p := openMenus(t, screen{}, thePlugin())
	p.js(`testChosen = { plugin: "sc", id: "", action: "ship_lights_off" }`, nil)
	p.actionsMenu("[]")
	var chosen []string
	for _, one := range p.offers() {
		if strings.Contains(one, "chosen") {
			chosen = append(chosen, one)
		}
	}
	same(t, "the chosen group", chosen, []string{"Ship | 6 chosen"})
	same(t, "the check of the group", p.visible(`.bfind [aria-selected="true"] .bfind-check`), true)
	clicking(keyed("pop:group:sc:Ship"))(p)
	same(t, "the chosen line", p.offers()[0], "Ship lights | Toggle, On, Off chosen now")
	p.press("Enter", 0)
	same(t, "the choice stays", p.picked(), "Ship lights/Off/ship_lights_off")
}

func TestMenuOfPluginsThatDoNotRun(t *testing.T) {
	const off = "SC Link (unofficial) isn't running, so these are examples. Turn it on in Settings, under Plugins."
	p := openMenus(t, screen{}, switchedOff(thePlugin()), smallPlugin(), switchedOff(aPlugin("clock", "Clock", []object{}, []object{})))
	p.valuesMenu()
	p.unfold("sc")
	same(t, "the notes", p.namesIn(".bfind .note:not(.error)"), []string{off, "Clock isn't running. Turn it on in Settings, under Plugins."})
	clicking(keyed("pop:group:sc:Flight"))(p)
	same(t, "the note in a group", p.namesIn(".bfind .note:not(.error)"), []string{off})
	same(t, "the headings", p.heads(), "Flight | SC Link (unofficial) | Example | When you press it")
	same(t, "the examples", p.offers()[:2], []string{"Speed | 163 m/s now", "Speed, or time left in quantum | 163 m/s, QT 1:24"})
	p.searchFor("fuel")
	same(t, "the headings of what was found", p.heads(), "Shields, hull, and fuel | SC Link (unofficial) | Example")
	for _, call := range p.asked("plugins") {
		if strings.Contains(call, `"values"`) && !strings.Contains(call, `"music"`) {
			t.Errorf("a plugin that is off was asked: %s", call)
		}
	}
	clicking(popupCancel)(p)
	p.visitTab("kb7", "buttons")
	p.actionsMenu(ownSteps)
	p.unfold("sc")
	same(t, "the notes at the actions", p.namesIn(".bfind .note:not(.error)"), []string{"SC Link (unofficial) isn't running. Turn it on in Settings, under Plugins.", "Clock isn't running. Turn it on in Settings, under Plugins."})

	p = openMenus(t, screen{}, with(thePlugin(), "status", "Stopped"), with(aPlugin("clock", "Clock", []object{}, []object{}), "status", "Could not start. The plugin's program file is missing."))
	p.valuesMenu()
	same(t, "the notes of plugins that stopped", p.namesIn(".bfind .note:not(.error)"), []string{
		"SC Link (unofficial) isn't running, so these are examples. See why in Settings, under Plugins.", "Clock isn't running. See why in Settings, under Plugins.",
	})

	byItself := []object{turnedOff(thePlugin(), "changed", "v2"), turnedOff(aPlugin("clock", "Clock", []object{}, []object{}), "asks", "v2")}
	p = openMenus(t, screen{}, byItself...)
	p.valuesMenu()
	says := []string{"SC Link (unofficial)" + changedSays, "Clock" + asksSays}
	same(t, "the notes of plugins that Commander turned off", p.namesIn(".bfind .note:not(.error)"), says)
	clicking(popupCancel)(p)
	p.visitTab("kb7", "buttons")
	p.actionsMenu(ownSteps)
	same(t, "the notes at the actions of plugins that Commander turned off", p.namesIn(".bfind .note:not(.error)"), says)
}

func TestMenuWithoutAnything(t *testing.T) {
	each(t, map[string]struct {
		plugins []object
		want    string
	}{
		"no plugins": {[]object{}, `No plugins found. Each plugin has its own folder inside the plugins folder of your configuration folder.`},
		"no values":  {[]object{aPlugin("a", "A", []object{}, []object{})}, "Your plugins have no values to show on a button."},
		"off":        {[]object{switchedOff(aPlugin("a", "A", []object{}, []object{}))}, "A / A isn't running. Turn it on in Settings, under Plugins."},
	}, func(t *testing.T, c struct {
		plugins []object
		want    string
	}) {
		p := openMenus(t, screen{}, c.plugins...)
		p.valuesMenu()
		same(t, "what the menu says", p.say(".bfind-list"), c.want)
		p.press("ArrowDown", 0)
		p.press("Enter", 0)
		same(t, "what was picked", p.picked(), "")
	})
	p := openMenus(t, screen{}, aPlugin("a", "A", []object{}, []object{}))
	p.actionsMenu("[]")
	same(t, "without actions", p.say(".bfind-list"), "Your plugins have no actions.")
	clicking(popupCancel)(p)
	p.actionsMenu(ownSteps)
	same(t, "with Commander's own steps", p.heads(), "Commander")
	same(t, "nothing about plugins", strings.Contains(p.say(".bfind-list"), "plugins"), false)
}

func TestKeysInTheMenu(t *testing.T) {
	p := openMenus(t, screen{}, thePlugin())
	p.actionsMenu(ownSteps)
	for i, c := range []struct{ key, want string }{
		{"ArrowRight", ""}, {"ArrowDown", "Press keys"}, {"ArrowDown", "Start a program"}, {"ArrowRight", "Wait"}, {"ArrowRight", "Wait"}, {"ArrowLeft", "Start a program"},
		{"ArrowUp", "Press keys"}, {"ArrowUp", "Emotes | 31"}, {"ArrowDown", "Press keys"},
	} {
		p.press(c.key, 0)
		same(t, fmt.Sprintf("after key %d, %s", i, c.key), p.offerNow(), c.want)
		p.focus("after "+c.key, "pop:search")
	}
	p.press("ArrowUp", 0)
	var inView bool
	p.js(`(function (n, list) { return n.bottom <= list.bottom + 1 && n.top >= list.top; }(document.querySelector(".bfind .on").getBoundingClientRect(), document.querySelector(".bfind-list").getBoundingClientRect()))`, &inView)
	same(t, "the marked line is in view", inView, true)
	p.press("Enter", 0)
	same(t, "the group after Enter", p.offers()[0], "Wave now")
	p.press("ArrowUp", 0)
	same(t, "the last line after ArrowUp", p.offerNow(), "Emote 27")
	p.press("ArrowLeft", 0)
	same(t, "the group after ArrowLeft", p.offerNow(), "Emotes | 31")
	p.press("Enter", 0)
	p.press("Backspace", 0)
	same(t, "the group after Backspace", p.offerNow(), "Emotes | 31")
	p.searchFor("ship")
	p.press("ArrowLeft", 0)
	p.press("Backspace", 0)
	same(t, "the search after ArrowLeft and Backspace", p.value(menuSearch), "shp")
	p.keyDown("Enter", 0)
	p.js(`document.querySelector('[data-key="pop:search"]').dispatchEvent(new KeyboardEvent("keydown", { key: "Enter", repeat: true, bubbles: true, cancelable: true }))`, nil)
	p.keyUp("Enter", 0)
	same(t, "what was picked", p.picked(), "")
	p.popupOpen("after Enter without a line", true)
	same(t, "the calls that save", p.savesAsked(), "")

	p.searchFor("")
	p.press("Tab", withShift)
	p.press("Tab", 0)
	p.focus("after Shift+Tab and Tab", "pop:search")
	clicking(keyed("pop:group:sc:Ship"))(p)
	p.press("Tab", 0)
	p.focus("after Tab in a group", "pop:groups")
	p.press("Enter", 0)
	same(t, "the group after Enter on All groups", p.offerNow(), "Ship | 6")
}

func TestEscapeInTheMenu(t *testing.T) {
	p := openMenus(t, screen{}, thePlugin())
	p.actionsMenu(ownSteps)
	clicking(keyed("pop:group:sc:Ship"))(p)
	p.searchFor("wave")
	p.press("Escape", 0)
	same(t, "after Escape in a search", p.offers()[0], "Press keys")
	clicking(keyed("pop:group:sc:Ship"))(p)
	p.press("Escape", 0)
	same(t, "after Escape in a group", p.offerNow(), "Ship | 6")
	same(t, "the menu is there", p.visible(".bfind"), true)
	p.press("Escape", 0)
	same(t, "the menu after Escape at the groups", p.visible(".bfind"), false)
	p.focus("after Escape at the groups", "pop:test:does")
	p.popupOpen("after Escape at the groups", true)
	p.press("Escape", 0)
	p.popupOpen("after the last Escape", false)
}

func TestEscapeBesideTheMenu(t *testing.T) {
	const line = ".bpop-stage"
	each(t, bothDevices, func(t *testing.T, c onDevice) {
		p := open(t, screen{width: 1150, height: 950, setup: withPlugins(thePlugin())})
		p.visitTab(c.page, c.tab)
		clicking(at(c.free))(p)
		p.write(popupText, "Hello")
		clicking(popupNext, popupNext)(p)
		group := keyed("pop:group:sc:Ship")
		back := func(when string) {
			t.Helper()
			p.press("Escape", 0)
			p.popupOpen(when, true)
			same(t, "the marked line "+when, p.offerNow(), "Ship | 6")
			p.focus(when, "pop:search")
		}
		clicking(line, group)(p)
		p.focus("in a group after a click beside the menu", "pop:search")
		p.press("ArrowDown", 0)
		same(t, "the arrow keys in the group", strings.HasPrefix(p.offerNow(), "Doors | "), true)
		back("after Escape")
		clicking(group, line)(p)
		p.focus("after a click beside the group", "dialog.bpop")
		back("after Escape beside the group")
		p.searchFor("wave")
		clicking(line)(p)
		p.press("Escape", 0)
		p.popupOpen("after Escape beside a search", true)
		same(t, "the search after Escape", p.value(menuSearch), "")

		clicking(addable("wait"), addStep, line, group, line)(p)
		back("after Escape beside a group of Add step")
		clicking(line)(p)
		p.press("Escape", 0)
		p.popupOpen("after Escape beside the groups of Add step", true)
		same(t, "the steps", p.stepRows(), []string{"Wait | Time | remove"})
	})
}

func TestMenuAsksForValues(t *testing.T) {
	p := openMenus(t, screen{}, thePlugin(), smallPlugin())
	values := func() (out []string) {
		for _, call := range p.asked("plugins") {
			if strings.Contains(call, `"values"`) {
				out = append(out, call)
			}
		}
		p.fromNow()
		return out
	}
	of := func(ids ...string) (out []string) {
		for _, id := range ids {
			out = append(out, quoted("plugins", object{"values": id}))
		}
		return out
	}
	p.visitTab("displaypad", "displaypad:buttons")
	clicking(at(emptyOnPad))(p)
	same(t, "before the menu shows", values(), []string{})
	p.click(keyed("pop:kind:plugin"))
	p.forward(0)
	same(t, "when it opens", values(), of("sc", "music"))
	p.unfold("sc")
	values()
	p.forward(3 * time.Second)
	same(t, "in three seconds", values(), of("sc", "music", "sc", "music", "sc", "music"))
	clicking(keyed("pop:group:sc:Flight"))(p)
	values()
	p.js(`testAnswers["plugins.values"].values.speed.text = "9 m/s"`, nil)
	p.forward(time.Second + 10*time.Millisecond)
	same(t, "the value after a second", p.offers()[0], "Speed | 9 m/s now")
	p.focus("after new values", "pop:search")

	p.fromNow()
	p.next("plugins", object{"wait": true})
	p.next("plugins", object{"wait": true})
	p.forward(4 * time.Second)
	same(t, "while the answers are held", values(), of("sc", "music"))
	p.next("plugins", object{"error": "plugins: The connection is gone."})
	p.release("plugins", 2)
	p.forward(time.Second)
	same(t, "the line when the values can't be read", p.footSays(), "Could not read the values of SC Link (unofficial). The connection is gone.")
	same(t, "the value when it can't be read", p.offers()[0], "Speed | Example: 163 m/s now")
	p.forward(time.Second)
	same(t, "the line after that", p.footSays(), "")
	same(t, "the value after that", p.offers()[0], "Speed | 9 m/s now")

	p.next("plugins", object{"wait": true})
	p.forward(time.Second)
	clicking(popupCancel)(p)
	p.fromNow()
	p.release("plugins", 1)
	p.forward(5 * time.Second)
	same(t, "after it closed", values(), []string{})
}

func TestMenuAsksForIconsInView(t *testing.T) {
	p := openMenus(t, screen{}, thePlugin())
	var asked []string
	icons := func() (most, all int) {
		for _, call := range p.asked("plugins") {
			var c struct {
				Icons *struct {
					Plugin, Kind string
					IDs          []string
				}
			}
			if err := json.Unmarshal([]byte(strings.TrimPrefix(call, "plugins ")), &c); err != nil {
				t.Fatal(err)
			}
			if c.Icons != nil {
				same(t, "whose icons and which", c.Icons.Plugin+" "+c.Icons.Kind, "sc symbol")
				asked, most, all = append(asked, c.Icons.IDs...), max(most, len(c.Icons.IDs)), all+len(c.Icons.IDs)
			}
		}
		p.fromNow()
		return most, all
	}
	p.valuesMenu()
	if _, all := icons(); all != 0 {
		t.Errorf("%d icons were asked for at the groups", all)
	}
	clicking(keyed("pop:group:sc:Weapons 1 to 8"))(p)
	if most, all := icons(); all == 0 || all >= 24 || most > 20 {
		t.Errorf("%d icons were asked for, %d at once, for the lines in view of 24", all, most)
	}
	same(t, "the first icon", p.visible(".bfind-icon.has"), true)
	p.press("ArrowUp", 0)
	p.drawn()
	p.forward(0)
	if _, all := icons(); all == 0 {
		t.Error("no icons were asked for after scrolling to the end")
	}
	clicking(menuAll, keyed("pop:group:sc:Weapons 1 to 8"))(p)
	icons()
	same(t, "the icons that were asked for once", len(asked), len(slices.Compact(sorted(asked))))
	clicking(menuAll)(p)
	p.next("plugins", object{"error": "plugins: The connection is gone."})
	p.click(keyed("pop:group:sc:Flight"))
	p.forward(ms(10))
	same(t, "the line when the icons can't be read", p.footSays(), "Could not read the icons of SC Link (unofficial). The connection is gone.")
	same(t, "the lines are there without icons", p.offers()[0], "Speed | 141 m/s now")

	p.searchFor("frames")
	same(t, "a line of a group without icons", p.visible(".bfind-icon"), false)
}

func TestMenuWhenThePluginsChange(t *testing.T) {
	p := openMenus(t, screen{}, thePlugin())
	p.valuesMenu()
	clicking(keyed("pop:group:sc:Flight"))(p)
	p.press("ArrowDown", 0)
	p.press("ArrowDown", 0)
	p.js(`(function (was) {
		was.on = false;
		was.status = "Off";
		was.values.splice(1, 1);
		testCtx.plugins = function () { return [was]; };
	}(JSON.parse(JSON.stringify(testCtx.plugins()[0]))))`, nil)
	p.forward(time.Second)
	same(t, "the lines after it stopped", p.offers()[:3], []string{"Speed | 163 m/s", "Altitude above ground | 850 m now", "Altitude above sea level | 12.4 km"})
	same(t, "the headings after it stopped", p.heads(), "Flight | Example | When you press it")
	p.focus("after it stopped", "pop:search")
	p.searchFor("spe")
	p.js(`testCtx.plugins = function () { return []; }`, nil)
	p.forward(time.Second)
	same(t, "after it is gone", p.say(".bfind-list"), "Nothing found for \"spe\". / Clear search")
	same(t, "the search after it is gone", p.value(menuSearch), "spe")
}

func TestLongWordsInTheMenu(t *testing.T) {
	long := strings.Repeat("Quantumspoolup", 5)
	p := openMenus(t, screen{}, aPlugin("a", long, []object{
		{"id": "x", "name": long, "group": long, "example": []string{long}}, {"id": "y", "name": "Short", "group": long}, {"id": "z", "name": "Other", "group": "Other"},
	}, []object{}))
	p.valuesMenu()
	cut := func(selector string) (out struct {
		Cut   bool
		Title string
	}) {
		t.Helper()
		p.js(`(function (n) { return { cut: n.scrollWidth > n.clientWidth, title: n.title }; }(document.querySelector(`+text(t, selector)+`)))`, &out)
		return out
	}
	p.press("ArrowDown", 0)
	group := cut(".bfind [role=option] .bfind-cut")
	same(t, "a group that is cut", group.Cut, true)
	same(t, "a group on hover", group.Title, long)
	p.press("ArrowDown", 0)
	same(t, "a group that is marked with the keyboard", cut(".bfind [role=option] .bfind-cut").Cut, false)
	p.press("Enter", 0)
	p.press("ArrowDown", 0)
	line := cut(".bfind [role=option] .bfind-value")
	same(t, "a value that is cut", line.Cut, true)
	same(t, "a value on hover", line.Title, "Example: "+long)
	same(t, "a value that isn't cut", cut(".bfind [role=option]:nth-of-type(3) .bfind-cut").Title, "")
	p.press("ArrowUp", 0)
	same(t, "a value that is marked with the keyboard", cut(".bfind [role=option] .bfind-value").Cut, false)
	p.js(`testCtx.plugins = (function (was) { return function () { return was; }; }(testCtx.plugins().concat([{ id: "b", name: "B", on: false, status: "Off" }])))`, nil)
	p.forward(time.Second)
	same(t, "the same value after another plugin came", cut(".bfind [role=option] .bfind-value").Cut, false)
}

func TestMenuIsQuick(t *testing.T) {
	p := openMenus(t, screen{alone: true}, thePlugin(), aPlugin("b", "Second", offered(manyValues, false), []object{}))
	p.valuesMenu()
	var took float64
	p.js(`(function (input) {
		return Math.max.apply(null, ["e", "s", "t", "speed"].map(function (words) {
			return Math.min.apply(null, [1, 2, 3, 4, 5].map(function () {
				var from = Performance.prototype.now.call(performance);
				input.value = words;
				input.dispatchEvent(new Event("input", { bubbles: true }));
				document.querySelector(".bfind-list").getBoundingClientRect();
				return Performance.prototype.now.call(performance) - from;
			}));
		}));
	}(document.querySelector('[data-key="pop:search"]')))`, &took)
	p.searchFor("s")
	t.Logf("a letter takes %.1f ms with %d lines on the screen", took, len(p.offers()))
	if took >= 50 {
		t.Errorf("a letter takes %.1f ms, want less than 50", took)
	}
}

func TestMenuForAScreenReader(t *testing.T) {
	p := openMenus(t, screen{}, thePlugin())
	p.valuesMenu()
	clicking(keyed("pop:group:sc:Flight"))(p)
	var tree struct {
		Nodes []struct {
			Role struct{ Value string }
			Name struct{ Value string }
		}
	}
	if err := p.pipe.call(p.session, "Accessibility.getFullAXTree", object{}, &tree); err != nil {
		t.Fatal(err)
	}
	said := map[string]string{}
	for _, n := range tree.Nodes {
		if _, ok := said[n.Role.Value]; !ok {
			said[n.Role.Value] = n.Name.Value
		}
	}
	same(t, "the search", said["combobox"], "Search")
	same(t, "the list", said["listbox"], "What this button shows")
	same(t, "the first line", said["option"], "Speed 141 m/s")
}

const testContrast = `(function () {
	var pen = document.createElement("canvas").getContext("2d", { willReadFrequently: true });
	function light(p) {
		return [0.2126, 0.7152, 0.0722].reduce(function (sum, share, i) {
			var v = p[i] / 255;
			return sum + share * (v <= 0.04045 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4));
		}, 0);
	}
	function put(color) { pen.fillStyle = color; pen.fillRect(0, 0, 1, 1); return light(pen.getImageData(0, 0, 1, 1).data); }
	return Array.from(document.querySelectorAll(".bfind *")).filter(function (n) {
		return testPage.shows(n) && !n.closest(".sr-only") && (n.matches("svg, input") || Array.from(n.childNodes).some(function (c) { return c.nodeType === 3 && c.data.trim(); }));
	}).map(function (n) {
		var up = [];
		for (var e = n; e; e = e.parentElement) { up.unshift(getComputedStyle(e).backgroundColor); }
		var under = 0;
		up.forEach(function (color) { under = put(color); });
		var over = put(getComputedStyle(n).color);
		return { what: String(n.className.baseVal || n.className || n.tagName) + " " + n.textContent.slice(0, 20), ratio: Math.round(100 * (Math.max(under, over) + 0.05) / (Math.min(under, over) + 0.05)) / 100, least: n.matches("svg") ? 3 : 4.5 };
	});
}())`

func (p *page) contrastOfTheMenu(when string) {
	p.t.Helper()
	p.contrastOf(when, ".bfind *")
}

func (p *page) contrastOf(when, selector string) {
	p.t.Helper()
	var all []struct {
		What         string
		Ratio, Least float64
	}
	p.js(strings.Replace(testContrast, ".bfind *", selector, 1), &all)
	lowest := 100.0
	for _, one := range all {
		lowest = min(lowest, one.Ratio)
		if one.Ratio < one.Least {
			p.t.Errorf("%s: %s has a contrast of %v, want %v", when, one.What, one.Ratio, one.Least)
		}
	}
	p.t.Logf("%s: %d texts and signs, lowest contrast %v", when, len(all), lowest)
}

func TestLayoutOfTheMenu(t *testing.T) {
	alongside(t)
	long := strings.Repeat("Quantumspoolup", 4)
	longOnes := aPlugin("long", strings.Repeat("Plugin name ", 5), []object{
		{"id": "a", "name": long, "group": "Group of " + long, "example": []string{long}}, {"id": "b", "name": strings.Repeat("Shield power ", 6), "group": "Group of " + long, "example": []string{strings.Repeat("85% ", 20)}, "symbol": true},
		{"id": "c", "name": "Speed", "group": "Short"},
	}, []object{})
	type menu struct {
		plugins []object
		actions bool
		do      func(*page)
	}
	all := []object{thePlugin(), smallPlugin()}
	group := func(name string) func(*page) { return clicking(foldOf("sc"), keyed("pop:group:sc:"+name)) }
	search := func(words string) func(*page) { return func(p *page) { p.searchFor(words); p.forward(time.Second) } }
	cases := map[string]menu{
		"values":                {plugins: all},
		"values group":          {plugins: all, do: group("Flight")},
		"values search":         {plugins: all, do: search("fuel")},
		"values none":           {plugins: all, do: search("zebra")},
		"values off":            {plugins: []object{switchedOff(thePlugin()), switchedOff(aPlugin("clock", "Clock", []object{}, []object{}))}},
		"values off in a group": {plugins: []object{switchedOff(thePlugin())}, do: clicking(keyed("pop:group:sc:Shields, hull, and fuel"))},
		"values loose":          {plugins: []object{smallPlugin()}},
		"values long":           {plugins: []object{longOnes, smallPlugin()}, do: clicking(foldOf("long"), foldOf("music"))},
		"values open":           {plugins: all, do: clicking(foldOf("sc"), foldOf("music"))},
		"values long group":     {plugins: []object{longOnes, smallPlugin()}, do: func(p *page) { clicking(foldOf("long"), `.bfind [role="option"]`)(p); p.press("ArrowDown", 0) }},
		"no plugins":            {},
		"actions":               {plugins: all, actions: true, do: func(p *page) { p.press("ArrowDown", 0) }},
		"actions group":         {plugins: all, actions: true, do: group("Ship")},
		"actions modes":         {plugins: all, actions: true, do: group("Modes")},
		"actions danger":        {plugins: all, actions: true, do: group("Danger zone")},
		"actions search":        {plugins: all, actions: true, do: search("lights off")},
		"actions own search":    {plugins: all, actions: true, do: search("open")},
	}
	for _, theme := range themes {
		for name, c := range byName(cases) {
			t.Run(name+" "+theme, func(t *testing.T) {
				t.Parallel()
				p := openMenus(t, screen{theme: theme}, append([]object{}, c.plugins...)...)
				if c.actions {
					p.actionsMenu(ownSteps)
				} else {
					p.valuesMenu()
				}
				if c.do != nil {
					c.do(p)
				}
				p.pointAway()
				p.contrastOfTheMenu(name + " " + theme)
				for _, size := range []struct{ width, height int }{{1150, 950}, {900, 600}} {
					p.resize(size.width, size.height)
					p.layout(t, fmt.Sprintf("offer menu %s %s %d", name, theme, size.width))
				}
			})
		}
	}
}

func TestMenuInAContrastTheme(t *testing.T) {
	p := openMenus(t, screen{}, thePlugin(), smallPlugin())
	p.do("Emulation.setEmulatedMedia", object{"features": []object{{"name": "forced-colors", "value": "active"}, {"name": "prefers-reduced-motion", "value": "reduce"}}})
	p.valuesMenu()
	p.searchFor("speed")
	p.forward(time.Second)
	var is []string
	p.js(`Array.from(document.querySelectorAll('.bfind [role="option"]')).slice(0, 2).map(function (n) { return getComputedStyle(n).outlineStyle; })`, &is)
	same(t, "the marked line and the next one", is, []string{"solid", "none"})
	var alike bool
	p.js(`(function (n) { return getComputedStyle(n).color === getComputedStyle(n.parentElement).color; }(document.querySelector(".bfind mark")))`, &alike)
	same(t, "a word that was found can be read", alike, true)
	if *pictures != "" {
		p.picture(t, "offer menu contrast theme")
	}
}
