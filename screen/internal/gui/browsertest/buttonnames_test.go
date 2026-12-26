// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"fmt"
	"strings"
	"testing"
)

func init() {
	comparedTests = append(comparedTests, TestTextOfAnActionWithAChoice, TestTextOfALongAction, TestTextOfAnActionInItsField, TestTextTheUserTypedStays, TestTextOfAButtonThatWasThereStays,
		TestSizeOfTheTextOfAnAction, TestTextOfAnActionBesideAnIcon, TestWidthOfTheNamesInTheMenu)
}

const (
	inDocking = `[b.title, b.titleSize]`
	module1   = "Activate docking module 1"
)

func hangar() object {
	return aPlugin("hangar", "Hangar", offered("Cargo\nCargo hold filled so far this trip|72%", false), offered(`
Hangar doors|Toggle all, Open all
Cargo winch|toggle, On, Off
Beacon|On
Activate docking module 1
Activate docking module 2
Cargo winch of the remote hangar: switch between lifting and lowering
Cargo winch of the remote hangar: switch between lifting and lowering while the doors stay the way they are
Refuel
`, true))
}

func hangarLine(id string) string { return keyed("pop:line:hangar:" + id) }

func inTheHangar(t *testing.T, c onDevice, more object) *page {
	t.Helper()
	p := open(t, screen{width: 1150, height: 950, setup: withPlugins(hangar())})
	p.js(keepWork, nil)
	if more != nil {
		p.next("deviceProfile", aProfile("h1", aButton(0, "Lights", more)))
		if c.page == "kb7" {
			p.wake()
		}
	}
	p.visitTab(c.page, c.tab)
	return p
}

func TestTextOfAnActionWithAChoice(t *testing.T) {
	each(t, bothDevices, func(t *testing.T, c onDevice) {
		p := inTheHangar(t, c, nil)
		clicking(at(c.free), popupNext, popupNext, hangarLine("cargo_winch_toggle"))(p)
		same(t, "a choice that switches", p.inWork("b.title"), `"Cargo winch"`)
		p.setFocus(ofStep("choice", 0))
		p.press("ArrowDown", 0)
		same(t, "a choice", p.inWork("b.title"), `"Cargo winch\nOn"`)
		p.press("ArrowDown", 0)
		same(t, "another choice", p.inWork("b.title"), `"Cargo winch\nOff"`)
		clicking(ofStep("action", 0), hangarLine("hangar_doors_toggle_all"))(p)
		same(t, "a choice that says more than switching", p.inWork("b.title"), `"Hangar doors\nToggle all"`)
		clicking(ofStep("action", 0), hangarLine("beacon_on"))(p)
		same(t, "an action alone in its set", p.inWork("b.title"), `"Beacon: on"`)
		clicking(ofStep("action", 0), hangarLine("refuel"))(p)
		same(t, "an action without a set", p.inWork("b.title"), `"Refuel"`)
		clicking(ofStep("remove", 0))(p)
		same(t, "without the action", p.inWork("b.title"), `""`)
		clicking(hangarLine("cargo_winch_toggle"))(p)
		p.setFocus(ofStep("choice", 0))
		p.press("End", 0)
		p.pluginsBecome()
		clicking(addStep, addable("wait"))(p)
		same(t, "when the plugin is gone", p.inWork("b.title"), `"Cargo winch\nOff"`)
		p.fromNow()
		clicking(popupSave)(p)
		p.savedButton(c.free, object{"title": "Cargo winch\nOff", "titleSize": ""})
	})
}

func TestTextOfALongAction(t *testing.T) {
	each(t, bothDevices, func(t *testing.T, c onDevice) {
		onPad := map[string]string{"displaypad": `,"device":"displaypad","symbol":"","symbolSize":null`}[c.page]
		asks := func(title, size string) []string {
			return []string{fmt.Sprintf(`fitTitle {"title":%s,"titleSize":"%s","font":"","titleX":null,"titleY":null,"name":true%s}`, text(t, title), size, onPad)}
		}
		p := inTheHangar(t, c, nil)
		clicking(at(c.free), popupNext, popupNext)(p)
		p.fromNow()
		p.next("fitTitle", object{"change": object{"title": module1, "titleSize": "small"}})
		clicking(hangarLine("activate_docking_module_1"))(p)
		same(t, "what is asked", p.asked("fitTitle"), asks(module1, ""))
		same(t, "a smaller text", p.inWork(inDocking), `["Activate docking module 1","small"]`)
		clicking(addStep, addable("wait"))(p)
		same(t, "what is asked for the same text", len(p.asked("fitTitle")), 1)
		p.next("fitTitle", object{"change": object{"title": "Cargo winch\nlifting and lowering", "titleSize": "small"}})
		clicking(ofStep("action", 0), hangarLine("cargo_winch_of_the_remote_hangar_switch_between_lifting_and_lowering"))(p)
		same(t, "a text on two lines", p.inWork(inDocking), `["Cargo winch\nlifting and lowering","small"]`)
		clicking(ofStep("action", 0), hangarLine("refuel"))(p)
		same(t, "a short text after that", p.inWork(inDocking), `["Refuel",""]`)
		p.next("fitTitle", object{"error": "fitTitle: something broke"})
		clicking(ofStep("action", 0), hangarLine("activate_docking_module_2"))(p)
		same(t, "a text that can't be measured", p.inWork(inDocking), `["Activate docking module 2",""]`)
	})
}

