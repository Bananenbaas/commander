// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

const standardIcons = `[data-key="pop:group:commander:Standard icons"]`

func init() {
	comparedTests = append(comparedTests,
		TestMoreIconsInGroups, TestIconsOfAGroup, TestSearchInTheIcons, TestIconsByKeyboard, TestNameOfAnIconAtTheBottom, TestPluginsThatFold, TestFoldedPluginsByKeyboard, TestFoldedPluginsInTheOneList, TestFoldedPluginsInStep3,
		TestIconsThatAreAskedFor, TestIconOfAPluginThatGoes, TestFoldForAScreenReader, TestLayoutOfMoreIcons,
	)
}

func foldOf(id string) string { return keyed("pop:fold:" + id) }

func (p *page) unfold(ids ...string) {
	p.t.Helper()
	for _, id := range ids {
		clicking(foldOf(id))(p)
	}
	p.searchFor("a")
	clicking(menuSearch)(p)
	p.press("Escape", 0)
	p.forward(0)
}

func (p *page) folds() string {
	p.t.Helper()
	var out []string
	p.js(`Array.from(document.querySelectorAll(".bfind-fold")).filter(testPage.shows).map(function (n) {
		return n.textContent + (n.getAttribute("aria-expanded") === "true" ? " open" : " folded") + (n.classList.contains("on") ? " now" : "");
	})`, &out)
	return strings.Join(out, ", ")
}

func (p *page) iconsShown() []string {
	p.t.Helper()
	var out []string
	p.js(`Array.from(document.querySelectorAll(".bicons .bfind-section")).filter(testPage.shows).map(function (s) {
		return Array.from(s.querySelectorAll(".bfind-title, .bfind-by")).map(function (n) { return n.textContent; }).join(" of ") + ": " + Array.from(s.querySelectorAll("[role=option]")).map(function (n) {
			return (n.getAttribute("aria-label") || Array.from(n.querySelectorAll("span")).map(function (c) { return c.textContent; }).join(" ")) +
				(n.getAttribute("aria-selected") === "true" ? " chosen" : "") + (n.classList.contains("on") ? " now" : "");
		}).join(", ");
	})`, &out)
	return out
}

func iconPlugin(id, name string) object {
	return aPlugin(id, name, offered("# Ship *\nLanding gear|Deployed\nShip lights|On\n# Flight *\nSpeed|163 m/s\n# Plain\nHeart rate|61", false),
		offered("# Ship *\nLanding gear|Deploy, Retract\n# Landing *\nAsk to land\n# Danger zone *\nEject", true))
}

func inMoreIcons(t *testing.T, c onDevice, symbol string, plugins ...object) *page {
	t.Helper()
	p := open(t, screen{width: 1150, height: 950, setup: withPlugins(plugins...)})
	p.js(keepWork, nil)
	p.next("deviceProfile", aProfile("i1", aButton(0, "Lights", object{"symbol": symbol})))
	if c.page == "kb7" {
		p.wake()
	}
	p.visitTab(c.page, c.tab)
	clicking(at(0), changeShows, lookStep, moreIcons)(p)
	return p
}

