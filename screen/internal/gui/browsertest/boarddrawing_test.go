// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"strings"
	"testing"
)

const boardStage = "#main .mbstage "

func boardPage(t *testing.T, s screen) *page {
	t.Helper()
	p := open(t, s)
	p.visitTab("motherboard", "")
	p.drawn()
	return p
}

func TestBoardDrawing(t *testing.T) {
	p := boardPage(t, screen{})
	var parts []string
	p.js(boardRows+".map(r => r.keys[0])", &parts)
	same(t, "the cards in reading order", parts, []string{
		"motherboard:zone:io_cover", "motherboard:zone:pcie", "motherboard:zone:d_led", "motherboard:zone:led_c",
	})
	same(t, "the breath", p.namesIn(keyed(parts[0])+" .mprow"), []string{"Breathing", "One breath every 2.6 seconds", "100%"})
	same(t, "the cycle", p.namesIn(keyed(parts[1])+" .mprow"), []string{"Color cycle", "One cycle every 8.4 seconds", "100%"})
	same(t, "one color", p.namesIn(keyed(parts[2])+" .mprow"), []string{"One color", "80%"})
	var hidden bool
	p.js(`document.querySelector(".mbstage .mpic").matches('[aria-hidden=true][focusable=false]') &&
		!document.querySelector(".mbstage .mpic [tabindex]")`, &hidden)
	same(t, "only the cards speak", hidden, true)
	var counts []int
	p.js(`[".mp-line", ".mp-dot", ".mp-ring", ".mp-line.on", ".mp-hit", ".mb-glow", "linearGradient"]
		.map(s => document.querySelectorAll(".mbstage " + s).length)`, &counts)
	same(t, "lines, ends, rings, selected lines, targets, lit areas and cycles", counts, []int{6, 7, 2, 2, 7, 4, 1})
	var colored bool
	p.js(`Array.from(document.querySelectorAll(".mbstage .mb-glow.color path")).filter(n =>
		getComputedStyle(n).fill === getComputedStyle(document.querySelector(".mbstage .lpart.on .ldot")).backgroundColor).length === 2`, &colored)
	same(t, "the color on both connectors", colored, true)
	p.click(`.mbstage [data-part="c1"]`)
	p.drawn()
	var selected string
	p.js(`document.querySelector(".mbstage [aria-pressed=true]").dataset.key`, &selected)
	same(t, "the first connector selects the pair", selected, parts[3])
	p.js(`[".mp-ring", ".mp-line.on", ".mp-dot.on"].map(s => document.querySelectorAll(".mbstage " + s).length)`, &counts)
	same(t, "both connectors and their lines", counts, []int{2, 2, 2})
	p.click(keyed("motherboard:effect:off"))
	same(t, "off", p.say(keyed(parts[3])+" .lpart-sum"), "Off")
	p.drawn()
	var lit int
	p.js(`document.querySelectorAll(".mbstage .mb-glow").length`, &lit)
	same(t, "the dark connectors", lit, 4)
	p.setFocus(keyed(parts[1]))
	p.press("Enter", 0)
	p.focus("the selected card", parts[1])
	p.drawn()
	p.click(`.mbstage [data-part="c2"]`)
	same(t, "the draft at the other connector", p.say(".mbstage .lpart.on .lpart-sum"), "Off")
	same(t, "the change", p.seen().Bar, "You have unsaved changes in Lighting. / Save / Discard")
	p.forward(ms(300))
	p.layout(t, "motherboard off")
}

func TestBoardCardsWithoutTheDrawing(t *testing.T) {
	each(t, map[string]object{
		"another model": {"modules": []object{{"id": "motherboard", "product": "Other"}}},
		"another layout": {"motherboard": object{"zones": []object{
			{"id": "test", "label": "Another part", "effect": "off"},
			{"id": "pcie", "label": "Second part", "effect": "off"},
		}}},
	}, func(t *testing.T, state object) {
		p := boardPage(t, screen{setup: object{"state": state}})
		list := boardZones(t)
		if b, changed := state["motherboard"].(object); changed {
			list = b["zones"].([]object)
		}
		var zones []string
		for _, z := range list {
			zones = append(zones, z["label"].(string))
		}
		same(t, "the names in order", p.namesIn(boardStage+".lpart-title"), zones)
		same(t, "the picture", p.namesIn(boardStage+".mpic"), []string{})
		p.click(boardStage + ".lpartlist > .lpart:last-child .lpart-name")
		same(t, "the chosen part", p.say(".mbstage .on .lpart-title"), zones[len(zones)-1])
	})
}

func TestBoardLightingWhileHeld(t *testing.T) {
	p := boardPage(t, screen{state: "taken"})
	var locked bool
	p.js(`!!document.querySelector(".ltiles button:disabled") && !document.querySelector(".ltiles button:enabled, .mbstage .mp-hit, .mbstage button.lpart-name:enabled")`, &locked)
	same(t, "RGB Fusion controls the lights", locked, true)
	same(t, "changes", p.seen().Bar, "")
}

