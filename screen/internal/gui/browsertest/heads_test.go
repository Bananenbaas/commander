// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"fmt"
	"testing"
)

func init() {
	comparedTests = append(comparedTests, TestHeadsOfEveryDeviceMatch, TestHeadStopsWithTheButtonPage, TestSubtitleUsesTheRoomUnderRename, TestNoCardScrollsAtTheUsualSize, TestHeadingLevels)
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