func TestMoreIconsInGroups(t *testing.T) {
	each(t, bothDevices, func(t *testing.T, c onDevice) {
		p := inMoreIcons(t, c, "media/symbols/sc-landing_gear.png", iconPlugin("sc", "Fleet"))
		p.focus("in all icons", "pop:search")
		same(t, "the groups", p.iconsShown(), []string{"Commander: Standard icons 14, From a file", "Fleet: Ship 4 chosen, Flight 1, Landing 1, Danger zone 1"})
		same(t, "the sign at the chosen group", p.visible(`.bfind [aria-selected="true"] .bfind-check`), true)
		clicking(standardIcons)(p)
		same(t, "the standard icons", p.iconsShown(), []string{"Standard icons of Commander: Microphone now, " + strings.TrimPrefix(allIcons, "Microphone, ")})
		p.fromNow()
		clicking(fromAll("star"))(p)
		same(t, "the call", p.asked("useSymbol"), []string{`useSymbol {"id":"star"}`})
		same(t, "back in step 2", p.tilesOf("Icon"), "None, Star now, Microphone, Folder, Play, Chat, Camera, More icons...")
		p.focus("back in step 2", "pop:icon:star")
		clicking(moreIcons)(p)
		same(t, "the groups with a standard icon", p.iconsShown()[0], "Commander: Standard icons 14 chosen, From a file")
	})
	t.Run("an icon from a file", func(t *testing.T) {
		p := inMoreIcons(t, bothDevices["DisplayPad"], "media/symbols/rocket.png", iconPlugin("sc", "Fleet"))
		same(t, "the groups", p.iconsShown()[0], "Commander: Standard icons 14, From a file chosen")
	})
	t.Run("a plugin without groups", func(t *testing.T) {
		p := inMoreIcons(t, bothDevices["DisplayPad"], "", aPlugin("music", "Music", []object{{"id": "track", "name": "Track", "symbol": true}, {"id": "volume", "name": "Volume", "symbol": true}}, []object{}))
		same(t, "its icons", p.iconsShown()[1], "Music: Track, Volume")
	})
}

func TestIconsOfAGroup(t *testing.T) {
	p := inMoreIcons(t, bothDevices["DisplayPad"], "media/symbols/sc-ship_lights.png", iconPlugin("sc", "Fleet"))
	clicking(scGroup("Ship"))(p)
	same(t, "the icons", p.iconsShown(), []string{"Ship of Fleet: Landing gear, Ship lights chosen now, Landing gear: deploy, Landing gear: retract"})
	p.focus("in a group", "pop:search")
	clicking(menuAll)(p)
	same(t, "back at the groups", strings.Contains(p.iconsShown()[1], "Ship 4 chosen now"), true)
	clicking(scGroup("Landing"))(p)
	p.fromNow()
	clicking(fromAll("sc/ask_to_land"))(p)
	same(t, "the call", p.asked("importPicture"), []string{`importPicture {"plugin":"sc","id":"ask_to_land","kind":"symbol"}`})
	p.savedAs(`"symbol":"media/symbols/sc-ask_to_land.png"`)
}

func TestSearchInTheIcons(t *testing.T) {
	p := inMoreIcons(t, bothDevices["DisplayPad"], "", iconPlugin("sc", "Fleet"), iconPlugin("other", "Other"))
	p.searchFor("landing")
	same(t, "what was found, also in what is folded", p.iconsShown(), []string{
		"Ship of Fleet: Landing gear now, Landing gear: deploy, Landing gear: retract", "Ship of Other: Landing gear, Landing gear: deploy, Landing gear: retract", "Landing of Fleet: Ask to land", "Landing of Other: Ask to land",
	})
	same(t, "the headings that fold", p.folds(), "")
	p.searchFor("star")
	same(t, "a standard icon", p.iconsShown(), []string{"Standard icons of Commander: Star now"})
	p.searchFor("zebra")
	same(t, "nothing found", p.say(".bfind-list"), "Nothing found for \"zebra\". / Clear search")
	clicking(menuClear)(p)
	same(t, "after Clear search", p.iconsShown()[0], "Commander: Standard icons 14, From a file")
	p.searchFor("eject")
	p.press("Enter", 0)
	p.forward(time.Second)
	same(t, "the icon after Enter", p.inWork("b.symbol"), `"media/symbols/sc-eject.png"`)
}