func checkBoardContrast(t *testing.T, p *page) {
	t.Helper()
	var faults []string
	p.js(`(function () {
		var n = document.querySelector(".mbstage");
		var pen = document.createElement("canvas").getContext("2d");
		function color(value) {
			pen.fillStyle = value;
			pen.fillRect(0, 0, 1, 1);
			return Array.from(pen.getImageData(0, 0, 1, 1).data).slice(0, 3);
		}
		function light(rgb) {
		  return rgb.reduce(function (sum, v, i) {
		    v /= 255;
		    return sum + [0.2126, 0.7152, 0.0722][i] * (v <= 0.04045 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4));
		  }, 0);
		}
		var back = light(color(getComputedStyle(n).backgroundColor));
		var faults = testLayout.contrast().faults.filter(f => /lpart|mpicon|mbstage/.test(f));
		n.querySelectorAll(".mp-line, .mp-ring, .mb-edge, .mb-quiet, .mp-dot").forEach(function (part) {
			var style = getComputedStyle(part);
			var front = light(color(part.matches(".mp-dot") ? style.fill : style.stroke));
			if ((Math.max(front, back) + 0.05) / (Math.min(front, back) + 0.05) < 3) {
				faults.push(part.getAttribute("class"));
			}
		});
		var on = getComputedStyle(n.querySelector(".lpart.on"), "::after").borderTopColor;
		if (getComputedStyle(n.querySelector(".mp-line.on")).stroke !== on) {
			faults.push("selection");
		}
		return faults;
	}())`, &faults)
	same(t, "the text, lines and selection", faults, []string{})
}

func TestBoardBesideItsCards(t *testing.T) {
	for _, theme := range themes {
		t.Run(theme, func(t *testing.T) {
			p := boardPage(t, screen{theme: theme, width: 1150, height: 950})
			p.layout(t, "motherboard drawing "+theme)
			checkBoardContrast(t, p)
			p.js(`standIn.nameIs("motherboard", "My long motherboard name")`, nil)
			p.forward(ms(300))
			p.resize(900, 600)
			p.layout(t, "motherboard drawing small "+theme)
			var beside bool
			p.js(`Array.from(document.querySelectorAll(".mbstage .lpart")).every(function (n) {
				var r = n.getBoundingClientRect(), b = document.querySelector(".mbstage .mp-body").getBoundingClientRect();
				return r.right < b.left || r.left > b.right;
			})`, &beside)
			same(t, "the parts beside the renamed board", beside, true)
		})
	}
}

func TestBoardWithLongNames(t *testing.T) {
	zones := boardZones(t)
	name := strings.Repeat("Long", 18)
	zones[0]["label"] = name
	p := boardPage(t, screen{width: 900, height: 600, setup: object{
		"settings": object{"sideWidth": 480},
		"state":    object{"motherboard": object{"zones": zones}},
	}})
	p.layout(t, "motherboard in little room")
	var fits bool
	p.js(`(function (n) {
		return !document.querySelector(".mbstage .mpic") && n.scrollWidth > n.clientWidth &&
			getComputedStyle(n).textOverflow === "ellipsis" && n.title === n.textContent;
	}(document.querySelector(".mbstage .lpart-title")))`, &fits)
	same(t, "the whole name on hover", fits, true)
	p.resize(1250, 900)
	p.layout(t, "motherboard with a long part name")
}

func TestBoardWithoutMotion(t *testing.T) {
	p := boardPage(t, screen{})
	p.do("Emulation.setEmulatedMedia", object{"features": []object{
		{"name": "prefers-reduced-motion", "value": "reduce"},
	}})
	p.drawn()
	const frame = `[document.querySelector(".mbstage linearGradient").getAttribute("gradientTransform"),
		document.querySelector(".mbstage .mb-glow.breathing").style.opacity]`
	var before, after []string
	p.js(frame, &before)
	p.drawn()
	p.js(frame, &after)
	same(t, "a steady picture", after, before)
	p.do("Emulation.setEmulatedMedia", object{"features": []object{
		{"name": "forced-colors", "value": "active"},
	}})
	p.drawn()
	var lines bool
	p.js(`Array.from(document.querySelectorAll(".mbstage .mp-line, .mbstage .mp-ring, .mbstage .mb-edge")).every(n => getComputedStyle(n).stroke !== "none")`, &lines)
	same(t, "the lines in a contrast theme", lines, true)
	p.setFocus(keyed("motherboard:zone:io_cover"))
	p.press("Tab", 0)
	var ring bool
	p.js(`document.activeElement.matches(".mbstage .lpart-name:focus-visible") && getComputedStyle(document.activeElement).outlineStyle !== "none"`, &ring)
	same(t, "the ring at the keyboard", ring, true)
	p.layout(t, "motherboard in a contrast theme")
}
