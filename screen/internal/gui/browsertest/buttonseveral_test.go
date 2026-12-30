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
		TestSelectSeveralButtons, TestSelectionStaysOnOnePage, TestSelectionAfterAChange, TestRingOfTheKeyboard, TestDragWithSeveralSelected, TestDragBackIsAClick,
		TestPageOfSeveralButtons, TestCardsOfSeveralButtons, TestWaysToOpenSeveral,
	)
}

const (
	selectHint  = "Hold Ctrl or Shift while you click to select several buttons."
	escHint     = "Press Esc to select only one button."
	selectedSay = ".bselected"
	selectOne   = "Select one button to change this."
	largeMany   = ".blarge .btogether > span"
)

func (p *page) clickWith(modifiers int, selector string) {
	p.t.Helper()
	at := p.middle(selector)
	for _, kind := range []string{"mouseMoved", "mousePressed", "mouseReleased"} {
		params := object{"type": kind, "x": at.X, "y": at.Y, "modifiers": modifiers}
		if kind != "mouseMoved" {
			params["button"], params["clickCount"] = "left", 1
		}
		p.do("Input.dispatchMouseEvent", params)
	}
	p.forward(time.Second)
}

func (p *page) marked() string {
	p.t.Helper()
	return strings.ReplaceAll(p.placesWith(".bplaces .bplace[aria-pressed=true]"), "place:", "")
}

func severalOf(more ...object) []object {
	out := []object{
		aButton(0, "Gear", object{"symbol": "media/symbols/lock.png"}),
		aButton(1, "Boost", object{"symbol": "media/symbols/rocket.png", "color": "#FF9A3D"}),
		aButton(2, "Hail", object{"steps": []object{{"keys": []string{"H"}}}, "color": "#00AAFF"}),
		aButton(4, "Lamp", nil),
		aButton(6, "Map", nil),
	}
	for i, m := range more {
		for key, v := range m {
			out[i][key] = v
		}
	}
	return out
}

func onSeveral(t *testing.T, c onDevice, s screen, buttons ...object) *page {
	t.Helper()
	if buttons == nil {
		buttons = severalOf()
	}
	if s.setup == nil {
		s.setup = withPlugins(thePlugin())
	}
	s.setup["deviceProfile."+c.page] = aProfile("v1", buttons...)["change"]
	if s.width == 0 {
		s.width, s.height = 1150, 950
	}
	p := open(t, s)
	p.visitTab(c.page, c.tab)
	p.fromNow()
	return p
}

func selecting(places ...int) func(*page) {
	return func(p *page) {
		p.t.Helper()
		clicking(at(places[0]))(p)
		for _, place := range places[1:] {
			p.clickWith(withCtrl, at(place))
		}
	}
}