func TestIconsByKeyboard(t *testing.T) {
	p := inMoreIcons(t, bothDevices["DisplayPad"], "", iconPlugin("sc", "Fleet"))
	now := func() string {
		t.Helper()
		var name string
		p.js(`(function (n) { return n ? n.getAttribute("aria-label") || n.textContent : ""; }(document.querySelector(".bfind .on")))`, &name)
		return name
	}
	for i, c := range []struct{ key, want string }{
		{"ArrowDown", "Standard icons14"}, {"ArrowRight", "From a file"}, {"ArrowLeft", "Standard icons14"}, {"Enter", "Microphone"},
		{"ArrowRight", "Folder"}, {"ArrowDown", "Sound"}, {"ArrowLeft", "Settings"}, {"ArrowDown", "Star"}, {"ArrowDown", "Star"}, {"ArrowUp", "Settings"}, {"ArrowUp", "Microphone"}, {"ArrowUp", "Microphone"},
		{"Backspace", "Standard icons14"},
	} {
		p.press(c.key, 0)
		same(t, fmt.Sprintf("after key %d, %s", i, c.key), now(), c.want)
		p.focus("after "+c.key, "pop:search")
	}
	p.press("Enter", 0)
	p.press("ArrowRight", 0)
	p.press("Enter", 0)
	p.forward(time.Second)
	p.focus("after Enter on an icon", "pop:icon:folder")
	same(t, "the icon", p.inWork("b.symbol"), `"media/symbols/folder.png"`)
	clicking(moreIcons)(p)
	p.press("Enter", 0)
	p.searchFor("play")
	p.press("Escape", 0)
	same(t, "the search after Escape", p.value(menuSearch), "")
	p.press("Escape", 0)
	p.focus("after another Escape", "pop:icons")
}

func TestNameOfAnIconAtTheBottom(t *testing.T) {
	p := inMoreIcons(t, bothDevices["DisplayPad"], "", iconPlugin("sc", "Fleet"))
	same(t, "at the groups", p.footSays(), "")
	clicking(scGroup("Ship"))(p)
	same(t, "in a group", p.footSays(), "Landing gear")
	p.press("ArrowRight", 0)
	same(t, "after an arrow", p.footSays(), "Ship lights")
	p.hover(fromAll("sc/landing_gear_retract"))
	same(t, "under the pointer", p.footSays(), "Landing gear: retract")
	p.next("importPicture", object{"error": "importPicture: The disk is full."})
	clicking(fromAll("sc/landing_gear_retract"))(p)
	same(t, "the line after an icon that can't be used", p.namesIn(".bfind .error"), []string{"Could not use this file. The disk is full."})
	same(t, "the foot after it", p.footSays(), "")
	clicking(popupBack)(p)
	same(t, "the foot in step 2", p.footSays(), "")
}

func TestPluginsThatFold(t *testing.T) {
	two := []object{iconPlugin("sc", "Fleet"), iconPlugin("other", "Other")}
	each(t, map[string]struct {
		symbol  string
		plugins []object
		folds   string
	}{
		"one plugin":                {"", two[:1], "Fleet open"},
		"none of them is chosen":    {"", two, "Fleet folded, Other folded"},
		"the first one is chosen":   {"media/symbols/sc-speed.png", two, "Fleet open, Other folded"},
		"the second one is chosen":  {"media/symbols/other-speed.png", two, "Fleet folded, Other open"},
		"a standard icon is chosen": {"media/symbols/mic.png", two, "Fleet folded, Other folded"},
		"one of three is chosen":    {"media/symbols/other-speed.png", append([]object{iconPlugin("third", "Third")}, two...), "Third folded, Fleet folded, Other open"},
	}, func(t *testing.T, c struct {
		symbol  string
		plugins []object
		folds   string
	}) {
		p := inMoreIcons(t, bothDevices["DisplayPad"], c.symbol, c.plugins...)
		same(t, "the headings", p.folds(), c.folds)
	})
	p := inMoreIcons(t, bothDevices["DisplayPad"], "", two...)
	same(t, "what is folded", p.iconsShown(), []string{"Commander: Standard icons 14, From a file", "Fleet: ", "Other: "})
	clicking(foldOf("other"))(p)
	same(t, "after a click", p.folds(), "Fleet folded, Other open now")
	same(t, "what is open", p.iconsShown()[2], "Other: Ship 4, Flight 1, Landing 1, Danger zone 1")
	p.focus("after a click", "pop:search")
	clicking(keyed("pop:group:other:Flight"), menuAll)(p)
	same(t, "after a group", p.folds(), "Fleet folded, Other open")
	p.searchFor("speed")
	clicking(menuSearch)(p)
	p.press("Escape", 0)
	same(t, "after a search", p.folds(), "Fleet folded, Other open")
	clicking(foldOf("other"))(p)
	same(t, "after another click", p.folds(), "Fleet folded, Other folded now")
}

