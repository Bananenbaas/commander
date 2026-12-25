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
	comparedTests = append(comparedTests, TestSmallViewOfThePage, TestSmallViewFollowsTheButton, TestSmallViewGrows, TestSmallViewByKeyboard, TestSmallViewUnderThePointer, TestSmallViewStillness, TestLayoutOfTheSmallView)
}

const (
	smallView = `[data-key="pop:device"]`
	inView    = smallView + " .bloupe-view"
)

func (p *page) grown() bool {
	p.t.Helper()
	var said string
	p.js(`document.querySelector('`+smallView+`').getAttribute("aria-expanded")`, &said)
	is := p.side(inView)
	rest := p.side(smallView)
	large := is.Right-is.Left > rest.Right-rest.Left+1
	same(p.t, "what a screen reader hears of the size", said, fmt.Sprint(large))
	return large
}

func (p *page) grows(when string, want bool) {
	p.t.Helper()
	same(p.t, "the small view is large "+when, p.grown(), want)
}

func TestSmallViewOfThePage(t *testing.T) {
	each(t, map[string]struct {
		page, tab, turn, place string
		places, columns, here  int
	}{
		"KB7":             {"kb7", "buttons", "", "place:4", 12, 3, 4},
		"KB7 page 3":      {"kb7", "buttons", "bpage:3", "place:10", 11, 3, 10},
		"DisplayPad":      {"displaypad", "displaypad:buttons", "", "place:1", 12, 6, 1},
		"DisplayPad last": {"displaypad", "displaypad:buttons", "", "place:11", 12, 6, 11},
	}, func(t *testing.T, c struct {
		page, tab, turn, place string
		places, columns, here  int
	}) {
		p := open(t, screen{})
		p.visitTab(c.page, c.tab)
		if c.turn != "" {
			clicking(keyed(c.turn))(p)
		}
		p.choose(keyed(c.place))
		clicking(changeShows)(p)
		var is struct {
			Places, Columns int
			Here            []int
			Name, Hidden    string
		}
		p.js(`(function (all, view) {
			var tops = all.map(function (n) { return n.getBoundingClientRect().top; });
			return {
				places: all.length, columns: tops.filter(function (t) { return t === tops[0]; }).length,
				here: all.map(function (n, i) { return n.classList.contains("here") ? i : -1; }).filter(function (i) { return i >= 0; }),
				name: document.querySelector('`+smallView+`').getAttribute("aria-label"), hidden: view.getAttribute("aria-hidden")
			};
		}(Array.from(document.querySelectorAll('`+inView+` > *')).filter(testPage.shows), document.querySelector('`+inView+`')))`, &is)
		same(t, "the places", is.Places, c.places)
		same(t, "the places in a row", is.Columns, c.columns)
		same(t, "the framed places", is.Here, []int{c.here})
		same(t, "its name", is.Name, "Larger view of the buttons")
		same(t, "its places for a screen reader", is.Hidden, "true")
		stage, view, foot := p.side(".bpop-stage"), p.side(inView), p.side(".bpop-foot")
		near(t, "its left edge, as the preview", view.Left, stage.Left)
		near(t, "the room between the preview and it", view.Top-stage.Bottom, 16)
		if view.Right > stage.Right+1 || view.Bottom > foot.Top-19 {
			t.Errorf("the small view stands at %+v, the preview at %+v, and the foot at %+v", view, stage, foot)
		}
	})
}

func (p *page) viewed() []string {
	p.t.Helper()
	var out []string
	p.js(`Array.from(document.querySelectorAll('`+inView+` > *')).map(function (n) {
		var img = n.querySelector("img");
		return img && testPage.shows(img) ? img.getAttribute("src") : "";
	})`, &out)
	return out
}

func TestSmallViewFollowsTheButton(t *testing.T) {
	p := open(t, screen{})
	p.choose(keyed("place:0"))
	var grid []string
	p.js(`Array.from(document.querySelectorAll(".bplaces img")).map(function (n) { return testPage.shows(n) ? n.getAttribute("src") : ""; })`, &grid)
	p.fromNow()
	clicking(changeShows)(p)
	was := p.viewed()
	if len(was) != 12 || len(grid) != 12 {
		t.Fatalf("%d places in the small view and %d in the grid", len(was), len(grid))
	}
	same(t, "the pictures of the other buttons", was[1:], grid[1:])
	var large string
	p.js(`document.querySelector(".bpop-stage img").getAttribute("src")`, &large)
	same(t, "the picture of this button", was[0], large)
	same(t, "the pictures drawn for it", p.asked("renderButton"), []string{})
	p.next("renderButton", object{"wait": true})
	p.write(popupText, "X")
	p.forward(time.Second)
	same(t, "the pictures while the next one is drawn", p.viewed(), was)
	p.release("renderButton", 1)
	p.forward(time.Second)
	now := p.viewed()
	same(t, "the other pictures after a change", now[1:], was[1:])
	if now[0] == was[0] || now[0] == "" {
		t.Error("the small view keeps the old picture of this button")
	}
	same(t, "the pictures drawn for a change", len(p.asked("renderButton")), 1)

	clicking(popupCancel, at(8))(p)
	same(t, "the framed place of a new button", p.viewed()[8] != "", true)
	p.next("renderButton", object{"error": "renderButton: the title doesn't fit"})
	p.write(popupText, "W")
	p.forward(time.Second)
	same(t, "the framed place of a button that can't be drawn", p.viewed()[8], "")
}

