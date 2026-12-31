// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"testing"
	"time"
)

func init() {
	notCompared = append(notCompared, "TestDeviceMouseDrawing", "TestDeviceMouseWithAnUnknownPart", "TestDeviceKeyboardDrawing")
}

const drawMouse = `(function () {
	var el = CommanderCommon.el;
	var kit = CommanderLightParts.create(el);
	var box = el("div", "lstage mpstagecard mbstage");
	var list = el("div", "lpartlist");
	box.appendChild(list);
	document.getElementById("main").replaceChildren(box);
	window.picked = [];
	var items = ["l0", "l1", "l2"].map(function (key) {
		var card = kit.part({ key: key, id: "part-" + key, title: key, sum: [], onPick: function () {} });
		list.appendChild(card);
		return { key: key, node: card };
	});
	var model = CommanderDevicePic.mouse([{ id: "logo" }, { id: "wheel" }, { id: "strip" }]);
	CommanderBoardPic.observe(box, model, {
		wide: true, items: items, selected: window.chosen, pickable: ["l0", "l1", "l2"], label: 200, stage: CommanderMousePic.stage,
		lit: { l0: { color: "#FF9A3D", level: 80 }, l1: { color: "#3DDC84", level: 100 } },
		onPick: function (key) { picked.push(key); }
	}).layout();
}()), 0`

func TestDeviceMouseDrawing(t *testing.T) {
	p := open(t, screen{})
	for i, lamp := range []struct {
		name string
		ring string
		at   string
	}{
		{"the logo", "M100 240h0.01", "[100, 240]"},
		{"the wheel", "M100 45L100 77", "[100, 60]"},
		{"the strip", "", "[100, 317]"},
	} {
		p.js(`window.chosen = "l`+string(rune('0'+i))+`"; `+drawMouse, nil)
		p.drawn()
		var got struct {
			Lit   []string
			Rings []string
			On    int
			Last  float64
		}
		p.js(`({
			lit: Array.from(document.querySelectorAll(".mp-lit .mp-edge")).map(n => n.style.stroke),
			rings: Array.from(document.querySelectorAll(".mp-ring")).map(n => n.getAttribute("d")),
			on: document.querySelectorAll(".mp-line.on").length,
			last: document.querySelector(".mp-ring").getBBox().y
		})`, &got)
		same(t, lamp.name+": the colors that are lit", got.Lit, []string{"rgb(61, 220, 132)", "rgb(255, 154, 61)"})
		same(t, lamp.name+": one line stands out", got.On, 1)
		if len(got.Rings) != 1 || lamp.ring != "" && got.Rings[0] != lamp.ring || lamp.ring == "" && got.Last < 240 {
			t.Errorf("%s: the rings are %q from %v", lamp.name, got.Rings, got.Last)
		}
		var at point
		p.js(`(function (g, at) {
			var where = new DOMPoint(at[0], at[1]).matrixTransform(g.getScreenCTM());
			return { x: where.x, y: where.y };
		}(document.querySelector(".mpic > g"), `+lamp.at+`))`, &at)
		p.mouse("Moved", at, 0)
		p.mouse("Pressed", at, 1)
		p.mouse("Released", at, 1)
		p.forward(time.Second)
		var picked []string
		p.js("picked", &picked)
		same(t, "a click on "+lamp.name, picked, []string{"l" + string(rune('0'+i))})
	}
	var at point
	p.js(`(function (g) { var where = new DOMPoint(100, 290).matrixTransform(g.getScreenCTM()); return { x: where.x, y: where.y }; }(document.querySelector(".mpic > g")))`, &at)
	p.js("window.picked = [], 0", nil)
	p.mouse("Pressed", at, 1)
	p.mouse("Released", at, 1)
	var picked []string
	p.js("picked", &picked)
	same(t, "a click between the logo and the strip", picked, []string{})
}

func TestDeviceMouseWithAnUnknownPart(t *testing.T) {
	p := open(t, screen{})
	var made []bool
	p.js(`[["logo", "wheel", "strip"], ["wheel", "logo"], ["logo", "underglow"], ["constructor", "logo"], ["toString", "wheel"]]
		.map(ids => CommanderDevicePic.mouse(ids.map(id => ({ id: id }))) !== null)`, &made)
	same(t, "a drawing", made, []bool{true, true, false, false, false})
}

func TestDeviceKeyboardDrawing(t *testing.T) {
	p := open(t, screen{})
	type drawing struct {
		Keys          int
		Fill, Opacity string
		Name, Role    string
		Inside        bool
		Wide          float64
	}
	draw := func(look any) drawing {
		var got drawing
		p.js(`(function () {
			var svg = CommanderDevicePic.keyboard(`+text(t, look)+`, "BlackWidow V4");
			document.getElementById("main").replaceChildren(svg);
			var keys = svg.querySelector(".evkeys"), is = keys.getBBox(), view = svg.viewBox.baseVal;
			return {
				keys: keys.children.length, fill: keys.getAttribute("fill"), opacity: keys.getAttribute("opacity"),
				name: svg.getAttribute("aria-label"), role: svg.getAttribute("role"), wide: is.width,
				inside: is.x > view.x && is.y > view.y && is.x + is.width < view.x + view.width && is.y + is.height < view.y + view.height
			};
		}())`, &got)
		return got
	}
	color := draw(object{"effect": "color", "colors": []string{"#FF9A3D"}, "brightness": 50})
	same(t, "one color", color, drawing{Keys: 104, Fill: "#FF9A3D", Opacity: "0.61", Name: "BlackWidow V4", Role: "img", Inside: true, Wide: 671})
	off := draw(object{"effect": "off", "colors": []string{"#FF9A3D"}, "brightness": 50})
	same(t, "off", off, drawing{Keys: 104, Fill: "var(--line)", Opacity: "1", Name: "BlackWidow V4", Role: "img", Inside: true, Wide: 671})
	same(t, "nothing set", draw(nil), off)
}