func TestSelectSeveralButtons(t *testing.T) {
	ctrl := func(place int) func(*page) { return func(p *page) { p.clickWith(withCtrl, at(place)) } }
	shift := func(place int) func(*page) { return func(p *page) { p.clickWith(withShift, at(place)) } }
	key := func(name string, modifiers int) func(*page) {
		return func(p *page) { p.press(name, modifiers); p.forward(time.Second) }
	}
	type step struct {
		what string
		do   func(*page)
		want string
		at   int
	}
	each(t, map[string][]step{
		"with the mouse": {
			{"a click", clicking(at(1)), "1", 1},
			{"Ctrl+click", ctrl(4), "1 4", 4},
			{"Ctrl+click on one before them", ctrl(0), "0 1 4", 0},
			{"Ctrl+click on an empty place", ctrl(3), "0 1 4", -1},
			{"Ctrl+click on a selected one", ctrl(1), "0 4", 1},
			{"Ctrl+click on the next one", ctrl(0), "4", 0},
			{"Ctrl+click on the last one", ctrl(4), "4", 4},
			{"a click on another", clicking(at(2)), "2", 2},
			{"Shift+click", shift(6), "2 4 6", 6},
			{"Shift+click before it", shift(0), "0 1 2", 0},
			{"Shift+click on an empty place", shift(5), "2 4", 5},
			{"a click on a selected one", clicking(at(4)), "4", 4},
		},
		"with the keys": {
			{"a click", clicking(at(0)), "0", 0},
			{"Shift and an arrow key", key("ArrowRight", withShift), "0 1", 1},
			{"and once more", key("ArrowRight", withShift), "0 1 2", 2},
			{"and back", key("ArrowLeft", withShift), "0 1", 1},
			{"Ctrl and an arrow key", key("ArrowRight", withCtrl), "0 1", 2},
			{"Ctrl+Space", key(" ", withCtrl), "0 1 2", 2},
			{"Ctrl+Space again", key(" ", withCtrl), "0 1", 2},
			{"Esc", key("Escape", 0), "2", 2},
			{"Ctrl+A", key("a", withCtrl), "0 1 2 4 6", 2},
			{"an arrow key", key("ArrowLeft", 0), "1", 1},
			{"Ctrl+A again", key("a", withCtrl), "0 1 2 4 6", 1},
			{"Delete", key("Delete", 0), "0", 0},
			{"Esc again", key("Escape", 0), "0", 0},
			{"Esc with one", key("Escape", 0), "0", 0},
		},
		"Esc on an empty place": {
			{"a click", clicking(at(1)), "1", 1},
			{"Ctrl+click", ctrl(2), "1 2", 2},
			{"Ctrl and an arrow key", key("ArrowDown", withCtrl), "1 2", -1},
			{"Ctrl+Space", key(" ", withCtrl), "1 2", -1},
			{"Esc", key("Escape", 0), "1", 1},
		},
	}, func(t *testing.T, steps []step) {
		for _, c := range byName(bothDevices) {
			p := onSeveral(t, c, screen{})
			for _, s := range steps {
				s.do(p)
				same(t, c.page+": the selected places after "+s.what, p.marked(), s.want)
				if s.at >= 0 {
					p.focus(c.page+" after "+s.what, fmt.Sprint("place:", s.at))
				}
				said := ""
				if n := len(strings.Fields(s.want)); n > 1 {
					said = fmt.Sprint(n, " buttons selected")
				}
				same(t, c.page+": what it says after "+s.what, p.say(selectedSay), said)
				p.popupOpen(c.page+" after "+s.what, false)
			}
			same(t, c.page+": the saves", p.savesAsked(), "")
		}
	})
}

func TestSelectionStaysOnOnePage(t *testing.T) {
	each(t, map[string]struct {
		on     string
		leave  func(*page)
		marked string
	}{
		"another page":         {"KB7", clicking(keyed("bpage:2"), keyed("bpage:1")), "0"},
		"the page it is on":    {"KB7", clicking(keyed("bpage:1")), "1 2 4"},
		"another game profile": {"KB7", clicking(keyed("profile:0")), "0"},
		"another device": {"DisplayPad", func(p *page) {
			p.visitTab("kb7", "buttons")
		}, "0"},
	}, func(t *testing.T, c struct {
		on     string
		leave  func(*page)
		marked string
	}) {
		p := onSeveral(t, bothDevices[c.on], screen{})
		selecting(1, 2, 4)(p)
		c.leave(p)
		same(t, "the selected places", p.marked(), c.marked)
	})
	p := onSeveral(t, bothDevices["DisplayPad"], screen{})
	selecting(1, 2, 4)(p)
	p.visitTab("kb7", "buttons")
	p.visitTab("displaypad", "displaypad:buttons")
	same(t, "the selected places back at the device", len(strings.Fields(p.marked())), 1)
}