func TestTextOfAnActionInItsField(t *testing.T) {
	each(t, bothDevices, func(t *testing.T, c onDevice) {
		p := inTheHangar(t, c, nil)
		clicking(at(c.free), popupNext, popupNext)(p)
		p.next("fitTitle", object{"wait": true, "change": object{"title": "Activate\ndocking module 1", "titleSize": "small"}})
		clicking(hangarLine("activate_docking_module_1"), popupBack, popupBack)(p)
		same(t, "before the answer", p.value(popupText), module1)
		p.release("fitTitle", 1)
		p.forward(0)
		same(t, "both lines", p.value(popupText), "Activate\ndocking module 1")
		var lines float64
		p.js(`(function (n) { return n.clientHeight; }(document.querySelector('[data-key="pop:text"]')))`, &lines)
		if lines < 60 {
			t.Errorf("the field is %v high, too low for two lines", lines)
		}
		p.fromNow()
		p.retype(popupText, "Dock")
		same(t, "a text of the user, at its usual size", p.inWork(inDocking), `["Dock",""]`)
		clicking(popupNext, popupNext, ofStep("action", 0), hangarLine("cargo_winch_toggle"))(p)
		same(t, "the text of the user with another action", p.inWork("b.title"), `"Dock"`)
		same(t, "what is asked", p.asked("fitTitle"), []string{})
	})
}

func TestTextTheUserTypedStays(t *testing.T) {
	each(t, bothDevices, func(t *testing.T, c onDevice) {
		p := inTheHangar(t, c, nil)
		clicking(at(c.free))(p)
		p.write(popupText, "Cargo winch: on")
		p.fromNow()
		clicking(popupNext, popupNext, hangarLine("cargo_winch_toggle"))(p)
		p.setFocus(ofStep("choice", 0))
		p.press("End", 0)
		clicking(ofStep("action", 0), hangarLine("activate_docking_module_1"))(p)
		same(t, "the text", p.inWork(inDocking), `["Cargo winch: on",""]`)
		same(t, "what is asked", p.asked("fitTitle"), []string{})
	})
}

func TestTextOfAButtonThatWasThereStays(t *testing.T) {
	each(t, bothDevices, func(t *testing.T, c onDevice) {
		for _, title := range []string{"Cargo winch: off", "Cargo winch", ""} {
			p := inTheHangar(t, c, object{"title": title, "symbol": "media/symbols/mic.png", "steps": []object{{"plugin": "hangar", "action": "cargo_winch_off"}}})
			p.fromNow()
			clicking(at(0), changeShows, lookStep, keyed("pop:step:1"), popupCancel)(p)
			same(t, "the bar after a look", p.seen().Bar, "")
			clicking(at(0), changeDoes)(p)
			p.setFocus(ofStep("choice", 0))
			p.press("ArrowUp", 0)
			same(t, "what is asked", p.asked("fitTitle"), []string{})
			clicking(popupSave)(p)
			p.savedButton(0, object{"title": title, "titleSize": "", "steps": []object{{"plugin": "hangar", "action": "cargo_winch_on"}}})
		}
	})
}

func TestSizeOfTheTextOfAnAction(t *testing.T) {
	each(t, bothDevices, func(t *testing.T, c onDevice) {
		small := object{"change": object{"title": module1, "titleSize": "small"}}
		p := inTheHangar(t, c, nil)
		clicking(at(c.free), popupNext, popupNext)(p)
		p.next("fitTitle", small)
		clicking(hangarLine("activate_docking_module_1"), popupBack)(p)
		pressed := func() string {
			t.Helper()
			var out string
			p.js(`document.querySelector('[data-key^="pop:size:"][aria-pressed="true"]').dataset.key`, &out)
			return strings.TrimPrefix(out, "pop:size:")
		}
		same(t, "the size in the step", pressed(), "small")
		p.fromNow()
		p.next("fitTitle", object{"change": object{"title": "Activate\ndocking module 1"}})
		clicking(textSize("medium"))(p)
		same(t, "the size the user chose", pressed(), "medium")
		same(t, "the text at that size", p.inWork(inDocking), `["Activate\ndocking module 1",""]`)
		if got := p.asked("fitTitle"); len(got) != 1 || !strings.Contains(got[0], `"titleSize":"medium"`) {
			t.Errorf("asked %q, want the size the user chose", got)
		}
		clicking(textSize("large"), popupNext, ofStep("action", 0), hangarLine("refuel"))(p)
		same(t, "another action at the size the user chose", p.inWork(inDocking), `["Refuel","large"]`)
		clicking(popupCancel)(p)

		clicking(at(c.free), popupNext, popupNext)(p)
		p.next("fitTitle", small)
		clicking(hangarLine("activate_docking_module_1"), popupBack, popupBack)(p)
		if c.page == "displaypad" {
			clicking(kindPlugin, hangarLine("cargo"))(p)
			same(t, "the size of a value that takes its place", p.inWork("b.titleSize"), `""`)
		}
	})
}

