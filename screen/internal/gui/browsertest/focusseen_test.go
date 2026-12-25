// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"fmt"
	"testing"
	"time"
)

func init() {
	comparedTests = append(comparedTests, TestFocusStaysClearOfTheSaveBar, TestSaveBarComesOverTheFocus)
}

const focusIsSeen = `(function (n) {
	if (!n || n === document.body) { return { key: "", again: false, hidden: 0 }; }
	var before = window.focusSeen = window.focusSeen || [];
	var again = before.indexOf(n) >= 0, r = n.getBoundingClientRect();
	before.push(n);
	return {
		key: (n.dataset.key || n.id || n.className) + " " + (n.getAttribute("aria-label") || n.textContent || "").trim().slice(0, 30),
		again: again,
		hidden: [[r.left + r.width / 2, r.top + r.height / 2], [r.left + 4, r.top + 3], [r.right - 4, r.bottom - 3]].filter(function (at) {
			var hit = document.elementFromPoint(at[0], at[1]);
			return !hit || !(n.contains(hit) || hit.contains(n));
		}).length
	};
}(document.activeElement))`

var focusPages = []struct {
	page, tab string
	change    func(*page)
}{
	{aGame, "", func(p *page) { p.write("#gp-short", "ST") }},
	{"kb7", "buttons", func(p *page) { p.deleteAt(1) }},
	{"kb7", "lighting", func(p *page) { p.nudge("#main .lbright .brange, #main .brange") }},
	{"kb7", "screen", func(p *page) { p.nudge("#main select, #main .brange") }},
	{"g703", "g703:buttons", func(p *page) { p.click(".mpbtncard .seg button:nth-child(4)") }},
	{"g703", "g703:lighting", func(p *page) { p.nudge("#main .brange") }},
	{"g703", "g703:pointer", func(p *page) { p.click(keyed("mp:default:0")) }},
	{"displaypad", "displaypad:screen", func(p *page) { p.nudge(keyed("displaypad:brightness")) }},
	{"motherboard", "motherboard:lighting", func(p *page) { p.nudge("#main .brange") }},
}

func (p *page) nudge(selector string) {
	p.t.Helper()
	p.setFocus(selector)
	p.press("ArrowUp", 0)
	p.press("ArrowDown", 0)
	p.press("ArrowDown", 0)
}

func TestFocusStaysClearOfTheSaveBar(t *testing.T) {
	alongside(t)
	for _, on := range focusPages {
		t.Run(on.page+" "+on.tab, func(t *testing.T) {
			t.Parallel()
			for _, size := range []struct{ width, height int }{{900, 600}, {1150, 950}} {
				p := open(t, screen{width: size.width, height: size.height})
				p.visitTab(on.page, on.tab)
				on.change(p)
				p.forward(time.Second)
				if p.seen().Bar == "" {
					t.Fatal("nothing is unsaved, so this test looks at nothing")
				}
				p.js("document.activeElement.blur(), window.focusSeen = [], 0", nil)
				for _, keys := range []int{0, withShift} {
					p.js("window.focusSeen = [], 0", nil)
					for range 90 {
						p.press("Tab", keys)
						var f struct {
							Key    string
							Again  bool
							Hidden int
						}
						p.js(focusIsSeen, &f)
						if f.Again {
							break
						}
						if f.Hidden > 0 {
							t.Errorf("%d, Tab with %d: %d of 3 points of %s are covered", size.width, keys, f.Hidden, f.Key)
						}
					}
				}
			}
		})
	}
}

func TestSaveBarComesOverTheFocus(t *testing.T) {
	alongside(t)
	for _, on := range []struct{ page, tab, control string }{
		{"displaypad", "displaypad:screen", keyed("displaypad:brightness")},
		{"motherboard", "motherboard:lighting", "#main .brange"},
	} {
		t.Run(on.page, func(t *testing.T) {
			t.Parallel()
			p := open(t, screen{width: 900, height: 600})
			p.visitTab(on.page, on.tab)
			for _, height := range []int{600, 560, 520, 480, 440, 400} {
				p.resize(900, height)
				p.setFocus(on.control)
				p.press("ArrowDown", 0)
				p.forward(time.Second)
				var f struct {
					Key    string
					Hidden int
				}
				p.js("window.focusSeen = [], 0", nil)
				p.js(focusIsSeen, &f)
				same(t, fmt.Sprintf("the points of %s that are covered in %d px", f.Key, height), f.Hidden, 0)
				p.press("ArrowUp", 0)
				p.forward(time.Second)
			}
		})
	}
}