func TestSelectionAfterAChange(t *testing.T) {
	becomes := func(p *page, buttons ...object) {
		for range 2 {
			p.next("deviceProfile", aProfile("v2", buttons...))
		}
	}
	each(t, map[string]struct {
		change func(*page)
		marked string
	}{
		"Save on the page keeps it": {func(p *page) {
			clicking(at(6), deleteButton)(p)
			selecting(0, 1, 2)(p)
			clicking(saveButton)(p)
		}, "0 1 2"},
		"one is gone outside": {func(p *page) {
			selecting(0, 1, 2)(p)
			becomes(p, aButton(0, "Gear", nil), aButton(2, "Hail", nil), aButton(4, "Lamp", nil))
			p.wake()
		}, "0 2"},
		"two are gone outside": {func(p *page) {
			selecting(0, 1, 2)(p)
			becomes(p, aButton(2, "Hail", nil), aButton(4, "Lamp", nil))
			p.wake()
		}, "2"},
		"all are gone outside": {func(p *page) {
			selecting(0, 1, 2)(p)
			becomes(p, aButton(4, "Lamp", nil))
			p.wake()
		}, "2"},
	}, func(t *testing.T, c struct {
		change func(*page)
		marked string
	}) {
		for _, on := range byName(bothDevices) {
			p := onSeveral(t, on, screen{})
			c.change(p)
			same(t, on.page+": the selected places", p.marked(), c.marked)
			var stops int
			p.js(`document.querySelectorAll(".bplaces .bplace[tabindex='0']").length`, &stops)
			same(t, on.page+": the places Tab can reach", stops, 1)
		}
	})
}

func TestRingOfTheKeyboard(t *testing.T) {
	ring := func(p *page, place int) string {
		var out string
		p.js(`(function (s) { return s.outlineStyle === "none" ? "" : s.outlineWidth + " " + s.outlineStyle; }(getComputedStyle(document.querySelector(`+text(p.t, at(place))+`))))`, &out)
		return out
	}
	each(t, bothDevices, func(t *testing.T, c onDevice) {
		p := onSeveral(t, c, screen{})
		selecting(0, 1)(p)
		same(t, "the ring after a click", ring(p, 1), "")
		p.press("ArrowRight", withCtrl)
		same(t, "the ring after Ctrl and an arrow key", ring(p, 2), "2px solid")
		same(t, "the place without the keyboard", ring(p, 1), "")
		same(t, "the selected places", p.marked(), "0 1")
		p.clickWith(withCtrl, at(4))
		same(t, "the ring after the mouse", ring(p, 4), "")
		p.press("ArrowDown", withCtrl)
		for _, theme := range themes {
			var alike bool
			p.js(`document.documentElement.dataset.theme = `+text(t, theme)+`, getComputedStyle(document.activeElement).outlineColor === getComputedStyle(document.querySelector(".bplace[aria-pressed=true]"), "::after").borderTopColor`, &alike)
			same(t, "the ring has the color of the selection in the "+theme+" theme", alike, false)
		}
	})
}

type groupDrop struct {
	to             int
	marked, titles string
}

func onBoth(d groupDrop) map[string]groupDrop {
	return map[string]groupDrop{"KB7": d, "DisplayPad": d}
}