func TestFoldedPluginsByKeyboard(t *testing.T) {
	p := inMoreIcons(t, bothDevices["DisplayPad"], "", iconPlugin("sc", "Fleet"), iconPlugin("other", "Other"))
	for range 3 {
		p.press("ArrowDown", 0)
	}
	same(t, "the arrows go to a heading", p.folds(), "Fleet folded now, Other folded")
	p.press("Enter", 0)
	same(t, "after Enter", p.folds(), "Fleet open now, Other folded")
	p.press(" ", 0)
	same(t, "after Space", p.folds(), "Fleet folded now, Other folded")
	same(t, "the search after Space", p.value(menuSearch), "")
	p.press("ArrowDown", 0)
	same(t, "the next heading", p.folds(), "Fleet folded, Other folded now")
	p.press("Enter", 0)
	p.press("ArrowDown", 0)
	same(t, "the first group under it", strings.HasPrefix(p.iconsShown()[2], "Other: Ship 4 now"), true)
	p.focus("all that time", "pop:search")

	p.press("Tab", 0)
	p.focus("the list is one stop of Tab", "pop:cancel")
}

func TestFoldedPluginsInTheOneList(t *testing.T) {
	all := withPlugins(thePlugin(), smallPlugin())
	p := onThePad(t, screen{setup: all}, nil)
	clicking(at(8), kindPlugin)(p)
	same(t, "the headings of a new button", p.folds(), "SC Link (unofficial) folded, Music folded")
	same(t, "the lines", p.offers(), []string{})
	same(t, "no caption over nothing", p.heads(), "SC Link (unofficial) / Music")
	clicking(foldOf("music"))(p)
	same(t, "the lines of the one that is open", p.offers(), musicLines)
	same(t, "the captions of the one that is open", p.heads(), "SC Link (unofficial) / Music | What you'd see now | When you press it")
	p.searchFor("ship lights")
	same(t, "the search looks in what is folded", strings.HasPrefix(p.offers()[0], "Ship lights | "), true)
	p.press("Enter", 0)
	p.forward(time.Second)
	clicking(valueField)(p)
	same(t, "the headings with a choice", p.folds(), "SC Link (unofficial) open, Music folded")

	p = onThePad(t, screen{setup: withPlugins(thePlugin(), switchedOff(aPlugin("clock", "Clock", []object{}, []object{})))}, nil)
	clicking(at(8), kindPlugin)(p)
	same(t, "a plugin with nothing in it doesn't fold", p.folds(), "SC Link (unofficial) open")
	same(t, "its line", p.namesIn(".bfind .note"), []string{"Clock isn't running. Turn it on in Settings, under Plugins."})
}

func TestFoldedPluginsInStep3(t *testing.T) {
	p := onThePad(t, screen{setup: withPlugins(thePlugin(), smallPlugin())}, runsAction("ship_lights_off"))
	clicking(at(0), changeDoes, addStep)(p)
	same(t, "the headings at Add step", p.folds(), "SC Link (unofficial) folded, Music folded")
	same(t, "Commander's own steps", p.offers()[0], "Press keys")
	p.press("Escape", 0)
	clicking(ofStep("action", 0))(p)
	same(t, "the headings at an action", p.folds(), "SC Link (unofficial) open, Music folded")
}

func TestIconsThatAreAskedFor(t *testing.T) {
	p := inMoreIcons(t, bothDevices["DisplayPad"], "", thePlugin())
	p.fromNow()
	clicking(scGroup("Weapons 1 to 8"))(p)
	p.forward(time.Second)
	first := strings.Count(strings.Join(p.askedFor("icons"), " "), `"weapons_`)
	if first == 0 {
		t.Error("no icons were asked for")
	}
	for range 5 {
		p.press("ArrowDown", 0)
	}
	p.drawn()
	p.forward(time.Second)
	same(t, "the icons that were asked for at the end", strings.Count(strings.Join(p.askedFor("icons"), " "), `"weapons_`), 24)
	var without int
	p.js(`Array.from(document.querySelectorAll(".bicons .bglyph")).filter(function (n) { return !n.style.getPropertyValue("--icon"); }).length`, &without)
	same(t, "the icons without a picture", without, 0)
}

