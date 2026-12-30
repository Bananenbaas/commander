// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func init() {
	notCompared = append(notCompared, "TestLightingOnAGameProfilesPage", "TestLightingRowGoesWithTheDevice", "TestLayoutOfTheLightingRow")
}

func lightingRow(uses string) object {
	setup := everestSetup(nil)
	setup["gameProfile"] = object{"lighting": []object{{"id": "everest", "uses": uses}}}
	return setup
}

func (p *page) deviceRowsHere() string {
	p.t.Helper()
	var out []string
	p.js(`Array.from(document.querySelectorAll("#main .gdevices .gdevice")).filter(testPage.shows).map(function (row) {
		return [row.querySelector(".gdevice-name"), row.querySelector(".gdevice-what")].map(function (n) { return n.textContent.trim(); }).join(" ");
	})`, &out)
	return strings.Join(out, " / ")
}

func TestLightingOnAGameProfilesPage(t *testing.T) {
	const music, home = "game:profiles/music.toml", "desktop"
	each(t, map[string]struct{ page, uses, says, about string }{
		"its own":            {music, "own", "Everest Max · Uses this profile's lighting", "The Everest Max shows this profile's lighting when the profile is active."},
		"the default's":      {music, "desktop", "Everest Max · Uses Desktop's lighting", "This profile has no Everest Max lighting, so the Everest Max shows Desktop's."},
		"none yet":           {music, "desktop-none", "Everest Max · Uses Desktop's lighting (none yet)", "This profile has no Everest Max lighting, so the Everest Max shows Desktop's."},
		"on the default one": {home, "own", "Everest Max · Uses this profile's lighting", "The Everest Max shows this profile's lighting when the profile is active."},
		"another word":       {music, "something", "", ""},
	}, func(t *testing.T, c struct{ page, uses, says, about string }) {
		p := open(t, screen{setup: lightingRow(c.uses)})
		p.visitTab(c.page, "")
		rows := p.deviceRowsHere()
		if c.says == "" {
			same(t, "the Everest Max", strings.Contains(rows, "Everest Max"), false)
			return
		}
		if !strings.HasSuffix(rows, " / "+c.says) || strings.Contains(rows, "X570") {
			t.Errorf("the rows %q don't end with %q", rows, c.says)
		}
		mark := keyed("gp:about:everest")
		same(t, "the name of the question mark", p.attribute(mark, "aria-label"), "About Everest Max")
		p.setFocus(mark)
		p.forward(time.Second)
		same(t, "the explanation", p.say(".btip"), c.about)
	})
}

func TestLightingRowGoesWithTheDevice(t *testing.T) {
	setup := lightingRow("desktop")
	setup["state"].(object)["desktop"] = object{"name": "Home"}
	p := open(t, screen{setup: setup})
	p.visitTab("game:profiles/music.toml", "")
	const row = " / Everest Max · Uses Home's lighting"
	if rows := p.deviceRowsHere(); !strings.HasSuffix(rows, row) {
		t.Fatalf("the rows %q", rows)
	}
	p.away("everest")
	if rows := p.deviceRowsHere(); !strings.HasSuffix(rows, row) {
		t.Errorf("the rows while it isn't connected: %q", rows)
	}
	p.js(`standIn.nameIs("everest", "My board")`, nil)
	p.forward(time.Second)
	if rows := p.deviceRowsHere(); !strings.HasSuffix(rows, " / My board · Uses Home's lighting") {
		t.Errorf("the rows after a rename: %q", rows)
	}
	p.setFocus(keyed("gp:about:everest"))
	p.forward(time.Second)
	same(t, "the explanation after a rename", p.say(".btip"), "This profile has no My board lighting, so My board shows Home's.")
	p.js(`standIn.emit("state", Object.assign(standIn.state(), { devices: standIn.state().devices.filter(function (d) { return d.id !== "everest"; }) }))`, nil)
	p.forward(time.Second)
	if rows := p.deviceRowsHere(); strings.Contains(rows, "lighting") {
		t.Errorf("the rows while it isn't listed: %q", rows)
	}
}

func TestLayoutOfTheLightingRow(t *testing.T) {
	cases := map[string]screen{}
	for _, theme := range themes {
		for _, width := range []int{180, 480} {
			for _, name := range []string{"Everest Max", "A keyboard with a long long name"} {
				setup := lightingRow("desktop-none")
				setup["settings"] = object{"sideWidth": width}
				state := setup["state"].(object)
				for _, list := range []string{"devices", "modules"} {
					state[list].([]object)[0]["name"], state[list].([]object)[0]["renamed"] = name, name != "Everest Max"
				}
				state["desktop"] = object{"name": map[bool]string{true: "Desktop", false: "Everything I do at my desk"}[name == "Everest Max"]}
				cases[fmt.Sprintf("%s %d %s", theme, width, name)] = screen{theme: theme, width: 1100, height: 900, setup: setup}
			}
		}
	}
	each(t, cases, func(t *testing.T, s screen) {
		p := open(t, s)
		p.visitTab("game:profiles/music.toml", "")
		p.layout(t, t.Name())
		p.noFaintColors(s.theme)
		p.hover(keyed("gp:about:everest"))
		p.layout(t, t.Name()+" explained")
	})
}