func TestDragWithSeveralSelected(t *testing.T) {
	each(t, map[string]struct {
		modifiers, from int
		lands           map[string]groupDrop
	}{
		"a selected one to an empty spot": {0, 1, map[string]groupDrop{
			"KB7":        {3, "3 4 5", "- Lamp - Gear Boost Hail Map - - - - -"},
			"DisplayPad": {3, "2 3 4", "Lamp - Gear Boost Hail - Map - - - - -"},
		}},
		"stops at the right edge": {0, 1, map[string]groupDrop{
			"KB7":        {2, "0 1 2", "Gear Boost Hail - Lamp - Map - - - - -"},
			"DisplayPad": {5, "3 4 5", "- Lamp - Gear Boost Hail Map - - - - -"},
		}},
		"one outside the group":    {0, 4, onBoth(groupDrop{5, "5", "Gear Boost Hail - - Lamp Map - - - - -"})},
		"a copy fills empty spots": {withCtrl, 1, onBoth(groupDrop{3, "3 5 7", "Gear Boost Hail Gear Lamp Boost Map Hail - - - -"})},
		"a copy onto a taken spot": {withCtrl, 1, onBoth(groupDrop{6, "0 1 2", "Gear Boost Hail - Lamp - Map - - - - -"})},
	}, func(t *testing.T, c struct {
		modifiers, from int
		lands           map[string]groupDrop
	}) {
		for name, on := range byName(bothDevices) {
			p := onSeveral(t, on, screen{})
			selecting(0, 1, 2)(p)
			want := c.lands[name]
			p.dragWith(c.modifiers, at(c.from), at(want.to), still)
			p.forward(time.Second)
			same(t, name+": the buttons", p.titlesShown(), want.titles)
			same(t, name+": the selected places", p.marked(), want.marked)
		}
	})
	p := onSeveral(t, bothDevices["KB7"], screen{})
	selecting(0, 2, 4)(p)
	p.dragWith(0, at(1), keyed("profile:0"), still)
	p.forward(time.Second)
	same(t, "the buttons of the game profile it went to", p.titlesShown(), "Gear Boost Hail Boost Lamp - Map - - - - -")
	same(t, "the selected places after a move to a game profile", p.marked(), "3")
}

func TestDragBackIsAClick(t *testing.T) {
	each(t, map[string]struct {
		modifiers, place int
		marked           string
	}{
		"without a key":    {0, 1, "1"},
		"with Ctrl":        {withCtrl, 1, "0 2"},
		"with Shift":       {withShift, 6, "2 4 6"},
		"another one":      {0, 4, "4"},
		"another and Ctrl": {withCtrl, 4, "0 1 2 4"},
	}, func(t *testing.T, c struct {
		modifiers, place int
		marked           string
	}) {
		for _, on := range byName(bothDevices) {
			p := onSeveral(t, on, screen{})
			selecting(0, 1, 2)(p)
			p.dragWith(c.modifiers, at(c.place), at(c.place), still)
			p.forward(time.Second)
			same(t, on.page+": the selected places", p.marked(), c.marked)
			same(t, on.page+": the buttons", p.titlesShown(), "Gear Boost Hail - Lamp - Map - - - - -")
			p.popupOpen(on.page+" after the drag", false)
			p.bar(on.page+" after the drag", "")
		}
	})
}

func TestPageOfSeveralButtons(t *testing.T) {
	each(t, bothDevices, func(t *testing.T, c onDevice) {
		p := onSeveral(t, c, screen{})
		clicking(at(0))(p)
		same(t, "the lines with one", p.say(".bnote"), selectHint+" / "+dragOnly)
		same(t, "the actions with one", p.visible(deleteButton), true)
		var role string
		p.js(`document.querySelector(".bselected").getAttribute("role")`, &role)
		same(t, "the role of the line for a screen reader", role, "status")

		selecting(0, 1, 2)(p)
		same(t, "the line", p.say(selectedSay), "3 buttons selected")
		same(t, "the lines with three", p.say(".bnote"), escHint+" / Drag one of these buttons to move all 3. Hold Ctrl while you drag to copy them.")
		for _, key := range []string{copyButton, moveButton, deleteButton} {
			same(t, key+" with three", p.visible(key), true)
		}
		same(t, "Change of what they do", p.visible(changeDoes), false)
		var pictures []bool
		p.js(`Array.from(document.querySelectorAll(`+text(t, largeMany+" > img")+`)).map(function (n) { return testPage.shows(n) && /^data:image/.test(n.src); })`, &pictures)
		same(t, "the pictures in the large one", pictures, []bool{true, true, true})
		same(t, "the one large picture", p.visible(".blarge > img"), false)
		same(t, "the first card", p.say(firstCard+" h2"), "What these buttons show")
		same(t, "the second card", p.say(secondCard+" h2"), "What these buttons do")
		same(t, "the line in the second card", p.say(secondCard+" > .note"), selectOne)
		near(t, "the height of that line", p.side(secondCard+" > .note").Bottom-p.side(secondCard+" > .note").Top, 30)

		p.press("Escape", 0)
		same(t, "the first card with one again", p.say(firstCard+" h2"), "What this button shows")
		same(t, "the second card with one again", p.say(secondCard+" h2"), "What this button does")
		same(t, "Change with one again", p.visible(changeDoes), true)
		same(t, "the large picture with one again", p.visible(".blarge > img"), true)
		same(t, "the lines with one again", p.say(".bnote"), dragHint)
	})
}

