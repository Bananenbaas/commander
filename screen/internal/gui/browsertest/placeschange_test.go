// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"strings"
	"testing"
	"time"
)

func init() {
	notCompared = append(notCompared,
		"TestAProfileThatGoesDuringADrag", "TestPlacesThatChangeDuringADrag", "TestPlacesThatChangeUnderAMenu", "TestNothingChangesWhileThePlacesAreSaved",
		"TestAChangeBeforeTheLateAnswerOfAMove", "TestTheBarWhileTheFolderIsBroken", "TestTheDotOfEveryRowInAContrastTheme")
	savedPages["KB7, places"] = savedPage{"kb7", "buttons", "saveProfilePlaces", movedRight(3), movedRight(1)}
}

func movedRight(place int) func(*page) {
	return func(p *page) {
		p.t.Helper()
		p.setFocus(chip(place))
		p.press("ArrowRight", withAlt)
	}
}

func (p *page) placesBecome(places map[string]any) {
	p.t.Helper()
	p.js(`(function (s, places) {
		var was = {};
		s.games.forEach(function (g) {
			if (places[g.name] !== undefined) {
				was[g.name] = true;
				g.kb7 = places[g.name];
			}
		});
		s.profiles = [{ number: s.desktop.kb7, name: s.desktop.name }].concat(s.games.filter(function (g) { return g.kb7 !== null; }).map(function (g) {
			return { number: g.kb7, name: g.name };
		})).map(function (one) { return Object.assign({ file: one.name, buttons: 1, lit: true }, one); });
		s.kb7.placesVersion += "x";
		standIn.setPlaces(s);
	}(standIn.state(), `+text(p.t, places)+`))`, nil)
	p.forward(time.Second)
}

func TestAProfileThatGoesDuringADrag(t *testing.T) {
	p := open(t, screen{})
	p.dragRow(chip(3), p.middle(chip(4)), func() { p.placesBecome(map[string]any{"Deep Dive": nil}) })
	p.forward(time.Second)
	p.row7("after the drop", "1 Desktop, 2 Space Trader now shown, 3 +, 4 +, 5 +")
	p.bar("after the drop", "")
	p.become("away")
	p.row7("after the next state", "1 Desktop, 2 Space Trader shown, 3 +, 4 +, 5 +")

	p = open(t, screen{})
	p.js(`document.addEventListener("previewdragend", function () { window.dragEnded = true; }); document.querySelector(".places-said").textContent = ""; Object.defineProperty(document.querySelector(".places-said"), "textContent", { set: function () { throw new Error("a drop that breaks"); } })`, nil)
	p.dragRow(chip(3), p.middle(chip(4)), still)
	var ended bool
	p.js(`!!window.dragEnded`, &ended)
	same(t, "the window goes on after a drop that breaks", ended, true)
	if said := p.takeErrors(); len(said) != 1 || !strings.Contains(said[0], "a drop that breaks") {
		t.Errorf("the console has %q", said)
	}
}

func TestPlacesThatChangeDuringADrag(t *testing.T) {
	moved := map[string]any{"Deep Dive": 4, "Space Trader": 2}
	for name, c := range byName(map[string]struct {
		to   int
		want string
	}{
		"onto a free place":             {4, "1 Desktop shown, 2 +, 3 Space Trader, 4 Deep Dive, 5 +"},
		"onto a profile that moved too": {2, "1 Desktop shown, 2 +, 3 Deep Dive, 4 +, 5 Space Trader"},
		"onto a place taken meanwhile":  {5, "1 Desktop shown, 2 +, 3 Space Trader, 4 +, 5 Deep Dive"},
	}) {
		t.Run(name, func(t *testing.T) {
			p := open(t, screen{state: "away"})
			p.dragRow(chip(3), p.middle(chip(c.to)), func() { p.placesBecome(moved) })
			p.forward(time.Second)
			p.row7("after the drop", c.want)
		})
	}
}

