// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

const allProfiles = "This applies to all game profiles."

func (p *page) profileRow() []string {
	p.t.Helper()
	var out []string
	p.js(`(function (tabs) {
		return Array.from(document.querySelectorAll('#main .chip:not(.bpages .chip)')).filter(testPage.shows).map(function (c) {
			var above = !tabs || c.getBoundingClientRect().bottom < tabs.getBoundingClientRect().top;
			return testPage.say(c) + (c.classList.contains("live") ? " now" : "") + (c.getAttribute("aria-pressed") === "true" ? " shown" : "") + (above ? "" : " under the tabs");
		});
	}(document.querySelector('#main [role="tablist"]')))`, &out)
	return out
}

func TestProfileRowOnEveryTab(t *testing.T) {
	rows := map[string]string{
		"kb7":         "1 / Desktop, 2 / Space Trader now shown, 3 / Deep Dive, 4 / +, 5 / +",
		"displaypad":  "Desktop, Space Trader now shown, Deep Dive, Music",
		"g703":        "",
		"motherboard": "",
	}
	p := open(t, screen{})
	for _, at := range window {
		row, isDevice := rows[at.page]
		if !isDevice {
			continue
		}
		for _, tab := range at.tabs {
			p.visitTab(at.page, tab)
			same(t, "the row on "+tab, strings.Join(p.profileRow(), ", "), row)
		}
		delete(rows, at.page)
	}
	same(t, "the devices that were not looked at", len(rows), 0)
}

func longProfiles() object {
	games, onKB7 := []object{}, []object{{"number": 0, "name": "Desktop", "file": "desktop.toml", "buttons": 9, "lit": true}}
	for i, name := range []string{"Space Trader", "The Elder Scrolls Online", "Microsoft Flight Simulator 2024", "Euro Truck Simulator 2", "Deep Dive", "Baldur's Gate 3", "Kingdom Come: Deliverance II", "Music", "Cities: Skylines II", "Counter-Strike 2"} {
		id := fmt.Sprintf("profiles/p%d.toml", i)
		g := object{"id": id, "name": name, "program": fmt.Sprintf("P%d.exe", i), "kb7": nil, "file": id}
		if n := i + 1; n < 5 {
			g["kb7"] = n
			onKB7 = append(onKB7, object{"number": n, "name": name, "file": id, "buttons": 9, "lit": true})
		}
		games = append(games, g)
	}
	return object{"state": object{"games": games, "profiles": onKB7, "kb7": object{"inUse": 5}}}
}

func (p *page) heading() map[string]string {
	p.t.Helper()
	out := map[string]string{}
	p.js(`(function () {
		var out = {};
		var note = function (what, n) {
			var r = n.getBoundingClientRect();
			var s = getComputedStyle(n);
			out[what] = [r.left, r.top, r.width, r.height].map(function (v) { return Math.round(v * 10) / 10; }).join(" ") + ", " + [s.fontFamily, s.fontSize, s.textTransform, s.borderRadius, s.borderTopWidth].join(" ");
		};
		note("the name", document.querySelector("#main h1"));
		note("the line under it", document.querySelector("#main .lead"));
		note("Rename", document.querySelector("#main .rename-row button"));
		note("the tabs", document.querySelector('#main [role="tablist"]'));
		document.querySelectorAll("#main .chip:not(.bpages .chip)").forEach(function (c) { note(testPage.say(c), c); });
		return out;
	}())`, &out)
	return out
}

func TestHeadingStaysInPlaceOnEveryTab(t *testing.T) {
	each(t, map[string]screen{
		"wide":           {width: 1920, height: 1060, setup: longProfiles()},
		"wide, named":    {width: 1920, height: 1060, setup: longProfiles(), named: true},
		"usual":          {width: 1150, height: 950, setup: longProfiles()},
		"small":          {width: 900, height: 600},
		"small and long": {width: 900, height: 600, setup: longProfiles(), named: true},
	}, func(t *testing.T, s screen) {
		p := open(t, s)
		for _, at := range window {
			if at.page != "kb7" && at.page != "displaypad" {
				continue
			}
			p.visitTab(at.page, at.tabs[0])
			first := p.heading()
			for _, tab := range at.tabs[1:] {
				p.visitTab(at.page, tab)
				now := p.heading()
				for what, was := range byName(first) {
					same(t, fmt.Sprintf("%s on %s, as on %s", what, tab, at.tabs[0]), now[what], was)
				}
			}
		}
		p.visitTab("g703", "")
		form := func(what string) string { return what[strings.Index(what, ","):] }
		mouse := form(p.heading()["Rename"])
		p.visitTab("kb7", "buttons")
		same(t, "the form of Rename, as on the mouse's page", form(p.heading()["Rename"]), mouse)
	})
}

func TestFocusAfterANewKB7Profile(t *testing.T) {
	p := open(t, screen{})
	p.visitTab("kb7", "mixer")
	for _, made := range []string{"profile:3", "profile:4"} {
		p.next("newProfile", object{"wait": true})
		clicking(keyed(made))(p)
		p.setFocus(useIt)
		p.press("Enter", 0)
		p.focus("while it is added", "profile:use")
		p.press("Enter", 0)
		p.release("newProfile", 1)
		p.forward(time.Second)
		p.focus("on the profile that was added", made)
	}
	same(t, "the calls", len(p.asked("newProfile")), 2)

	p = open(t, screen{})
	p.visitTab("kb7", "mixer")
	p.next("newProfile", object{"error": "newProfile: the drive is full"})
	clicking(chip(4))(p)
	p.setFocus(useIt)
	p.press("Enter", 0)
	p.forward(time.Second)
	p.focus("after it failed", "profile:use")
	p.next("newProfile", object{"wait": true})
	p.press("Enter", 0)
	p.setFocus(keyed("nav:help"))
	p.release("newProfile", 1)
	p.forward(time.Second)
	p.focus("on what was chosen meanwhile", "nav:help")
}

func TestProfileChosenOnAnotherTab(t *testing.T) {
	p := open(t, screen{})
	p.visitTab("displaypad", "displaypad:screen")
	clicking(`#main [data-key="displaypad:game:profiles/deep-dive.toml"]`)(p)
	same(t, "the tab", p.seen().Tab, "displaypad:screen")
	same(t, "the row", strings.Join(p.profileRow(), ", "), "Desktop, Space Trader now, Deep Dive shown, Music")
	p.fromNow()
	p.click(keyed("tab:displaypad:buttons"))
	p.forward(time.Second)
	same(t, "the row on the buttons", strings.Join(p.profileRow(), ", "), "Desktop, Space Trader now, Deep Dive shown, Music")
}

func TestSettingsForAllGameProfilesSaySo(t *testing.T) {
	p := open(t, screen{})
	for _, c := range []struct {
		page, tab string
		cards     []string
	}{
		{"kb7", "mixer", []string{".mixer-lead"}},
		{"kb7", "screen", []string{"#sc-off-hint"}},
		{"displaypad", "displaypad:screen", []string{"#dp-bright-hint", "#dp-lock-hint"}},
	} {
		p.visitTab(c.page, c.tab)
		for _, card := range c.cards {
			if said := p.say(card); strings.Count(said, allProfiles) != 1 {
				t.Errorf("%s on %s says %q", card, c.tab, said)
			}
		}
	}
	for _, c := range [][2]string{{"kb7", "buttons"}, {"kb7", "lighting"}, {"kb7", "advanced"}, {"displaypad", "displaypad:buttons"}, {"displaypad", "displaypad:advanced"}} {
		p.visitTab(c[0], c[1])
		p.notShown(c[1], allProfiles)
	}
}
