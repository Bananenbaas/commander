// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"fmt"
	"strings"
	"testing"
)

func init() {
	comparedTests = append(comparedTests, TestButtonsBesideEverySidebar, TestButtonsAskForTheRoomAndNotTheWindow)
}

var (
	buttonWindows = []struct{ width, height int }{{900, 600}, {1100, 950}, {1150, 950}, {1920, 1060}}
	buttonSides   = []int{180, 232, 480}
)

func besideOf(s screen, width int) screen {
	s.setup = with(s.setup, "settings", object{"sideWidth": width})
	return s
}

func (p *page) outOfThePage() []string {
	p.t.Helper()
	var out []string
	p.js(`(function (page) {
		var main = document.getElementById("main");
		var style = getComputedStyle(main);
		var room = main.getBoundingClientRect().left + main.clientWidth - parseFloat(style.paddingRight);
		var end = page.getBoundingClientRect().right;
		var found = end > room + 1 ? ["the page ends " + Math.round(end - room) + " px past the room"] : [];
		return found.concat(Array.from(page.querySelectorAll("*")).filter(function (n) {
			return testPage.shows(n) && !n.closest("svg") && n.getBoundingClientRect().right > end + 1;
		}).map(function (n) { return n.className + " ends " + Math.round(n.getBoundingClientRect().right - end) + " px past the page"; }));
	}(document.querySelector(".bpage")))`, &out)
	return out
}

func (p *page) onEachOther() []string {
	p.t.Helper()
	var out []string
	p.js(`(function (boxes) {
		var found = [];
		boxes.forEach(function (a, i) {
			boxes.slice(i + 1).forEach(function (b) {
				var r = a.getBoundingClientRect();
				var s = b.getBoundingClientRect();
				var by = Math.min(Math.min(r.right, s.right) - Math.max(r.left, s.left), Math.min(r.bottom, s.bottom) - Math.max(r.top, s.top));
				if (by > 0.6) {
					found.push(a.className + " and " + b.className + " by " + Math.round(by) + " px");
				}
			});
		});
		return found;
	}(Array.from(document.querySelectorAll(".bpage :is(.bplaces, .bpages, .blarge, .bactions, .bcard, .bnote)")).filter(function (n) { return testPage.shows(n); })))`, &out)
	return out
}

func TestButtonsBesideEverySidebar(t *testing.T) {
	alongside(t)
	for _, side := range buttonSides {
		for device, on := range byName(bothDevices) {
			for _, mode := range []string{"long names", "words twice as long", "words written twice"} {
				t.Run(fmt.Sprintf("%s, %d, %s", device, side, mode), func(t *testing.T) {
					t.Parallel()
					p := open(t, besideOf(buttonsInMode(mode), side))
					p.visitTab(on.page, on.tab)
					for _, state := range []struct {
						name string
						do   func(*page)
					}{
						{"an empty place", clicking(at(8), popupCancel)},
						{"every step", clicking(at(4))},
						{"unsaved", func(p *page) { p.deleteAt(5); clicking(at(2))(p) }},
						{"the popup", clicking(at(0), changeShows, lookStep)},
						{"copy to", clicking(popupCancel, copyButton)},
					} {
						state.do(p)
						p.pointAway()
						for _, size := range buttonWindows {
							p.resize(size.width, size.height)
							name := fmt.Sprintf("wide, %s, %s, %s, %d with %d", device, state.name, mode, size.width, side)
							p.run(name, func(t *testing.T) {
								if mode == "words written twice" {
									p.js(longWords, nil)
									defer p.js("testShortWords()", nil)
								}
								p.layout(t, name)
								same(t, "what is past the page", p.outOfThePage(), []string{})
								same(t, "what lies over something else", p.onEachOther(), []string{})
								p.onTheScale(size.width)
							})
						}
					}
				})
			}
		}
	}
}

func TestButtonsAskForTheRoomAndNotTheWindow(t *testing.T) {
	alongside(t)
	for device, on := range byName(bothDevices) {
		t.Run(device, func(t *testing.T) {
			t.Parallel()
			var first string
			for _, c := range []struct{ width, side int }{{902, 232}, {1150, 480}, {850, 180}} {
				p := open(t, besideOf(screen{width: c.width, height: 950}, c.side))
				p.visitTab(on.page, on.tab)
				p.choose(at(0))
				var boxes []string
				p.js(`Array.from(document.querySelectorAll("#main, #main .bpage, #main .bpage *")).filter(function (n) {
					return testPage.shows(n) && !n.closest("svg");
				}).map(function (n) {
					var main = document.getElementById("main").getBoundingClientRect();
					var r = n.getBoundingClientRect();
					return n.className + " " + [r.left - main.left, r.top, r.width, r.height].map(Math.round).join(" ");
				})`, &boxes)
				got := strings.Join(boxes, "\n")
				if first == "" {
					first = got
				}
				same(t, fmt.Sprintf("the page in a window of %d with a sidebar of %d", c.width, c.side), got, first)
			}
		})
	}
}
