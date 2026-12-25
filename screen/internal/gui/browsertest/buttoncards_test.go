// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func init() {
	comparedTests = append(comparedTests, TestWholeLinesInTheCards, TestLargePictureOfTheChosenButton, TestLargePictureThatFails, TestColorInAContrastTheme)
}

func pressing(keys ...string) object { return object{"keys": keys} }

func longButtons() []object {
	steps := func(all ...object) object { return object{"steps": all, "confirmMs": 1500} }
	four, five := pressing("LCtrl", "LShift", "LAlt", "F12"), pressing("LCtrl", "LShift", "LAlt", "LWin", "PageDown")
	return []object{
		aButton(0, "Four", steps(four)),
		aButton(1, "Then", steps(four, object{"waitMs": 400})),
		aButton(2, "Chat", steps(object{"run": `C:\Programs\Chat\chat.exe`, "args": []string{"--minimized"}}, object{"open": "https://example.invalid/chat"})),
		aButton(3, "Quantum drive spool and calibrate", object{
			"symbol": "media/symbols/an-icon-with-a-really-long-name-of-one-word.png", "font": "media/fonts/A font with a really long name.ttf",
			"confirmMs": 1500, "state": "Radio", "steps": []object{
				four, {"waitMs": 60000}, {"open": "https://example.invalid/" + strings.Repeat("long", 30)}, {"game": "A game profile with a really long name"}, {}, five,
			},
		}),
	}
}

func TestWholeLinesInTheCards(t *testing.T) {
	each(t, map[string]struct{ page, tab, theme string }{
		"KB7":              {"kb7", "buttons", "dark"},
		"KB7 light":        {"kb7", "buttons", "light"},
		"DisplayPad":       {"displaypad", "displaypad:buttons", "dark"},
		"DisplayPad light": {"displaypad", "displaypad:buttons", "light"},
	}, func(t *testing.T, c struct{ page, tab, theme string }) {
		p := open(t, screen{theme: c.theme})
		p.next("deviceProfile", aProfile("n1", longButtons()...))
		if c.page == "kb7" {
			p.wake()
		} else {
			p.visitTab(c.page, c.tab)
		}
		for _, size := range []struct{ width, height int }{{1150, 950}, {900, 600}, {1410, 1284}} {
			p.resize(size.width, size.height)
			for place := range 4 {
				p.click(keyed(fmt.Sprint("place:", place)))
				p.forward(time.Second)
				p.pointAway()
				where := fmt.Sprintf("button page whole lines %s %s %d %d", c.page, c.theme, size.width, place)
				var cut []string
				p.js(`Array.from(document.querySelectorAll(".bcard-set *")).filter(function (n) {
					return n.scrollWidth > n.clientWidth + 1 && getComputedStyle(n).display !== "inline" || n.title;
				}).map(function (n) { return n.className + " " + n.textContent; })`, &cut)
				same(t, where+": what is cut or only shows on hover", cut, []string{})
				p.layout(t, where)
			}
		}
		if c.page == "kb7" {
			p.click(keyed("place:0"))
			p.forward(time.Second)
			var gap float64
			p.js(`(function (caps) {
				return caps[1].getBoundingClientRect().left - caps[0].getBoundingClientRect().right;
			}(document.querySelectorAll(".bcard .bcap")))`, &gap)
			near(t, "between two keys", gap, 8)
		}
	})
}

func (p *page) picturesShown() (large, small string) {
	p.t.Helper()
	var out [2]string
	p.js(`[".blarge img", ".bplace[aria-pressed=true] img"].map(function (s) {
		var n = document.querySelector(s);
		return testPage.shows(n) ? n.getAttribute("src") : "";
	})`, &out)
	return out[0], out[1]
}

func TestLargePictureOfTheChosenButton(t *testing.T) {
	const sharp = "data:image/svg+xml,<svg xmlns='http://www.w3.org/2000/svg' width='568' height='592'/>"
	each(t, map[string]struct{ page, tab string }{
		"KB7":        {"kb7", "buttons"},
		"DisplayPad": {"displaypad", "displaypad:buttons"},
	}, func(t *testing.T, c struct{ page, tab string }) {
		p := open(t, screen{})
		p.visitTab(c.page, c.tab)
		p.next("renderButton", object{"wait": true, "change": object{"png": sharp}})
		p.fromNow()
		p.click(keyed("place:1"))
		p.forward(time.Second)
		asked := p.asked("renderButton")
		if len(asked) != 1 || !strings.Contains(asked[0], `"large":true`) || !strings.Contains(asked[0], `"device":"`+c.page+`"`) {
			t.Fatalf("the page asked %q, want one large picture", asked)
		}
		large, small := p.picturesShown()
		if large == "" || large != small {
			t.Error("the preview doesn't show the small picture while the large one is drawn")
		}
		p.release("renderButton", 1)
		large, after := p.picturesShown()
		same(t, "the preview", large, sharp)
		same(t, "the picture in the grid", after, small)
		p.fromNow()
		p.click(keyed("place:0"))
		p.click(keyed("place:1"))
		p.forward(time.Second)
		same(t, "the pictures asked again", len(p.asked("renderButton")), 0)
	})
}

func TestLargePictureThatFails(t *testing.T) {
	p := open(t, screen{})
	p.next("renderButton", object{"error": "bad result: bridge: line longer than MaxLine"})
	p.fromNow()
	p.click(keyed("place:1"))
	p.forward(time.Second)
	same(t, "the pictures asked", len(p.asked("renderButton")), 1)
	large, small := p.picturesShown()
	if large == "" || large != small {
		t.Error("the preview doesn't keep the small picture")
	}
	same(t, "the errors", p.seen().Errors, []string{})
}

func TestColorInAContrastTheme(t *testing.T) {
	p := open(t, screen{width: 1150, height: 950})
	p.do("Emulation.setEmulatedMedia", object{"features": []object{{"name": "forced-colors", "value": "active"}, {"name": "prefers-reduced-motion", "value": "reduce"}}})
	p.click(keyed("place:1"))
	p.forward(time.Second)
	var color, edge string
	p.js(`getComputedStyle(document.querySelector(".bpaint")).backgroundColor`, &color)
	p.js(`getComputedStyle(document.querySelector(".bpaint")).boxShadow`, &edge)
	same(t, "the color of Horn", color, "rgb(255, 154, 61)")
	if edge == "none" {
		t.Error("the color has no edge")
	}
	if *pictures != "" {
		p.picture(t, "button page contrast theme")
	}
}
