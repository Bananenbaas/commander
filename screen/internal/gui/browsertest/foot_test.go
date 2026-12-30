// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"testing"
	"time"
)

func init() {
	comparedTests = append(comparedTests, TestFootSaysOnlyThatCommanderIsSilent, TestFootWhileCommanderIsSilent, TestFootAtTheStart, TestProfileIsStillHeard)
}

type footPlace struct {
	Nav, Foot, Version, Mark, Line float64
	Live                           string
}

func (p *page) footPlace() footPlace {
	p.t.Helper()
	p.drawn()
	var out footPlace
	p.js(`(function () {
		function at(q) { return document.querySelector(q).getBoundingClientRect(); }
		function middle(r) { return r.top + r.height / 2; }
		var live = document.getElementById("status").parentNode;
		return {
			nav: at("#nav").bottom, foot: at("#foot").top, version: middle(at(".foot-version")), mark: middle(at(".foot-link")),
			line: parseFloat(getComputedStyle(document.getElementById("foot")).borderTopWidth),
			live: live.getAttribute("role") + " " + live.checkVisibility()
		};
	}())`, &out)
	return out
}

func (p *page) footAlone(t *testing.T, when string) {
	t.Helper()
	same(t, "what the foot says "+when, p.seen().Foot, "")
	at := p.footPlace()
	within(t, "the space above the foot "+when, at.Foot-at.Nav, 8, 0.1)
	within(t, "the line above the foot "+when, at.Line, 1, 0.1)
	within(t, "the mark beside the version "+when, at.Mark, at.Version, 1)
	same(t, "the words for a screen reader "+when, at.Live, "status true")
}

func TestFootSaysOnlyThatCommanderIsSilent(t *testing.T) {
	each(t, map[string]struct{ state, heard string }{
		"works":           {calm, goesOn},
		"away":            {"away", "KB7 not connected"},
		"not responding":  {"not responding", "KB7 not responding"},
		"default":         {"rest", "KB7 on default settings"},
		"another program": {"swarm", "Waiting for Swarm II to close"},
		"starting":        {"starting", "Starting"},
		"stopped":         {"stopped", "Stopped"},
		"error":           {"error", "KB7 error"},
		"without KB7":     {"without KB7", "Space Trader"},
		"all off":         {"all off", ""},
	}, func(t *testing.T, c struct{ state, heard string }) {
		for _, update := range []object{nil, changes(t, "up to date")} {
			p := open(t, screen{state: c.state, setup: update})
			p.footAlone(t, "in this state")
			same(t, "what is heard", p.seen().Status, c.heard)
		}
	})
}

func (p *page) silence() {
	p.t.Helper()
	p.visitTab(aGame, "")
	p.next("duplicateGameProfile", object{"wait": true})
	p.next("alive", object{"wait": true})
	clicking(duplicate)(p)
	p.forward(35 * time.Second)
}

func TestFootWhileCommanderIsSilent(t *testing.T) {
	p := open(t, screen{})
	p.footAlone(t, "at first")
	p.silence()
	got := p.seen()
	same(t, "what the foot says", got.Foot, "Commander not responding")
	same(t, "its dot", got.Dot, "dot bad")
	at := p.footPlace()
	within(t, "the line above the version", at.Line, 0, 0.1)
	within(t, "the mark beside the version", at.Mark, at.Version, 1)
	p.become("away")
	p.become(calm)
	p.forward(time.Second)
	p.footAlone(t, "once Commander is back")
}

func TestFootAtTheStart(t *testing.T) {
	for name, c := range byName(map[string]struct {
		plan        object
		foot, heard string
		page        string
	}{
		"late":      {object{"wait": true}, "", "Connecting to Commander", "Connecting to Commander"},
		"no answer": {object{"error": "not connected"}, "Commander not responding", "Commander not responding", "Commander not responding. Not connected."},
	}) {
		t.Run(name, func(t *testing.T) {
			p := open(t, screen{plans: map[string]object{"state": c.plan}})
			got := p.seen()
			same(t, "what the foot says", got.Foot, c.foot)
			same(t, "what is heard", got.Status, c.heard)
			same(t, "what the page says", p.say("#main"), c.page)
		})
	}
}

func TestProfileIsStillHeard(t *testing.T) {
	p := open(t, screen{})
	p.js(`window.testSaid = [], new MutationObserver(function () { testSaid.push(document.getElementById("status").textContent); }).observe(document.getElementById("status").parentNode, { childList: true, characterData: true, subtree: true })`, nil)
	p.become("away")
	p.become("away")
	p.become(calm)
	p.become(calm)
	p.forward(time.Second)
	var said []string
	p.js("testSaid", &said)
	same(t, "what is heard", said, []string{"KB7 not connected", goesOn})
}