func TestCardsOfSeveralButtons(t *testing.T) {
	icon := func(name string) object { return object{"symbol": "media/symbols/" + name + ".png"} }
	picture := func(name string) object { return object{"picture": "media/pictures/" + name + ".png", "title": ""} }
	each(t, map[string]struct {
		buttons     []object
		shows, does []string
		instead     string
	}{
		"all the same": {
			[]object{aButton(0, "Gear", icon("lock")), aButton(1, "Gear", icon("lock"))},
			[]string{"Text: Gear", "Icon: Lock", "Icon color: Blue", plainFont}, []string{"Press keys: A", onPress}, "",
		},
		"everything differs": {
			[]object{
				aButton(0, "Gear", with(icon("lock"), "font", "Orbitron")), aButton(1, "Boost", with(icon("rocket"), "color", "#FF9A3D")),
				aButton(2, "Hail", object{"steps": []object{{"keys": []string{"H"}}}, "hold": true, "color": "#00AAFF"}),
			},
			[]string{"Text: Mixed", "Icon: Mixed", "Icon color: Mixed", "Font: Mixed"}, []string{"Steps: Mixed", "When to run: Mixed"}, "",
		},
		"only the steps differ": {
			[]object{aButton(0, "Gear", nil), aButton(1, "Gear", object{"steps": []object{{"keys": []string{"H"}}}})},
			[]string{"Text: Gear", "Icon: None", "Icon color: Blue", plainFont}, []string{"Steps: Mixed", onPress}, "",
		},
		"one without steps": {
			[]object{aButton(0, "Gear", nil), aButton(1, "Gear", object{"steps": []object{}})},
			[]string{"Text: Gear", "Icon: None", "Icon color: Blue", plainFont}, []string{"Steps: Mixed", onPress}, "",
		},
		"none has steps": {
			[]object{aButton(0, "Gear", object{"steps": []object{}}), aButton(1, "Gear", object{"steps": []object{}})},
			[]string{"Text: Gear", "Icon: None", "Icon color: Blue", plainFont}, nil, "",
		},
		"a text and a plugin": {
			[]object{aButton(0, "Gear", nil), aButton(1, "", aValue("sc", "speed", "Speed\n{value}"))},
			[]string{"Text or plugin: Mixed", "Icon: None", "Icon color: Blue", plainFont}, []string{"Press keys: A", onPress}, "",
		},
		"one text is off": {
			[]object{aButton(0, "Gear", with(icon("lock"), "hideTitle", true)), aButton(1, "Gear", icon("lock"))},
			[]string{"Text: Mixed", "Icon: Lock", "Icon color: Blue", plainFont}, []string{"Press keys: A", onPress}, "",
		},
		"no icon and no frame": {
			[]object{aButton(0, "Gear", object{"frame": false, "color": "#FF9A3D"}), aButton(1, "Gear", nil)},
			[]string{"Text: Gear", "Icon: None", "Icon color: Blue", plainFont}, []string{"Press keys: A", onPress}, "",
		},
		"a picture and a text": {
			[]object{aButton(0, "", picture("sky")), aButton(1, "Gear", nil)},
			[]string{"Text or picture: Mixed", "Icon: None", "Icon color: Blue", plainFont}, []string{"Press keys: A", onPress}, "",
		},
		"only pictures": {
			[]object{aButton(0, "", picture("sky")), aButton(1, "", picture("sea"))},
			[]string{"Picture: Mixed"}, []string{"Press keys: A", onPress}, "Buttons that show only a picture have no color or font to change.",
		},
	}, func(t *testing.T, c struct {
		buttons     []object
		shows, does []string
		instead     string
	}) {
		p := onSeveral(t, bothDevices["DisplayPad"], screen{}, c.buttons...)
		clicking(at(0))(p)
		p.press("a", withCtrl)
		p.forward(time.Second)
		same(t, "what they show", p.lines(firstCard), c.shows)
		same(t, "what they do", p.lines(secondCard), c.does)
		same(t, "Change", p.visible(changeShows), c.instead == "")
		same(t, "the line in place of Change", p.say(firstCard+" > .note"), c.instead)
		same(t, "the line in the second card", p.say(secondCard+" > .note"), selectOne)
	})
	p := onSeveral(t, bothDevices["DisplayPad"], screen{})
	selecting(0, 1, 2, 4)(p)
	var fronts []int
	p.js(`Array.from(document.querySelectorAll(".bcard:nth-of-type(1) .bline dd")).map(function (n) { return n.querySelectorAll(".bglyph-tile, .bpaint").length; })`, &fronts)
	same(t, "the icons and colors in front of Mixed", fronts, []int{0, 2, 2, 0})
}

