// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"
)

func init() {
	notCompared = append(notCompared,
		"TestTheSidebarsOrderIsTakenOver", "TestTheSidebarsOrderWithFreePlaces", "TestTheSidebarsOrderIsOffered", "TestTheSidebarsOrderOnEveryTab", "TestRoomOfTheSidebarsOrder")
}

const (
	takeOver   = `[data-key="profile:order"]`
	otherOrder = "The sidebar has these profiles in a different order."
)

func (p *page) sidebarFirst(rows ...string) {
	p.t.Helper()
	for i, row := range rows {
		p.setFocus(row)
		for range 10 - i {
			p.press("ArrowUp", withAlt)
		}
		for range i {
			p.press("ArrowDown", withAlt)
		}
	}
	p.forward(time.Second)
}

func (p *page) offered(when string, want bool) {
	p.t.Helper()
	same(p.t, "the button "+when, p.visible(takeOver), want)
}

func TestTheSidebarsOrderIsTakenOver(t *testing.T) {
	p := open(t, screen{})
	p.offered("in the same order", false)
	p.sidebarFirst(deepRow)
	p.offered("in another order", true)
	p.row7("before it is selected", threeOfKB7)
	var about []string
	p.js(`(function (b) {
		var q = b.parentNode.querySelector(".bstep-q");
		return [b.textContent, b.className, document.getElementById(b.getAttribute("aria-describedby")).textContent, q.getAttribute("aria-label"), String(document.querySelector('[role="group"][aria-label="Profiles on the KB7"]').contains(b))];
	}(document.querySelector('`+takeOver+`')))`, &about)
	same(t, "what it says", about, []string{"Use the sidebar's order", "bsmall", otherOrder, "About this order", "false"})
	p.hover(".places-side .bstep-q")
	same(t, "the explanation", p.say(".btip"), otherOrder)
	p.pointAway()
	version := p.placesVersion()
	p.setFocus(takeOver)
	p.press("Enter", 0)
	p.forward(time.Second)
	p.row7("after it", "1 Desktop, 2 Deep Dive, 3 Space Trader now shown, 4 +, 5 +")
	p.bar("after it", orderWaits+"Deep Dive and Space Trader to the KB7 again. / Save / Discard")
	p.focus("after it", "profile:2")
	p.offered("after it", false)
	same(t, "what was written", p.savedPlaces()[1:], []string{})
	clicking(discardButton)(p)
	p.row7("after Discard", threeOfKB7)
	p.offered("after Discard", true)
	clicking(takeOver)(p)
	p.fromNow()
	clicking(saveButton)(p)
	same(t, "the calls", p.savedPlaces(), placesSent(version, sent("profiles/deep-dive.toml", 1)+","+sent("profiles/space-trader.toml", 2)))
	p.offered("after Save", false)
}

func TestTheSidebarsOrderWithFreePlaces(t *testing.T) {
	p := open(t, screen{})
	version := p.placesVersion()
	p.dragRow(chip(1), p.middle(chip(4)), still)
	p.dragRow(chip(2), p.middle(chip(5)), still)
	p.row7("with two free places first", "1 +, 2 +, 3 Deep Dive, 4 Desktop, 5 Space Trader now shown")
	p.offered("for moves that wait", true)
	clicking(takeOver)(p)
	p.row7("after it", "1 +, 2 +, 3 Desktop, 4 Space Trader now shown, 5 Deep Dive")
	clicking(saveButton)(p)
	same(t, "the calls", p.savedPlaces(), placesSent(version, sent("desktop", 2)+","+sent("profiles/space-trader.toml", 3)+","+sent("profiles/deep-dive.toml", 4)))

	p = open(t, screen{setup: longProfiles()})
	p.dragRow(chip(4), p.middle(chip(5)), still)
	p.bar("for the last two", orderWaits+"Euro Truck Simulator 2 and Microsoft Flight Simulator 2024 to the KB7 again. / Save / Discard")
	clicking(takeOver)(p)
	p.bar("back in the sidebar's order", "")
	p.focus("back in the sidebar's order", "profile:1")
}

func TestTheSidebarsOrderIsOffered(t *testing.T) {
	p := open(t, screen{})
	p.sidebarFirst(musicRow)
	p.offered("while only another game profile stands elsewhere", false)
	p.setFocus(chip(3))
	p.press("ArrowRight", withAlt)
	p.offered("with a free place in between", false)
	p.press("ArrowLeft", withAlt)
	p.press("ArrowLeft", withAlt)
	p.offered("once two changed places", true)
	p.next("saveProfilePlaces", object{"wait": true})
	clicking(saveButton)(p)
	p.offered("during a save", false)
	p.release("saveProfilePlaces", 1)
	p.forward(time.Second)
	p.offered("after the save", true)
	p.setFocus(deepRow)
	p.press("ArrowUp", withAlt)
	p.offered("once the sidebar has the same order", false)
	p.press("ArrowDown", withAlt)
	p.offered("once the sidebar has another order again", true)
	p.become("folder")
	p.offered("while the folder can't be read", false)
}

