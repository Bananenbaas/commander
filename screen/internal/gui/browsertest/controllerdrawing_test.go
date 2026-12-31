// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"
)

func init() {
	notCompared = append(notCompared, "TestControllerDrawingPlaces", "TestControllerDrawingChannels", "TestControllerDrawingLines")
}

func (p *page) drawController(zones []object, chosen string, pickable []string) {
	p.t.Helper()
	p.js(`(function () {
		var el = CommanderCommon.el;
		var kit = CommanderLightParts.create(el);
		var zones = `+text(p.t, zones)+`;
		var stage = el("div", "lstage");
		var box = el("div", "mpstagecard mbstage cpstage");
		var list = el("div", "lpartlist");
		stage.appendChild(box);
		box.appendChild(list);
		document.getElementById("main").replaceChildren(stage);
		window.picked = [];
		var items = zones.map(function (z, i) {
			var sum = z.lit ? kit.lamp({ effect: "color", color: "#FF9A3D" }, "One color", "", "80%") : [kit.words("Off")];
			var card = kit.part({ key: "l" + i, id: "part-l" + i, title: "Channel " + (i + 1), sum: sum, onPick: function () {} });
			list.appendChild(card);
			return { key: "l" + i, node: card };
		});
		var lit = {};
		zones.forEach(function (z, i) { if (z.lit) { lit["l" + i] = { color: "#FF9A3D", level: 80 }; } });
		CommanderBoardPic.observe(box, { zones: zones }, {
			wide: true, items: items, selected: `+text(p.t, chosen)+`, pickable: `+text(p.t, pickable)+`, label: 134, lit: lit,
			stage: CommanderControllerPic.stage,
			onPick: function (key) { picked.push(key); }
		}).layout();
	}()), 0`, nil)
	p.drawn()
}

func channels(n int) (zones []object, keys []string) {
	for i := range n {
		zones, keys = append(zones, object{"lit": i%2 == 0}), append(keys, fmt.Sprintf("l%d", i))
	}
	return zones, keys
}

func TestControllerDrawingPlaces(t *testing.T) {
	p := open(t, screen{width: 1180, height: 900})
	for i, want := range []string{"1", "1 2", "1 2 3", "1 2 3 4", "1 2 3 | 4 5", "1 2 3 | 4 5 6", "1 2 3 4 | 5 6 7", "1 2 3 4 | 5 6 7 8"} {
		n := i + 1
		zones, keys := channels(n)
		p.drawController(zones, "l0", keys)
		var numbers []struct {
			Text string
			X, Y float64
		}
		p.js(`Array.from(document.querySelectorAll(".cp-num")).map(function (n) {
			var r = n.getBoundingClientRect();
			return { text: n.textContent, x: (r.left + r.right) / 2, y: r.top };
		})`, &numbers)
		var columns []string
		for i, one := range numbers {
			switch {
			case i == 0:
				columns = []string{one.Text}
			case one.Y > numbers[i-1].Y && math.Abs(one.X-numbers[i-1].X) < 2:
				columns[len(columns)-1] += " " + one.Text
			case one.X > numbers[i-1].X && math.Abs(one.Y-numbers[0].Y) < 2:
				columns = append(columns, one.Text)
			default:
				t.Errorf("%d channels: the number %s is at %v, %v", n, one.Text, one.X, one.Y)
			}
		}
		same(t, fmt.Sprintf("the numbers of %d channels", n), strings.Join(columns, " | "), want)
	}
}

func TestControllerDrawingChannels(t *testing.T) {
	p := open(t, screen{width: 1180, height: 900})
	zones := []object{{"lit": true}, {}, {"empty": true}, {}}
	p.drawController(zones, "l1", []string{"l0", "l1"})
	var got struct {
		Rings, Open, Pins, Lines, On, Quiet int
		Fill                                []string
	}
	p.js(`({
		rings: document.querySelectorAll(".cp-ring").length, open: document.querySelectorAll(".cp-open").length, pins: document.querySelectorAll(".cp-pin").length,
		lines: document.querySelectorAll(".mp-line").length, on: document.querySelectorAll(".mp-line.on").length,
		quiet: document.querySelectorAll(".cp-num.cp-none").length,
		fill: Array.from(document.querySelectorAll(".cp-light")).map(n => n.style.fill)
	})`, &got)
	if got.Rings != 1 || got.Open != 1 || got.Pins != 4 || got.Lines != 3 || got.On != 1 || got.Quiet != 1 || fmt.Sprint(got.Fill) != "[rgb(255, 154, 61)]" {
		t.Errorf("the drawing is %+v", got)
	}
	p.pluginFact("an open connector has a dashed edge and the others don't", `getComputedStyle(document.querySelector(".cp-open")).strokeDasharray !== "none" &&
		Array.from(document.querySelectorAll(".mb-edge")).length === 3 && Array.from(document.querySelectorAll(".mb-edge")).every(n => getComputedStyle(n).strokeDasharray === "none")`)
	for i, want := range []string{"l0", "l1", "", ""} {
		var at point
		p.js(`(function () { window.picked = []; var r = document.querySelectorAll(".cp-num")[`+fmt.Sprint(i)+`].getBoundingClientRect(); return { x: r.left - 22, y: (r.top + r.bottom) / 2 }; }())`, &at)
		p.mouse("Moved", at, 0)
		p.mouse("Pressed", at, 1)
		p.mouse("Released", at, 1)
		p.forward(time.Second)
		var picked string
		p.js(`picked.join(" ")`, &picked)
		same(t, fmt.Sprintf("a click on channel %d", i+1), picked, want)
	}
}

func TestControllerDrawingLines(t *testing.T) {
	p := open(t, screen{width: 1180, height: 900})
	for n := 1; n <= 8; n++ {
		zones, keys := channels(n)
		p.drawController(zones, "l0", keys)
		var bent []string
		p.js(`Array.from(document.querySelectorAll(".mp-line")).map(n => n.getAttribute("d")).filter(function (d) {
			var is = d.match(/^M\S+ (\S+)H\S+L\S+ (\S+)$/);
			return !is || Math.abs(is[1] - is[2]) > 0.6;
		})`, &bent)
		if len(bent) != 0 {
			t.Errorf("with %d channels these lines aren't straight: %q", n, bent)
		}
		var outside []string
		p.js(`(function () {
			var box = document.querySelector(".mpstage").getBoundingClientRect();
			return Array.from(document.querySelectorAll(".mplabel")).map(n => n.getBoundingClientRect()).filter(r => r.left < box.left || r.right > box.right || r.top < box.top || r.bottom > box.bottom).map(r => [r.left, r.top].join(" "));
		}())`, &outside)
		same(t, fmt.Sprintf("the cards outside the box with %d channels", n), outside, []string{})
	}
}