func TestPlacesThatChangeUnderAMenu(t *testing.T) {
	p := open(t, screen{state: "away"})
	p.rightClick(chip(3))
	p.placesBecome(map[string]any{"Deep Dive": 4, "Space Trader": 2})
	same(t, "the menu", p.visible(spotMenu), true)
	p.press("Enter", 0)
	p.forward(time.Second)
	p.row7("after Move left", "1 Desktop shown, 2 +, 3 Space Trader, 4 Deep Dive, 5 +")
	p.focus("after Move left", "profile:3")
	clicking(saveDiscard)(p)
	p.rightClick(chip(5))
	p.placesBecome(map[string]any{"Deep Dive": nil})
	same(t, "the menu of a profile that is gone", p.visible(spotMenu), false)
	p.focus("once the menu went", "profile:0")
	p.row7("once it is gone", "1 Desktop shown, 2 +, 3 Space Trader, 4 +, 5 +")
	p.bar("once it is gone", "")
}

func TestNothingChangesWhileThePlacesAreSaved(t *testing.T) {
	saving := func(t *testing.T, tab, selector string) *page {
		t.Helper()
		p := open(t, screen{})
		p.visitTab("kb7", tab)
		movedRight(2)(p)
		p.setFocus(selector)
		p.next("saveProfilePlaces", object{"wait": true})
		p.press("s", withCtrl)
		p.forward(time.Second)
		return p
	}
	t.Run("lighting", func(t *testing.T) {
		p := saving(t, "lighting", brightness)
		was := p.value(brightness)
		p.press("Home", 0)
		p.mouse("Pressed", p.middle(brightness), 1)
		p.mouse("Released", p.middle(brightness), 1)
		p.forward(time.Second)
		same(t, "the brightness during the save", p.value(brightness), was)
		p.release("saveProfilePlaces", 1)
		p.forward(time.Second)
		p.bar("after the save", "")
		var focused bool
		p.js(`document.activeElement === document.querySelector(`+text(t, brightness)+`)`, &focused)
		same(t, "the focus is where it was", focused, true)
		p.press("Home", 0)
		p.forward(time.Second)
		p.bar("after the next change", "You have unsaved changes in Lighting. / Save / Discard")
	})
	t.Run("buttons", func(t *testing.T) {
		p := saving(t, "buttons", at(0))
		was := p.titlesShown()
		p.press("Delete", 0)
		p.mouse("Pressed", p.middle(deleteButton), 1)
		p.mouse("Released", p.middle(deleteButton), 1)
		p.forward(time.Second)
		same(t, "the buttons during the save", p.titlesShown(), was)
		p.release("saveProfilePlaces", 1)
		p.forward(time.Second)
		p.bar("after the save", "")
		p.press("Delete", 0)
		p.forward(time.Second)
		p.bar("after the next change", undoWaits)
	})
	t.Run("the focus on Save", func(t *testing.T) {
		p := open(t, screen{})
		movedRight(3)(p)
		p.setFocus(saveButton)
		p.next("saveProfilePlaces", object{"wait": true})
		p.press("Enter", 0)
		p.forward(time.Second)
		var kept bool
		p.js(`document.querySelector("#main .savebar").contains(document.activeElement)`, &kept)
		same(t, "the focus stays in the save bar during the save", kept, true)
		p.release("saveProfilePlaces", 1)
		p.forward(time.Second)
		p.bar("after the save", "")
		var lost bool
		p.js(`document.activeElement === document.body`, &lost)
		same(t, "the focus is lost after the save", lost, false)
	})
	t.Run("a save of the lighting before it", func(t *testing.T) {
		p := open(t, screen{})
		p.visitTab("kb7", "lighting")
		p.nudge(brightness)
		movedRight(2)(p)
		p.next("saveDeviceLight", object{"wait": true})
		clicking(saveButton)(p)
		was := p.value(brightness)
		p.mouse("Pressed", p.middle(brightness), 1)
		p.mouse("Released", p.middle(brightness), 1)
		same(t, "the brightness during the save", p.value(brightness), was)
		p.release("saveDeviceLight", 1)
		p.forward(time.Second)
		p.bar("after the save", "")
	})
	t.Run("a save that fails", func(t *testing.T) {
		p := open(t, screen{})
		p.visitTab("kb7", "lighting")
		movedRight(2)(p)
		p.next("saveProfilePlaces", object{"error": "saveProfilePlaces: The drive is full."})
		clicking(saveButton)(p)
		p.nudge(brightness)
		p.forward(time.Second)
		if bar := p.seen().Bar; !strings.HasPrefix(bar, "You have unsaved changes in Lighting and the order of the profiles on the KB7.") {
			t.Errorf("the bar %q", bar)
		}
	})
}

