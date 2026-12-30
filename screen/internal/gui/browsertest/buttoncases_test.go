// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func init() { comparedTests = append(comparedTests, TestLayoutOfButtonCases) }

const longTail = " with a really long name that goes on and on"

func called(name string, long bool) string {
	if long {
		return name + longTail
	}
	return name
}

func pluginsNamed(long bool) []object {
	out := []object{}
	for _, p := range []object{riskyPlugin(), smallPlugin()} {
		for _, kind := range []string{"values", "actions"} {
			entries := []object{}
			for _, e := range p[kind].([]object) {
				for _, key := range []string{"name", "group", "set"} {
					if name, ok := e[key].(string); ok {
						e = with(e, key, called(name, long))
					}
				}
				entries = append(entries, e)
			}
			p = with(p, kind, entries)
		}
		out = append(out, with(p, "name", called(p["name"].(string), long)))
	}
	return out
}

func buttonsNamed(long, onPad bool) []object {
	file := func(name string) string {
		return strings.ReplaceAll(strings.ToLower(called(name, long)), " ", "-")
	}
	held := with(runsAction("eject", "self_destruct"), "confirmMs", 1500)
	out := []object{
		aButton(0, called("Lights", long), object{"symbol": "media/symbols/" + file("Lamp") + ".png", "font": "media/fonts/" + file("Mine") + ".ttf", "color": "#12AB90"}),
		aButton(1, "", aPicture(object{"picture": "media/pictures/" + file("Evening") + ".png", "pictureZoom": 3})),
		aButton(2, called("Eject", long), held),
		aButton(3, called("Leave", long), with(with(held, "confirmMs", 0), "confirmOff", offFor(3, "eject", "self_destruct"))),
		aButton(4, called("All", long), object{"state": called("Radio", long), "steps": []object{
			pressing("LCtrl", "LShift", "LAlt", "F12"), waiting(400), {"run": `C:\Example\` + file("Chat") + ".exe", "args": []string{"--minimized"}},
			{"open": "https://example.invalid/" + file("chat")}, {"plugin": "sc", "action": "ship_lights_off"}, {"game": called("Deep Dive", long)}, {},
		}}),
		aButton(5, called("Gone", long), runsAction("horn")),
	}
	if onPad {
		out = append(out, aButton(6, "", aValue("sc", "speed", "Speed\n{value}")), aButton(7, "", with(aValue("sc", "speed", "{value} of {value}"), "steps", []object{})),
			aButton(9, "", with(aValue("sc", "speed", ""), "symbol", "media/symbols/"+file("Lamp")+".png")))
	}
	return out
}

func ofGroup(name string) string { return `[data-key^="pop:group:sc:` + name + `"]` }

func aNewButton(then ...string) func(*page) {
	return func(p *page) {
		p.t.Helper()
		clicking(at(8))(p)
		p.write(popupText, "Hello")
		p.forward(time.Second)
		clicking(then...)(p)
	}
}

func searching(words string, first ...string) func(*page) {
	return func(p *page) {
		p.t.Helper()
		clicking(first...)(p)
		p.searchFor(words)
		p.forward(time.Second)
	}
}

func intoAFullProfile(p *page) {
	p.t.Helper()
	clicking(copyButton)(p)
	p.setFocus(targetDevice)
	p.press("End", 0)
	p.next("deviceProfile", fullKB7())
	p.next("deviceProfile", fullKB7())
	p.press("Home", 0)
	p.forward(time.Second)
	p.pick(targetGame, 1)
}

func changedButton(p *page) {
	p.t.Helper()
	clicking(at(0), changeShows)(p)
	p.write(popupText, "X")
	p.forward(time.Second)
}

func refusedButton(fields ...object) func(*page) {
	return func(p *page) {
		p.t.Helper()
		p.deleteAt(5)
		p.next("saveDeviceProfile", object{"file": "save.failed", "change": object{"errors": fields}})
		clicking(saveButton)(p)
	}
}

type buttonCase struct {
	name string
	on   string
	do   func(*page)
}

var buttonStates = []buttonCase{
	{"no buttons", "", func(p *page) { p.next("deviceProfile", aProfile("e1")); p.wake() }},
	{"the chosen button", "", clicking(at(0))},
	{"a button with every step", "", clicking(at(4))},
	{"a button with holding off", "", clicking(at(3))},
	{"a value on a button", "displaypad", clicking(at(6))},
	{"a value without its text", "displaypad", clicking(at(9))},
	{"a problem after a save", "", refusedButton(
		object{"page": 1, "position": 0, "field": "symbol", "step": -1, "message": "The symbol is gone."},
		object{"page": 1, "position": 0, "field": "action", "step": 0, "message": "Add the keys for this step."},
	)},
	{"changed outside Commander", "", func(p *page) {
		p.deleteAt(5)
		p.next("deviceProfile", aProfile("o1", aButton(0, "Siren", nil), aButton(5, "Radar", nil)))
		p.wake()
	}},
	{"another game profile took the place", "kb7", func(p *page) {
		p.deleteAt(5)
		theirs := aProfile("o1", aButton(0, "Siren", nil), aButton(5, "Radar", nil))
		theirs["change"].(object)["file"] = "devices/kb7/profiles/copy.toml"
		theirs["change"].(object)["name"] = "The Complete Anniversary Edition With All Expansions"
		p.next("deviceProfile", theirs)
		p.wake()
		if !strings.Contains(p.say(".bnote"), "'s place on ") {
			p.t.Error("the line isn't there")
		}
	}},
	{"step 1, new", "", clicking(at(8))},
	{"step 1, text", "", aNewButton()},
	{"step 1, picture", "", clicking(at(1), changeShows)},
	{"step 1, value", "displaypad", clicking(at(6), changeShows)},
	{"step 1, values", "displaypad", clicking(at(6), changeShows, valueField)},
	{"step 1, a group of values", "displaypad", clicking(at(6), changeShows, valueField, ofGroup("Weapons 1 to 8"))},
	{"step 2", "", aNewButton(popupNext, icon("mic"), paint("orange"), textSize("large"))},
	{"step 2, own icon, color, and font", "", clicking(at(0), changeShows, lookStep)},
	{"the larger view of the buttons", "", func(p *page) {
		clicking(at(0), changeShows)(p)
		p.setFocus(smallView)
		p.press("Enter", 0)
		p.forward(time.Second)
	}},
	{"step 2, picture", "", clicking(at(1), changeShows, lookStep)},
	{"step 2, value", "displaypad", clicking(at(6), changeShows, lookStep)},
	{"step 2, value without its text", "displaypad", clicking(at(9), changeShows, lookStep)},
	{"step 2, two values", "displaypad", clicking(at(7), changeShows, lookStep)},
	{"step 2, no more letters fit", "displaypad", func(p *page) {
		clicking(at(6), changeShows, lookStep)(p)
		p.retype(valueAfter, strings.Repeat("and more ", 8))
		p.forward(time.Second)
	}},
	{"all icons", "", aNewButton(popupNext, moreIcons)},
	{"all icons, a group", "", aNewButton(popupNext, moreIcons, `[data-key^="pop:group:commander"]`)},
	{"all icons of a plugin", "", aNewButton(popupNext, moreIcons, foldOf("sc"))},
	{"any color", "", aNewButton(popupNext, anyPaint)},
	{"the name of an icon", "", func(p *page) {
		aNewButton(popupNext)(p)
		p.setFocus(icon("none"))
		p.press("ArrowRight", 0)
	}},
	{"step 3, new", "", aNewButton(popupNext, popupNext)},
	{"step 3, three steps", "", func(p *page) {
		aNewButton(popupNext, popupNext, foldOf("sc"), ofGroup("Flight"), scLine("autoland"), addStep, addable("wait"), addStep, addable("keys"))(p)
		p.chord("ControlLeft", "ShiftLeft", "F9")
		clicking(atAfter)(p)
	}},
	{"every step", "", clicking(at(4), changeDoes)},
	{"steps that aren't complete", "", aNewButton(popupNext, popupNext, addable("run"), addStep, addable("open"), addStep, addable("keys"), popupSave)},
	{"an action the plugin doesn't have", "", clicking(at(5), changeDoes)},
	{"the explanation of a step", "", clicking(at(4), changeDoes, stepRow+" .bstep-q")},
	{"recording a key combination", "", func(p *page) { clicking(at(0), changeDoes, ofStep("keys", 0))(p); p.down("ControlLeft", "ShiftLeft") }},
	{"recording keys", "", func(p *page) {
		clicking(at(0), changeDoes, addStep, addable("record"))(p)
		p.chord("BrowserBack")
		p.chord("KeyB")
	}},
	{"the menu", "", clicking(at(0), changeDoes, addStep)},
	{"a group in the menu", "", clicking(at(0), changeDoes, addStep, foldOf("sc"), ofGroup("Ship"))},
	{"the menu, searching", "", searching("lights off", at(0), changeDoes, addStep)},
	{"the menu, nothing found", "", searching("zebra", at(0), changeDoes, addStep)},
	{"dangerous actions in the menu", "", clicking(at(0), changeDoes, addStep, foldOf("sc"), ofGroup("Danger zone"))},
	{"two dangerous steps", "", clicking(at(2), changeDoes)},
	{"the question before holding goes off", "", clicking(at(2), changeDoes, atPress)},
	{"holding is off", "", clicking(at(3), changeDoes)},
	{"a save that is refused", "", func(p *page) {
		changedButton(p)
		p.next("saveDeviceProfile", refusedFor(1, 0, "title", "The text is too long."))
		clicking(popupSave)(p)
	}},
	{"a save that fails", "", func(p *page) {
		changedButton(p)
		p.next("saveDeviceProfile", object{"file": "save.failed"})
		clicking(popupSave)(p)
	}},
	{"a save that runs", "", func(p *page) {
		changedButton(p)
		p.next("saveDeviceProfile", object{"wait": true})
		clicking(popupSave)(p)
	}},
	{"the question at closing", "", func(p *page) { changedButton(p); p.closeWindow() }},
	{"several selected", "", selecting(0, 3, 4)},
	{"every button selected", "", func(p *page) { clicking(at(0))(p); p.press("a", withCtrl) }},
	{"how several look", "", func(p *page) { selecting(0, 2, 5)(p); clicking(changeShows)(p) }},
	{"how several look, with the text off", "", func(p *page) {
		selecting(0, 1, 2, 5)(p)
		clicking(changeShows, valueSwitch, paint("orange"))(p)
	}},
	{"how several look, mixed", "displaypad", func(p *page) {
		selecting(0, 6, 7, 9)(p)
		clicking(changeShows, ink("green"))(p)
	}},
	{"a save of several that is refused", "", func(p *page) {
		selecting(0, 2)(p)
		clicking(changeShows, paint("orange"))(p)
		p.next("saveDeviceProfile", refusedFor(1, 0, "title", "This text doesn't fit on the button. Shorten it."))
		clicking(popupSave)(p)
	}},
	{"copy to", "", clicking(at(0), copyButton)},
	{"move to", "", clicking(at(0), moveButton)},
	{"copy a value to the KB7", "displaypad", func(p *page) { clicking(at(6))(p); p.toTheKB7(copyButton) }},
	{"copy a value without a step to the KB7", "displaypad", func(p *page) { clicking(at(7))(p); p.toTheKB7(copyButton) }},
	{"copy to a full game profile", "", func(p *page) { clicking(at(0))(p); intoAFullProfile(p) }},
	{"copy to a game profile that isn't read", "", func(p *page) {
		clicking(at(0), copyButton)(p)
		p.next("deviceProfile", object{"error": kb7Locked})
		p.pick(targetGame, 1)
	}},
}

func setupOfButtons(long bool) object {
	setup := withPlugins(pluginsNamed(long)...)
	setup["deviceProfile.kb7"] = aProfile("v1", buttonsNamed(long, false)...)["change"]
	setup["deviceProfile.displaypad"] = aProfile("v1", buttonsNamed(long, true)...)["change"]
	return setup
}

var buttonSizesSeen = []struct{ width, height int }{{1150, 950}, {900, 600}, {1920, 1060}}

func buttonsInMode(mode string) screen {
	s := screen{width: 1150, height: 950, setup: setupOfButtons(mode == "long names")}
	s.named = mode == "long names"
	if mode == "words twice as long" {
		s.before = twiceAsLong
	}
	return s
}

func TestLayoutOfButtonCases(t *testing.T) {
	alongside(t)
	for _, mode := range []string{"long names", "words twice as long"} {
		for _, c := range buttonStates {
			for device, on := range byName(bothDevices) {
				if c.on != "" && c.on != on.page {
					continue
				}
				t.Run(strings.Join([]string{c.name, device, mode}, ", "), func(t *testing.T) {
					t.Parallel()
					p := open(t, buttonsInMode(mode))
					p.visitTab(on.page, on.tab)
					c.do(p)
					p.pointAway()
					for _, theme := range themes {
						p.js(`document.documentElement.dataset.theme = `+text(t, theme), nil)
						for _, size := range buttonSizesSeen {
							p.resize(size.width, size.height)
							p.layout(t, fmt.Sprintf("button case %s %s %s %s %d", c.name, device, mode, theme, size.width))
							p.onTheScale(size.width)
						}
						p.noFaintColors(theme)
					}
				})
			}
		}
	}
}

func (p *page) noFaintColors(theme string) {
	p.t.Helper()
	var got struct {
		Count  int
		Lowest float64
		Faults []string
	}
	p.js("testLayout.contrast()", &got)
	if got.Count < 5 {
		p.t.Errorf("only %d texts, signs, and borders were measured", got.Count)
	}
	for _, f := range got.Faults {
		p.t.Errorf("%s: %s", theme, f)
	}
}

func (p *page) onTheScale(width int) {
	p.t.Helper()
	var got struct {
		Count  int
		Faults []string
	}
	p.js("testLayout.spacing()", &got)
	if got.Count < 3 {
		p.t.Errorf("at %d only %d distances were measured", width, got.Count)
	}
	for _, f := range got.Faults {
		p.t.Errorf("at %d %s", width, f)
	}
}

func TestFaintColorsAndUnevenSpacesAreSeen(t *testing.T) {
	style := func(selector, css string) string {
		return `document.querySelectorAll('` + selector + `').forEach(function (n) { n.style.cssText += "` + css + `"; }), 0`
	}
	each(t, map[string]struct{ script, contrast, spacing string }{
		"nothing":           {"0", "", ""},
		"a faint text":      {style(popupCancel, "; color: var(--bg-raised)"), "text of pop:cancel", ""},
		"a dimmed text":     {style(popupCancel, "; opacity: 0.4"), "text of pop:cancel", ""},
		"a faint sign":      {style(kindPicture+" svg", "; color: var(--bg-raised); stroke: var(--bg-raised)"), "sign of bsign", ""},
		"a faint border":    {style(popupText, "; border: 1px solid #2a3350; background: #111"), "border of pop:text", ""},
		"a space too small": {style(".bshow", "; gap: 13px"), "", "13 px, want 16"},
		"an edge too large": {style(".bpop-foot", "; padding-left: 24px"), "", "24 px, want 20"},
	}, func(t *testing.T, c struct{ script, contrast, spacing string }) {
		p := open(t, screen{theme: "dark", width: 1150, height: 950})
		clicking(at(0), changeShows)(p)
		p.js(c.script, nil)
		p.drawn()
		for tool, want := range byName(map[string]string{"contrast": c.contrast, "spacing": c.spacing}) {
			var got struct{ Faults []string }
			p.js("testLayout."+tool+"()", &got)
			all := strings.Join(got.Faults, "; ")
			if want == "" && all != "" || !strings.Contains(all, want) {
				t.Errorf("%s found %q, want %q", tool, all, want)
			}
		}
	})
}
