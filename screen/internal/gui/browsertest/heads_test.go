// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"fmt"
	"testing"
	"time"
)

func init() {
	comparedTests = append(comparedTests, TestHeadsOfEveryDeviceMatch, TestHeadStopsWithTheButtonPage, TestSubtitleUsesTheRoomUnderRename, TestNoCardScrollsAtTheUsualSize, TestEffectCardHasRoomForItsLayer, TestHeadingLevels,
		TestCutSubtitleOpensByKeyboard, TestLongNameInTheHeading, TestNameOfCommanderShrinksWithTheSidebar)
}

var devicePages = []string{"kb7", "g703", "displaypad", "motherboard"}

func TestHeadsOfEveryDeviceMatch(t *testing.T) {
	p := open(t, screen{width: 1150, height: 950})
	lead, rename := 0.0, side{}
	for i, name := range devicePages {
		p.visitTab(name, "")
		top, at := p.side("#main .lead").Top, p.side("#main .rename-row button")
		if i == 0 {
			lead, rename = top, at
		}
		near(t, "the top of the subtitle on "+name+", as on the KB7", top, lead)
		near(t, "the right edge of Rename on "+name, at.Right, rename.Right)
		near(t, "the top of Rename on "+name, at.Top, rename.Top)
	}
	for _, name := range []string{"kb7", "g703", "displaypad", "settings"} {
		p.visitTab(name, "")
		first, second := p.side("#main [role=tab]"), p.side("#main [role=tab] + [role=tab]")
		near(t, "between two tabs on "+name, second.Left-first.Right, 16)
	}
}

func TestHeadStopsWithTheButtonPage(t *testing.T) {
	p := open(t, screen{width: 1920, height: 1060})
	for _, at := range window {
		if len(at.tabs) == 0 || at.page == "settings" {
			continue
		}
		for _, tab := range at.tabs {
			p.visitTab(at.page, tab)
			left := p.side("#main h1").Left
			near(t, "the right edge of Rename on "+tab, p.side("#main .rename-row button").Right-left, 1100)
			near(t, "the end of the line under the tabs on "+tab, p.side("#main [role=tablist]").Right-left, 1100)
		}
	}
	for _, on := range buttonPages[:2] {
		p.visitTab(on.page, on.tab)
		near(t, "the end of the page of buttons, as Rename", p.side(".bpage").Right, p.side("#main .rename-row button").Right)
	}
}

func TestSubtitleUsesTheRoomUnderRename(t *testing.T) {
	p := open(t, screen{width: 1050, height: 760})
	for _, width := range []int{1050, 1000, 900} {
		p.resize(width, 760)
		p.visitTab("kb7", "mixer")
		var cut bool
		p.js(`(function (n) { return n.scrollWidth > n.clientWidth; }(document.querySelector(".blead-text")))`, &cut)
		head, counts, rename := p.side("#main .phead"), p.side(".blead-counts"), p.side("#main .rename-row button")
		if width == 1050 {
			same(t, "the subtitle at 1050 is cut", cut, false)
		} else if cut {
			near(t, fmt.Sprintf("the end of the subtitle at %d, as the head", width), counts.Right, head.Right)
		}
		if counts.Top < rename.Bottom {
			t.Errorf("%d: the subtitle runs into Rename", width)
		}
	}
}

const (
	productLine = "Turtle Beach Command Series \u00b7 touchscreen, per-key lighting, volume mixer"
	longestName = "Workshop keyboard Workshop keybo"
)

func (p *page) tabStop(selector string) bool {
	p.t.Helper()
	var stop bool
	p.js("document.querySelector("+text(p.t, selector)+").tabIndex === 0", &stop)
	return stop
}

func TestCutSubtitleOpensByKeyboard(t *testing.T) {
	p := open(t, screen{width: 1150, height: 950})
	p.visitTab("kb7", "mixer")
	same(t, "the whole subtitle is a stop for Tab", p.tabStop(".blead-text"), false)
	for _, width := range []int{980, 900} {
		p.resize(width, 760)
		same(t, fmt.Sprint("the cut subtitle at ", width, " is a stop for Tab"), p.tabStop(".blead-text"), true)
		p.setFocus("#side-grip")
		p.press("Tab", 0)
		p.focus("after the sidebar", "head:lead")
		same(t, "what the focus shows", p.say(".btip"), productLine)
		p.wake()
		p.focus("after another state", "head:lead")
		same(t, "what the focus shows after another state", p.say(".btip"), productLine)
		p.press("Escape", 0)
		same(t, "what shows after Escape", p.say(".btip"), "")
		p.press("Tab", 0)
		same(t, "what shows after the next Tab", p.say(".btip"), "")
	}
	p.resize(1150, 950)
	same(t, "the subtitle with room again is a stop for Tab", p.tabStop(".blead-text"), false)
}

