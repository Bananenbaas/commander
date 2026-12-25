// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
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
			var above = c.getBoundingClientRect().bottom < tabs.getBoundingClientRect().top;
			return testPage.say(c) + (c.classList.contains("live") ? " now" : "") + (c.getAttribute("aria-pressed") === "true" ? " shown" : "") + (above ? "" : " under the tabs");
		});
	}(document.querySelector('#main [role="tablist"]')))`, &out)
	return out
}

func TestProfileRowOnEveryTab(t *testing.T) {
	rows := map[string]string{
		"kb7":         "Desktop, Space Trader now shown, Deep Dive, +",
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
