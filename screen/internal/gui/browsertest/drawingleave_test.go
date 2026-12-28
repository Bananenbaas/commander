// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import "testing"

func init() {
	comparedTests = append(comparedTests, TestFocusWhileFusionTakesTheBoard, TestDrawingsOnReturn)
}

func TestFocusWhileFusionTakesTheBoard(t *testing.T) {
	each(t, map[string]string{
		"card":       "motherboard:zone:pcie",
		"brightness": "motherboard:brightness",
	}, func(t *testing.T, key string) {
		p := boardPage(t, screen{})
		p.setFocus(keyed(key))
		p.focus("before the state changes", key)
		p.become("taken")
		p.focus("while RGB Fusion controls the lights", "tab:motherboard:lighting")
		p.become(calm)
		p.focus("after RGB Fusion closes", "tab:motherboard:lighting")
	})
}

const watchPictures = `(function () {
	var active = new Map();
	var wide;
	var proto = ResizeObserver.prototype;
	var observe = proto.observe, disconnect = proto.disconnect;
	proto.observe = function (node) {
		if (node.parentElement && node.parentElement.matches(".mbstage") && !node.matches(".mpstage")) {
			wide = !!node.parentElement.querySelector(".mpstage");
		}
		if (node.matches(".mpstage") || node.parentElement && node.parentElement.matches(".mbstage")) {
			active.set(this, node);
		}
		return observe.apply(this, arguments);
	};
	proto.disconnect = function () {
		active.delete(this);
		return disconnect.call(this);
	};
	window.pictureCount = function () { return active.size; };
	window.startedWide = function () { return wide; };
}());`

func TestDrawingsOnReturn(t *testing.T) {
	type drawingPage struct {
		device, tab string
		count       int
	}
	each(t, map[string]drawingPage{
		"board":        {"motherboard", "", 2},
		"narrow board": {"motherboard", "", 1},
		"mouse":        {"g703", "g703:buttons", 1},
	}, func(t *testing.T, c drawingPage) {
		s := screen{before: watchPictures}
		if c.device == "motherboard" && c.count == 1 {
			s.width, s.height = 900, 600
			s.setup = object{"settings": object{"sideWidth": 480}}
		}
		p := open(t, s)
		check := func(when string, count int) {
			t.Helper()
			var n int
			p.js("pictureCount()", &n)
			same(t, "observed elements "+when, n, count)
		}
		p.visitTab(c.device, c.tab)
		p.drawn()
		check("on the page", c.count)
		if c.device == "motherboard" {
			p.click(keyed("motherboard:zone:pcie"))
			p.drawn()
		}
		for range 2 {
			p.visitTab("kb7", "buttons")
			check("after leaving", 0)
			p.visitTab(c.device, "")
			p.drawn()
			check("on return", c.count)
			same(t, "the drawing", p.visible("#main .mpstage .mpic"), c.count == 2 || c.device == "g703")
			if c.device == "motherboard" {
				var wide bool
				p.js("startedWide()", &wide)
				same(t, "the width on the first draw", wide, c.count == 2)
				same(t, "the selected card", p.state(keyed("motherboard:zone:pcie")), "true")
			}
		}
	})
}