func TestAChangeBeforeTheLateAnswerOfAMove(t *testing.T) {
	for name, c := range byName(map[string]struct {
		tab, call string
		change    func(*page)
	}{
		"lighting": {"lighting", "saveDeviceLight", nudging(brightness)},
		"buttons":  {"buttons", "saveDeviceProfile", func(p *page) { p.deleteAt(0) }},
	}) {
		t.Run(name, func(t *testing.T) {
			p := open(t, screen{})
			p.visitTab("kb7", c.tab)
			movedRight(2)(p)
			p.givesUpOn("saveProfilePlaces", clicking(saveButton))
			c.change(p)
			p.forward(time.Second)
			light, titles := "", ""
			if c.tab == "lighting" {
				light = p.value(brightness)
			} else {
				titles = p.titlesShown()
			}
			p.answersAll("saveProfilePlaces")
			p.row7("after the late answer", "1 Desktop, 2 Deep Dive, 3 Space Trader now shown, 4 +, 5 +")
			same(t, "the errors", p.seen().Errors, []string{})
			if c.tab == "lighting" {
				same(t, "the brightness", p.value(brightness), light)
			} else {
				same(t, "the buttons", p.titlesShown(), titles)
				p.undoes()
				p.deleteAt(0)
			}
			if said := p.say("#main"); strings.Contains(said, "took") || strings.Contains(said, "outside Commander") {
				t.Errorf("the page says %q", said)
			}
			p.fromNow()
			clicking(saveButton)(p)
			calls := p.asked(c.call)
			if len(calls) != 1 || !strings.Contains(calls[0], `"profile":2`) {
				t.Errorf("the change is saved with %q", calls)
			}
			p.bar("in the end", "")
		})
	}
}

func TestTheBarWhileTheFolderIsBroken(t *testing.T) {
	p := open(t, screen{})
	movedRight(3)(p)
	bar := p.seen().Bar
	p.become("folder")
	p.bar("while the folder can't be read", bar)
	clicking(saveDiscard)(p)
	p.bar("after Discard", "")
	p.become(calm)
	p.row7("once it can be read again", threeOfKB7)

	movedRight(3)(p)
	p.become("folder")
	p.become(calm)
	p.row7("once it can be read again, with the move", "1 Desktop, 2 Space Trader now shown, 3 +, 4 Deep Dive, 5 +")
	p.bar("once it can be read again, with the move", bar)
}

func TestTheDotOfEveryRowInAContrastTheme(t *testing.T) {
	p := open(t, screen{setup: everestSetup(nil)})
	p.do("Emulation.setEmulatedMedia", object{"features": []object{{"name": "forced-colors", "value": "active"}, {"name": "prefers-reduced-motion", "value": "reduce"}}})
	for _, page := range []string{"kb7", "displaypad", "everest"} {
		p.visitTab(page, "")
		var is struct {
			Live   int
			Image  string
			Text   string
			Button string
			Edge   string
		}
		p.js(`(function (all) {
			var probe = document.body.appendChild(document.createElement("i"));
			probe.style.color = "ButtonText";
			var s = getComputedStyle(all[0]);
			var out = { live: all.length, image: s.backgroundImage, text: s.color, button: getComputedStyle(probe).color, edge: s.getPropertyValue("--edge") };
			probe.remove();
			return out;
		}(document.querySelectorAll("#main .chip.live")))`, &is)
		if is.Live != 1 || !strings.Contains(is.Image, "radial-gradient") || !strings.Contains(is.Image, is.Button) || is.Text != is.Button {
			t.Errorf("%s: %+v", page, is)
		}
		p.layout(t, t.Name()+" "+page)
	}
}