func TestSmallViewGrows(t *testing.T) {
	by := func(key string) func(*page) {
		return func(p *page) { p.setFocus(smallView); p.press(key, 0) }
	}
	ways := map[string]func(*page){"the pointer": func(p *page) { p.hover(inView) }, "Enter": by("Enter"), "Space": by(" ")}
	each(t, map[string]struct{ page, tab string }{
		"KB7":        {"kb7", "buttons"},
		"DisplayPad": {"displaypad", "displaypad:buttons"},
	}, func(t *testing.T, c struct{ page, tab string }) {
		p := open(t, screen{})
		p.visitTab(c.page, c.tab)
		for _, size := range []struct{ width, height int }{{1150, 950}, {900, 600}, {1920, 1060}} {
			p.resize(size.width, size.height)
			for name, grow := range ways {
				where := fmt.Sprint(size.width, " with ", name, ": ")
				clicking(at(0), changeShows)(p)
				p.pointAway()
				p.grows(where+"at first", false)
				rest := p.side(inView)
				grow(p)
				p.drawn()
				p.grows(where+"after it", true)
				is, box := p.side(inView), p.side(popup)
				times := (is.Right - is.Left) / (rest.Right - rest.Left)
				near(t, where+"the shape", (is.Bottom-is.Top)/(rest.Bottom-rest.Top)*100, times*100)
				room := min(is.Left-box.Left, box.Right-is.Right, is.Top-p.side(".bpop-top").Bottom, p.side(".bpop-foot").Top-is.Bottom)
				if room < 19 {
					t.Errorf("%sthe room around the large view is %.1f", where, room)
				}
				if times < 1.5 || times > 3.01 || times < 2.99 && math.Abs(room-20) > 1.5 {
					t.Errorf("%sit is %.2f times as large, with %.1f px of room", where, times, room)
				}
				p.press("Escape", 0)
				p.grows(where+"after Escape", false)
				p.popupOpen(where+"after Escape", true)
				p.press("Escape", 0)
				p.popupOpen(where+"after Escape again", false)
			}
		}
	})
}

func TestSmallViewByKeyboard(t *testing.T) {
	p := open(t, screen{})
	clicking(at(0), changeShows)(p)
	p.pointAway()
	p.setFocus(keyed("pop:step:2"))
	p.press("Tab", 0)
	p.focus("after Tab", "pop:device")
	p.press("Tab", 0)
	p.press("Tab", withShift)
	p.focus("after Shift+Tab", "pop:device")
	p.grows("with only the focus", false)
	p.press("Enter", 0)
	p.grows("after Enter", true)
	p.press("Enter", 0)
	p.grows("after Enter again", false)
	p.press(" ", 0)
	p.grows("after the space bar", true)
	p.press("Tab", 0)
	p.grows("without the focus", false)
	p.click(smallView)
	p.focus("after a click with the mouse", "pop:kind:text")
}

func TestSmallViewUnderThePointer(t *testing.T) {
	p := open(t, screen{})
	clicking(at(0), changeShows)(p)
	p.hover(inView)
	p.grows("under the pointer", true)
	p.press("Escape", 0)
	p.grows("after Escape under the pointer", false)
	p.popupOpen("after Escape under the pointer", true)
	p.pointAway()
	p.hover(inView)
	p.grows("under the pointer again", true)
	p.pointAway()
	p.grows("without the pointer", false)

	under := p.middle(inView)
	clicking(popupCancel)(p)
	p.setFocus(changeShows)
	p.mouse("Moved", under, 0)
	p.forward(0)
	p.press("Enter", 0)
	p.forward(time.Second)
	p.drawn()
	p.popupOpen("over the pointer", true)
	p.grows("when the popup opens under a still pointer", false)
	under.X += 2
	p.mouse("Moved", under, 0)
	p.forward(0)
	p.grows("once the pointer moves", true)
}

func TestSmallViewStillness(t *testing.T) {
	p := open(t, screen{})
	clicking(at(0), changeShows)(p)
	lasts := func() string {
		var out string
		p.js(`getComputedStyle(document.querySelector('`+inView+`')).transitionDuration`, &out)
		return out
	}
	same(t, "the motion with reduced motion", lasts(), "0s")
	p.do("Emulation.setEmulatedMedia", object{"features": []object{{"name": "prefers-reduced-motion", "value": "no-preference"}}})
	if got := lasts(); got == "0s" || strings.Contains(got, ",") {
		t.Errorf("the motion takes %q", got)
	}
}

func TestLayoutOfTheSmallView(t *testing.T) {
	alongside(t)
	for _, theme := range themes {
		for name, tab := range map[string][2]string{"KB7": {"kb7", "buttons"}, "DisplayPad": {"displaypad", "displaypad:buttons"}} {
			t.Run(name+" "+theme, func(t *testing.T) {
				t.Parallel()
				p := open(t, screen{theme: theme, width: 1150, height: 950})
				p.visitTab(tab[0], tab[1])
				clicking(at(1), changeShows)(p)
				for _, size := range []struct{ width, height int }{{1150, 950}, {900, 600}} {
					p.resize(size.width, size.height)
					p.pointAway()
					where := fmt.Sprintf("button small view %s %s %d", name, theme, size.width)
					p.layout(t, where)
					p.setFocus(smallView)
					p.press("Enter", 0)
					p.drawn()
					if *pictures != "" {
						p.picture(t, where+" large")
					}
					p.press("Enter", 0)
				}
			})
		}
	}
}