func TestWaysToOpenSeveral(t *testing.T) {
	each(t, map[string]struct {
		open func(*page)
		back string
	}{
		"Change":            {clicking(changeShows), "change:shows"},
		"Enter":             {keying("Enter"), "place:2"},
		"Space":             {keying(" "), "place:2"},
		"the large picture": {clicking(".blarge"), "place:2"},
		"Enter on one that isn't selected": {func(p *page) {
			p.press("ArrowLeft", withCtrl)
			p.clickWith(withCtrl, at(1))
			p.press("Enter", 0)
			p.forward(time.Second)
		}, "place:1"},
		"Enter while the keyboard is beside": {func(p *page) {
			p.press("ArrowLeft", withCtrl)
			p.press("ArrowDown", withCtrl)
			p.press("Enter", 0)
			p.forward(time.Second)
		}, ""},
	}, func(t *testing.T, c struct {
		open func(*page)
		back string
	}) {
		for _, on := range byName(bothDevices) {
			p := onSeveral(t, on, screen{}, append(severalOf(), aButton(5, "Dock", nil))...)
			selecting(0, 5, 1, 2)(p)
			c.open(p)
			back := c.back
			if back == "" {
				back = fmt.Sprint("place:", 1+map[string]int{"kb7": 3, "displaypad": 6}[on.page])
			}
			p.popupOpen(on.page, true)
			n := len(strings.Fields(p.marked()))
			same(t, on.page+": the heading", p.steps(), []string{fmt.Sprintf("How these %d buttons look now", n)})
			same(t, on.page+": the buttons of the popup", p.foot(), "Cancel, Save blue")
			p.press("Escape", 0)
			p.forward(time.Second)
			p.popupOpen(on.page+" after Esc", false)
			p.focus(on.page+" after Esc", back)
			same(t, on.page+": the selection after Esc", len(strings.Fields(p.marked())), n)
		}
	})
	p := onSeveral(t, bothDevices["DisplayPad"], screen{}, aButton(0, "", object{"picture": "media/pictures/sky.png"}), aButton(1, "", object{"picture": "media/pictures/sea.png"}))
	selecting(0, 1)(p)
	p.press("Enter", 0)
	p.forward(time.Second)
	p.popupOpen("with only pictures", false)
}