func TestLongNameInTheHeading(t *testing.T) {
	alongside(t)
	for _, size := range []struct{ width, height, side int }{{900, 600, 480}, {900, 600, 232}, {1150, 950, 480}, {1920, 1060, 232}} {
		t.Run(fmt.Sprintf("%d with %d", size.width, size.side), func(t *testing.T) {
			t.Parallel()
			p := open(t, screen{width: size.width, height: size.height, setup: object{"settings": object{"sideWidth": size.side}}})
			p.visitTab("kb7", "")
			before := p.side("#main h1")
			clicking(keyed("rename:kb7"))(p)
			p.write(keyed("rename:kb7:name"), longestName)
			p.press("Enter", 0)
			p.forward(time.Second)
			now := p.side("#main h1")
			near(t, "the height of the heading", now.Bottom-now.Top, before.Bottom-before.Top)
			same(t, "the name on hover", p.attribute("#main h1", "title"), longestName)
			same(t, "the cut name is a stop for Tab", p.tabStop("#main h1"), size.side == 480 && size.width == 900)
			if p.tabStop("#main h1") {
				p.setFocus("#side-grip")
				p.press("Tab", 0)
				same(t, "what the focus shows", p.say(".btip"), longestName)
			}
			p.layout(t, fmt.Sprintf("long name %d with %d", size.width, size.side))
		})
	}
}

func TestNameOfCommanderShrinksWithTheSidebar(t *testing.T) {
	for _, c := range []struct {
		side int
		font string
	}{{180, ""}, {232, "22px"}, {480, "22px"}} {
		p := open(t, screen{width: 1150, height: 950, setup: object{"settings": object{"sideWidth": c.side}}})
		name, room := p.side(".brand > span"), p.side(".brand")
		if name.Right > room.Right+0.5 {
			t.Errorf("beside %d the name ends %.1f px in the margin", c.side, name.Right-room.Right)
		}
		var is struct {
			Font string
			Cut  bool
		}
		p.js(`(function (n) { return { font: getComputedStyle(n).fontSize, cut: n.scrollWidth > n.clientWidth }; }(document.querySelector(".brand > span")))`, &is)
		same(t, fmt.Sprint("the name beside ", c.side, " is cut"), is.Cut, false)
		if c.font != "" {
			same(t, fmt.Sprint("the size of the name beside ", c.side), is.Font, c.font)
		}
	}
}

func TestNoCardScrollsAtTheUsualSize(t *testing.T) {
	p := open(t, screen{width: 1150, height: 950})
	for _, at := range lightingPages {
		p.run(at.name, func(t *testing.T) {
			p.visitTab(at.page, at.tab)
			clicking(at.then...)(p)
			var over []string
			p.js(`Array.from(document.querySelectorAll("#main .lsec, #main .card")).filter(function (n) {
				return testPage.shows(n) && n.scrollHeight > n.clientHeight && n.scrollHeight - n.clientHeight < 12 && /auto|scroll/.test(getComputedStyle(n).overflowY);
			}).map(function (n) { return testPage.say(n).slice(0, 40) + " +" + (n.scrollHeight - n.clientHeight); })`, &over)
			same(t, "the cards that scroll for a few pixels", over, []string{})
		})
	}
}

func TestEffectCardHasRoomForItsLayer(t *testing.T) {
	for _, theme := range themes {
		for _, width := range []int{1130, 1150, 1440} {
			t.Run(fmt.Sprint(theme, " ", width), func(t *testing.T) {
				t.Parallel()
				p := open(t, screen{theme: theme, width: width, height: 950})
				p.visitTab("kb7", "lighting")
				clicking(advancedView)(p)
				for _, state := range []string{"saved", "unsaved"} {
					if state == "unsaved" {
						p.nudge(".lbright .brange")
						p.forward(time.Second)
						p.bar("after a change", "You have unsaved changes in Lighting. / Save / Discard")
					}
					for n, name := range []string{"Status light", "Highlight keys", "Ripple", "Wave"} {
						clicking(layer(n+1) + " .lpart-name")(p)
						same(t, "how far the Effect card scrolls with "+name+", "+state, p.scrollsBy(".leffect"), 0.0)
					}
				}
			})
		}
	}
}

func TestHeadingLevels(t *testing.T) {
	p := open(t, screen{width: 1150, height: 950})
	for _, at := range window {
		tabs := at.tabs
		if len(tabs) == 0 {
			tabs = []string{""}
		}
		for _, tab := range tabs {
			p.visitTab(at.page, tab)
			var levels []string
			p.js(`Array.from(document.querySelectorAll("#main :is(h1, h2, h3, h4)")).filter(testPage.shows).map(function (n) { return n.localName + " " + n.textContent; })`, &levels)
			for i, h := range levels {
				if want := map[bool]string{true: "h1", false: "h2"}[i == 0]; h[:2] != want {
					t.Errorf("%s %s: the heading %q, want %s", at.page, tab, h, want)
				}
			}
		}
	}
}