func TestTextOfAnActionBesideAnIcon(t *testing.T) {
	const alone, below = `"symbol":""`, `"symbol":"media/symbols/mic.png"`
	p := inTheHangar(t, bothDevices["DisplayPad"], nil)
	clicking(at(8), popupNext, popupNext)(p)
	last := func(when, want string) {
		t.Helper()
		if all := p.asked("fitTitle"); len(all) == 0 || !strings.Contains(all[len(all)-1], want) {
			t.Errorf("%s: asked %q, want %s", when, all, want)
		}
		p.fromNow()
	}
	p.fromNow()
	p.next("fitTitle", object{"change": object{"titleSize": "small"}})
	clicking(hangarLine("cargo_winch_toggle"))(p)
	last("in the middle", alone)
	clicking(popupBack, icon("mic"))(p)
	last("under an icon", below)
	same(t, "the text under an icon", p.inWork(inDocking), `["Cargo winch",""]`)
	clicking(icon("none"))(p)
	last("in the middle again", alone)
	p.setFocus(keyed("pop:stage"))
	p.press("ArrowUp", 0)
	same(t, "what is asked when it moves within the button", p.asked("fitTitle"), []string{})
}

func TestWidthOfTheNamesInTheMenu(t *testing.T) {
	type width struct{ Name, Room, Text, Beside float64 }
	of := func(p *page, line string) (out width) {
		t.Helper()
		p.js(`(function (line) {
			var name = line.querySelector(".bfind-name, .bfind-who"), cut = name.querySelector(".bfind-cut"), beside = line.lastElementChild, text = document.createRange();
			text.selectNodeContents(cut);
			return { name: name.getBoundingClientRect().width, room: line.clientWidth, text: cut.getBoundingClientRect().width - text.getBoundingClientRect().width, beside: beside.getBoundingClientRect().left - line.getBoundingClientRect().left };
		}(document.querySelector(`+text(t, line)+`)))`, &out)
		return out
	}
	const long = "cargo_winch_of_the_remote_hangar_switch_between_lifting_and_lowering"
	for _, size := range []struct {
		width, height int
		theme         string
	}{{1150, 950, "dark"}, {900, 600, "light"}} {
		p := open(t, screen{width: size.width, height: size.height, theme: size.theme, setup: withPlugins(hangar())})
		p.visitTab("displaypad", "displaypad:buttons")
		clicking(at(8), popupNext, popupNext)(p)
		where := fmt.Sprint(" at ", size.width)
		alone := of(p, hangarLine(long))
		if alone.Name < alone.Room*0.9 {
			t.Errorf("a name with nothing beside it%s is %v wide in %v", where, alone.Name, alone.Room)
		}
		if alone.Text < 0 {
			t.Errorf("a name with nothing beside it%s is %v too narrow", where, -alone.Text)
		}
		winch, doors := of(p, hangarLine("cargo_winch_toggle")), of(p, hangarLine("hangar_doors_toggle_all"))
		near(t, "the choices under each other"+where, winch.Beside, doors.Beside)
		if winch.Name > winch.Room*0.55 {
			t.Errorf("a name with choices beside it%s takes %v of %v", where, winch.Name, winch.Room)
		}
		p.searchFor("remote")
		if found := of(p, hangarLine(long)); found.Name < found.Room*0.9 || found.Text < 0 {
			t.Errorf("a name that was found%s is %v wide in %v", where, found.Name, found.Room)
		}
		if head := of(p, ".bfind-head"); head.Name < head.Room*0.9 {
			t.Errorf("a heading with nothing beside it%s is %v wide in %v", where, head.Name, head.Room)
		}
		var title string
		p.js(`document.querySelector(`+text(t, hangarLine(long))+`).querySelector(".bfind-cut").title`, &title)
		same(t, "a whole name has no text on hover"+where, title, "")
		p.js(`document.querySelector(`+text(t, hangarLine(long+"_while_the_doors_stay_the_way_they_are"))+`).querySelector(".bfind-cut").title`, &title)
		same(t, "a name that is cut, on hover"+where, title, "Cargo winch of the remote hangar: switch between lifting and lowering while the doors stay the way they are")
	}
}