func TestIconOfAPluginThatGoes(t *testing.T) {
	p := inMoreIcons(t, bothDevices["DisplayPad"], "", iconPlugin("sc", "Fleet"))
	p.next("plugins", object{"change": object{"icons": object{"speed": nil}}})
	clicking(scGroup("Flight"))(p)
	p.forward(time.Second)
	same(t, "a group whose only icon can't be read", p.iconsShown()[1], "Fleet: Ship 4, Landing 1, Danger zone 1")
	p.next("plugins", object{"error": "plugins: no answer"})
	clicking(scGroup("Ship"))(p)
	p.forward(time.Second)
	same(t, "the line when they can't be read", p.namesIn(".bfind .error"), []string{"Could not read the icons. No answer."})
}

func TestFoldForAScreenReader(t *testing.T) {
	p := inMoreIcons(t, bothDevices["DisplayPad"], "", iconPlugin("sc", "Fleet"), iconPlugin("other", "Other"))
	var tree struct {
		Nodes []struct {
			Role       struct{ Value string }
			Name       struct{ Value string }
			Properties []struct {
				Name  string
				Value struct{ Value any }
			}
		}
	}
	if err := p.pipe.call(p.session, "Accessibility.getFullAXTree", object{}, &tree); err != nil {
		t.Fatal(err)
	}
	var found []string
	for _, n := range tree.Nodes {
		for _, is := range n.Properties {
			if n.Role.Value == "button" && is.Name == "expanded" && (n.Name.Value == "Fleet" || n.Name.Value == "Other") {
				found = append(found, n.Name.Value+" "+text(t, is.Value.Value))
			}
		}
	}
	same(t, "the headings", found, []string{"Fleet false", "Other false"})
}

func TestLayoutOfMoreIcons(t *testing.T) {
	alongside(t)
	long := iconPlugin("long", strings.TrimSpace(strings.Repeat("Plugin name ", 6)))
	cases := map[string]struct {
		plugins []object
		symbol  string
		do      func(*page)
	}{
		"groups":     {[]object{thePlugin()}, "", clicking()},
		"two":        {[]object{thePlugin(), smallPlugin(), long}, "", clicking()},
		"two opened": {[]object{thePlugin(), long}, "media/symbols/sc-speed.png", func(p *page) { p.press("ArrowDown", 0); p.press("ArrowDown", 0); p.press("ArrowDown", 0) }},
		"tiles":      {[]object{thePlugin()}, "media/symbols/sc-speed.png", clicking(scGroup("Flight"))},
		"search":     {[]object{thePlugin(), long}, "", func(p *page) { p.searchFor("s"); p.forward(time.Second) }},
		"nothing":    {[]object{thePlugin()}, "", func(p *page) { p.searchFor("zebra") }},
		"no plugins": {[]object{}, "media/symbols/rocket.png", clicking()},
		"a problem": {[]object{thePlugin()}, "", func(p *page) {
			clicking(scGroup("Flight"))(p)
			p.next("importPicture", object{"error": "importPicture: The disk is full."})
			clicking(fromAll("sc/speed"))(p)
		}},
	}
	for name, c := range byName(cases) {
		for device, on := range byName(bothDevices) {
			for _, theme := range themes {
				t.Run(strings.Join([]string{name, device, theme}, " "), func(t *testing.T) {
					t.Parallel()
					p := inMoreIcons(t, on, c.symbol, c.plugins...)
					p.js(`document.documentElement.dataset.theme = `+text(t, theme), nil)
					c.do(p)
					p.pointAway()
					p.contrastOf(name+" "+theme, ".bfind *")
					p.noFaintColors(theme)
					for _, size := range []struct{ width, height int }{{1150, 950}, {900, 600}} {
						p.resize(size.width, size.height)
						p.layout(t, fmt.Sprintf("more icons %s %s %s %d", name, device, theme, size.width))
					}
				})
			}
		}
	}
}
