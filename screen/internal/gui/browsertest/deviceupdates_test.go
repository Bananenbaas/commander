// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"strings"
	"testing"
	"time"
)

func updateText(p *page) string {
	var words string
	p.js(`document.querySelector(".device-update").innerText`, &words)
	return words
}

func TestDeviceUpdateCard(t *testing.T) {
	p := open(t, screen{setup: changes(t, "up to date")})
	p.visitTab("updates", "")
	p.js(`standIn.deviceUpdate({firmware:"1.41",date:"November 26, 2026",changes:["<b>Fixed</b>","New"]})`, nil)
	p.forward(time.Second)
	for _, line := range []string{"Devices", "Turtle Beach KB7, firmware 1.41", "An update for the KB7 is available", "From Turtle Beach, November 26, 2026", "Install it with Swarm II.", "Hide this update"} {
		if !strings.Contains(updateText(p), line) {
			t.Fatal(line, updateText(p))
		}
	}
	var ok bool
	p.js(`document.querySelector(".device-update h2").textContent === "Devices" &&
 document.querySelector(".device-update .update-head button").textContent === "Check now" &&
 document.querySelectorAll(".device-update ul li").length === 2 &&
 document.querySelector(".device-update li").textContent === "<b>Fixed</b>" &&
 !document.querySelector(".device-update li b, .foot-update") &&
 !!document.querySelector('[data-key="nav:updates"] .offer-dot')`, &ok)
	if !ok {
		t.Fatal("list, text, dot or footer")
	}
	row := keyed("nav:updates")
	p.setFocus(row)
	p.press("Tab", 0)
	p.press("Tab", withShift)
	same(t, "update description", p.hears(row), "Updates | Update available: KB7")
	clicking(keyed("hideDeviceUpdate"))(p)
	p.js(`!document.querySelector(".device-offer, [data-key='nav:updates'] .offer-dot")`, &ok)
	if !ok {
		t.Fatal("offer after hiding")
	}
}

func TestDeviceCheckAnswers(t *testing.T) {
	off := open(t, screen{state: "all off"})
	off.visitTab("updates", "")
	same(t, "without a KB7", off.say(".device-update"), "")

	p := open(t, screen{})
	p.visitTab("updates", "")
	p.next("checkDeviceUpdate", object{"wait": true})
	clicking(keyed("checkDeviceUpdate"))(p)
	if !strings.Contains(updateText(p), "Checking") {
		t.Fatal(updateText(p))
	}
	p.release("checkDeviceUpdate", 1)
	p.forward(time.Second)
	if !strings.Contains(updateText(p), "There are no new updates for the KB7.") {
		t.Fatal(updateText(p))
	}
	for _, state := range []string{`{firmware:"1.41",checking:true}`, `{firmware:"1.41"}`} {
		p.js("standIn.deviceUpdate("+state+")", nil)
		p.forward(time.Second)
		if !strings.Contains(updateText(p), "There are no new updates for the KB7.") {
			t.Fatal("a late state took the answer away: ", updateText(p))
		}
	}
	p.next("checkDeviceUpdate", object{"error": "offline"})
	clicking(keyed("checkDeviceUpdate"))(p)
	if got := updateText(p); !strings.Contains(got, "Could not check for KB7 updates. Try again later.") || strings.Contains(got, "no new updates") {
		t.Fatal(got)
	}
}

func TestDeviceUpdateAlongsideCommander(t *testing.T) {
	p := open(t, screen{})
	p.visitTab("updates", "")
	p.next("checkDeviceUpdate", object{"change": object{"date": "November 26, 2026", "changes": []string{"One."}}})
	clicking(keyed("checkDeviceUpdate"))(p)
	p.forward(time.Second)
	var ok bool
	p.js(`!!document.querySelector(".foot-update") && !!document.querySelector(".device-offer")`, &ok)
	if !ok {
		t.Fatal("both offers")
	}
	row := keyed("nav:updates")
	p.setFocus(row)
	p.press("Tab", 0)
	p.press("Tab", withShift)
	if got := p.hears(row); !strings.Contains(got, "Update available: KB7") || !strings.Contains(got, "Update available: v0.9.1") {
		t.Fatal(got)
	}
}

func TestDeviceCheckSetting(t *testing.T) {
	p := open(t, screen{})
	p.visitTab("settings", "Settings:general")
	key := keyed("checkDeviceUpdates")
	same(t, "inherited", p.state(key), "true")
	clicking(key)(p)
	same(t, "device setting", p.state(key), "false")
	same(t, "Commander", p.state(keyed("checkUpdates")), "true")
}