func TestTheSidebarsOrderOnEveryTab(t *testing.T) {
	p := open(t, screen{})
	p.sidebarFirst(deepRow)
	for _, tab := range []string{"buttons", "lighting", "mixer", "screen", "advanced"} {
		p.visitTab("kb7", tab)
		p.offered("on "+tab, true)
	}
	clicking(chip(4))(p)
	p.offered("on the card of a free place", true)
	clicking(takeOver)(p)
	p.focus("on the card of a free place", "profile:3")
	same(t, "the card", p.say(".pcard h2"), "Profile 4 isn't in use by Commander")
}

type sideBoxes struct {
	Chips                              []side
	Button, Help, Row, Tabs, Rename    side
	HeadRight, Middle, ButtonAt, Scale float64
}

func (p *page) sideBoxes() (out sideBoxes) {
	p.t.Helper()
	p.js(`(function () {
		var box = function (n) { var r = n.getBoundingClientRect(); return { left: r.left, right: r.right, top: r.top, bottom: r.bottom }; };
		var one = function (s) { return box(document.querySelector(s)); };
		return {
			chips: Array.from(document.querySelectorAll(".places .chip")).map(box), button: one(".places-side > .bsmall"), help: one(".places-side .bstep-q"),
			row: one(".places"), tabs: one('#main [role="tablist"]'), rename: one(".rename-row button")
		};
	}())`, &out)
	return out
}

func TestRoomOfTheSidebarsOrder(t *testing.T) {
	cases := map[string]screen{}
	for _, theme := range themes {
		for _, width := range []int{900, 1440, 1920} {
			for _, sidebar := range []int{232, 480} {
				for name, s := range byName(map[string]screen{"": {}, " long names": {named: true, setup: longProfiles()}}) {
					setup := object{"settings": object{"sideWidth": sidebar}}
					for answer, change := range s.setup {
						setup[answer] = change
					}
					cases[fmt.Sprintf("%s %d %d%s", theme, width, sidebar, name)] = screen{theme: theme, width: width, height: 900, named: s.named, setup: setup}
				}
			}
		}
	}
	near := func(a, b float64) bool { return math.Abs(a-b) < 0.6 }
	each(t, cases, func(t *testing.T, s screen) {
		p := open(t, s)
		p.visitTab("kb7", "buttons")
		before := p.sideBoxesWithout()
		p.setFocus(chip(2))
		if strings.Contains(t.Name(), "long") {
			p.sidebarFirst(spaceRowOf(2))
		} else {
			p.sidebarFirst(deepRow)
		}
		p.offered("in another order", true)
		is := p.sideBoxes()
		p.layout(t, t.Name()+" sidebar order")
		last := is.Chips[len(is.Chips)-1]
		if !near(is.Help.Right, is.Rename.Right) {
			t.Errorf("the ? ends at %.1f and Rename at %.1f", is.Help.Right, is.Rename.Right)
		}
		if middle := (is.Button.Top + is.Button.Bottom) / 2; !near(middle, (is.Help.Top+is.Help.Bottom)/2) {
			t.Errorf("the button and its ? aren't on one line")
		} else if is.Button.Top < last.Bottom {
			if !near(middle, (last.Top+last.Bottom)/2) || is.Button.Left < last.Right+8 {
				t.Errorf("the button at %.1f to %.1f isn't beside the last profile %+v", is.Button.Top, is.Button.Bottom, last)
			}
			if !near(is.Tabs.Top, before.Top) {
				t.Errorf("the tabs moved from %.1f to %.1f", before.Top, is.Tabs.Top)
			}
		} else if !near(is.Button.Top-last.Bottom, 8) {
			t.Errorf("the button stands %.1f px under the profiles, want the row's gap of 8", is.Button.Top-last.Bottom)
		}
		if room := is.Row.Right - last.Right; room >= is.Help.Right-is.Button.Left+8 && is.Button.Top >= last.Bottom {
			t.Errorf("the button stands on a line of its own, and the last line of the profiles has %.1f px left", room)
		}
		for i, c := range is.Chips {
			if c.Right > is.Row.Right+0.6 || c.Left < is.Row.Left-0.6 {
				t.Errorf("profile %d is outside the row", i+1)
			}
		}
	})
}

func (p *page) sideBoxesWithout() (tabs side) {
	p.t.Helper()
	p.js(`(function (r) { return { left: r.left, right: r.right, top: r.top, bottom: r.bottom }; }(document.querySelector('#main [role="tablist"]').getBoundingClientRect()))`, &tabs)
	return tabs
}
