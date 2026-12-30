// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func init() {
	notCompared = append(notCompared,
		"TestOnlyConnectedDevicesInTheSidebar", "TestDevicesThatNeedAttentionStay", "TestSwitchForDevicesThatAreNotConnected", "TestOpenPageOfADeviceThatGoesAway",
		"TestFocusOnARowThatGoes", "TestMenuOfARowThatGoes", "TestOrderWithDevicesThatDoNotShow", "TestPageTheWindowOpensOn", "TestOtherListsKeepEveryDevice",
		"TestDevicesFoundAtTheStart", "TestLoopThatStartsAgain", "TestLayoutOfTheSidebarSwitch", "TestSwitchInAContrastTheme", "TestDeviceThatFails")
}

const (
	awaySwitch  = "showDisconnected"
	noneYet     = "No devices connected yet. Devices show up here when you connect them."
	aboutAway   = "Turn this off to see only connected devices in the sidebar. A device comes back there as soon as you connect it."
	settingsKey = "nav:settings"
)

func onlyConnected(more ...object) object {
	setup := everestSetup(nil)
	for _, change := range more {
		for name, value := range change {
			setup[name] = value
		}
	}
	setup["settings"] = with(setup["settings"], awaySwitch, false)
	return setup
}

func (p *page) devicesNow(when, want string) {
	p.t.Helper()
	same(p.t, "the devices "+when, p.rowsOf("Devices"), want)
}

func (p *page) away(ids ...string) {
	p.t.Helper()
	p.js(`(function (ids) {
		var s = standIn.state();
		s.devices.forEach(function (d) { d.connected = ids.indexOf(d.id) < 0; });
		if (ids.indexOf("kb7") >= 0) { s.keyboard.connected = false; s.keyboard.waiting = "keyboard"; s.status = "KB7 not connected"; }
		standIn.emit("state", s);
	}(`+text(p.t, append([]string{}, ids...))+`))`, nil)
	p.forward(0)
}

func (p *page) noneLine() string {
	p.t.Helper()
	return p.say("#nav > .nav-note")
}

func TestOnlyConnectedDevicesInTheSidebar(t *testing.T) {
	p := rowsPage(t, screen{setup: onlyConnected()})
	p.visitTab("updates", "")
	p.devicesNow("while each is connected", deviceRows)
	p.away("g703")
	p.devicesNow("without the G703", "KB7, DisplayPad, X570 AORUS MASTER, Everest Max")
	p.away("kb7", "everest")
	p.devicesNow("without the KB7 and the Everest Max", "G703, DisplayPad, X570 AORUS MASTER")
	same(t, "the line under Devices", p.noneLine(), "")
	p.away("kb7", "g703", "displaypad", "motherboard", "everest")
	p.devicesNow("without any", "")
	same(t, "the line under Devices without any", p.noneLine(), noneYet)
	p.away("kb7", "g703", "motherboard", "everest")
	p.devicesNow("with one", "DisplayPad")
	same(t, "a grip on the only one", p.visible(keyed("nav:displaypad")+" .lgrip"), false)
	p.away()
	p.devicesNow("once each is back", deviceRows)
	same(t, "the page", p.seen().Page, "updates")
}

func TestDevicesThatNeedAttentionStay(t *testing.T) {
	const rest = "G703, DisplayPad, X570 AORUS MASTER, Everest Max"
	each(t, map[string]struct{ state, want string }{
		"not connected":           {"away", rest},
		"not saved, away":         {"not saved, away", rest},
		"nothing connected":       {"nothing connected", "Everest Max"},
		"firmware":                {"firmware", deviceRows},
		"a part missing":          {"incomplete", deviceRows},
		"another program":         {"taken", deviceRows},
		"Swarm II":                {"swarm", deviceRows},
		"not responding":          {"not responding", deviceRows},
		"unplug":                  {"unplug", deviceRows},
		"error":                   {"error", deviceRows},
		"folder that isn't read":  {"folder", deviceRows},
		"on default settings":     {"rest", deviceRows},
		"on factory settings":     {"rest factory", deviceRows},
		"not in use by Commander": {"rest as is", deviceRows},
		"stopped":                 {"stopped", deviceRows},
		"starting":                {"starting", deviceRows},
		"sending":                 {"sending 7", deviceRows},
	}, func(t *testing.T, c struct{ state, want string }) {
		p := rowsPage(t, screen{setup: onlyConnected()})
		p.visitTab("updates", "")
		p.become(c.state)
		p.devicesNow("in the state "+c.state, c.want)
	})
	each(t, map[string]struct {
		change object
		row    string
	}{
		"Everest Max, not responding": {object{"connected": false, "unanswered": true}, "alert: Everest Max not responding"},
		"Everest Max, held":           {object{"connected": false, "held": true}, "alert: Base Camp is controlling the Everest Max. / Close Base Camp to use the Everest Max in Commander."},
		"Everest Max, firmware":       {object{"connected": false, "refused": []string{"The Everest Max is connected, but Commander doesn't support its firmware yet."}}, "alert: Everest Max not in use by Commander / The Everest Max is connected, but Commander doesn't support its firmware yet."},
		"Everest Max, not connected":  {object{"connected": false}, ""},
	}, func(t *testing.T, c struct {
		change object
		row    string
	}) {
		p := rowsPage(t, screen{setup: onlyConnected(everestSetup(c.change))})
		same(t, "the mark", p.seen().Marks["everest"], c.row)
		want := deviceRows
		if c.row == "" {
			want = strings.TrimSuffix(deviceRows, ", Everest Max")
		}
		p.devicesNow("with that Everest Max", want)
	})
}

func TestSwitchForDevicesThatAreNotConnected(t *testing.T) {
	setup := everestSetup(object{"connected": false})
	p := rowsPage(t, screen{setup: setup})
	p.visitTab("settings", "Settings:devices")
	same(t, "the sections", p.namesShown("#main h2"), "Devices, Sidebar")
	same(t, "the switch", p.say("#main .section:nth-of-type(2) .toggle"), "Show devices that aren't connected")
	same(t, "the switch at first", p.state(keyed(awaySwitch)), "true")
	p.hover(keyed("about:" + awaySwitch))
	same(t, "the explanation", p.say(".btip"), aboutAway)
	p.pointAway()
	p.forward(time.Second)
	p.devicesNow("at first", deviceRows)
	p.next("saveSettings", object{"wait": true})
	p.click(keyed(awaySwitch))
	p.forward(time.Second)
	p.devicesNow("during the save", deviceRows)
	p.release("saveSettings", 1)
	p.forward(0)
	same(t, "the switch after the save", p.state(keyed(awaySwitch)), "false")
	p.devicesNow("after the save", "KB7, G703, DisplayPad, X570 AORUS MASTER")
	p.focus("after the save", awaySwitch)
	p.press(" ", 0)
	p.forward(time.Second)
	p.devicesNow("turned on again", deviceRows)
	p.focus("turned on again", awaySwitch)
	same(t, "the saves", p.asked("saveSettings"), []string{`saveSettings {"showDisconnected":false}`, `saveSettings {"showDisconnected":true}`})
	p.next("saveSettings", object{"error": "saveSettings: the drive is full"})
	p.press(" ", 0)
	p.forward(time.Second)
	p.devicesNow("after a save that failed", deviceRows)
	same(t, "the errors", p.seen().Errors, []string{"Could not save. The drive is full."})
}

func TestOpenPageOfADeviceThatGoesAway(t *testing.T) {
	for _, c := range []struct{ id, name, left string }{
		{"g703", "G703", "KB7, DisplayPad, X570 AORUS MASTER, Everest Max"},
		{"kb7", "KB7", "G703, DisplayPad, X570 AORUS MASTER, Everest Max"},
		{"everest", "Everest Max", "KB7, G703, DisplayPad, X570 AORUS MASTER"},
	} {
		t.Run(c.id, func(t *testing.T) {
			p := rowsPage(t, screen{setup: onlyConnected()})
			p.visitTab(c.id, "")
			p.away(c.id)
			p.forward(time.Second)
			p.devicesNow("while its page is open", deviceRows)
			same(t, "the page", p.seen().Page, c.id)
			same(t, "the heading", p.say("#main h1"), c.name)
			p.setFocus(keyed("nav:updates"))
			p.press("Enter", 0)
			p.forward(time.Second)
			p.devicesNow("once another page is open", c.left)
			p.focus("once another page is open", "nav:updates")
			p.away()
			p.devicesNow("once it is back", deviceRows)
		})
	}
}

func TestFocusOnARowThatGoes(t *testing.T) {
	each(t, map[string]struct {
		on, next string
		gone     []string
	}{
		"the first":            {"kb7", "nav:g703", []string{"kb7"}},
		"in the middle":        {"g703", "nav:displaypad", []string{"g703"}},
		"with the next ones":   {"g703", "nav:motherboard", []string{"g703", "displaypad"}},
		"the last":             {"everest", "nav:motherboard", []string{"everest"}},
		"every one":            {"g703", settingsKey, []string{"kb7", "g703", "displaypad", "motherboard", "everest"}},
		"another one":          {"g703", "nav:g703", []string{"displaypad"}},
		"none, but it is away": {"updates", "nav:updates", []string{"g703"}},
	}, func(t *testing.T, c struct {
		on, next string
		gone     []string
	}) {
		p := rowsPage(t, screen{setup: onlyConnected()})
		p.visitTab("updates", "")
		p.setFocus(keyed("nav:" + c.on))
		p.away(c.gone...)
		p.focus("after the rows went", c.next)
		p.away()
		p.focus("once they are back", c.next)
		p.devicesNow("once they are back", deviceRows)
	})
}

func TestMenuOfARowThatGoes(t *testing.T) {
	p := rowsPage(t, screen{setup: onlyConnected()})
	p.visitTab("updates", "")
	p.rightClick(keyed("nav:g703"))
	p.forward(time.Second)
	p.away("g703")
	p.forward(time.Second)
	same(t, "the menu", p.visible(spotMenu), false)
	if at := p.seen().Focus; at == "" {
		t.Error("the focus is nowhere")
	}
	same(t, "the calls", p.asked("saveOrder"), []string{})
}

func TestOrderWithDevicesThatDoNotShow(t *testing.T) {
	setup := everestSetup(nil)
	devices := setup["state"].(object)["devices"].([]object)
	setup["state"].(object)["devices"] = append(devices, object{"id": "g703", "connected": false})
	p := rowsPage(t, screen{setup: onlyConnected(setup)})
	p.devicesNow("at first", "KB7, DisplayPad, X570 AORUS MASTER, Everest Max")
	p.setFocus(keyed("nav:displaypad"))
	p.press("ArrowUp", withAlt)
	p.told("after a move", "DisplayPad, 1 of 4")
	p.press("ArrowDown", withAlt)
	p.press("ArrowDown", withAlt)
	p.told("after more moves", "DisplayPad, 3 of 4")
	p.forward(time.Second)
	p.devicesNow("after the moves", "KB7, X570 AORUS MASTER, DisplayPad, Everest Max")
	p.dragRow(keyed("nav:everest"), p.middle(keyed("nav:kb7")), still)
	p.forward(time.Second)
	same(t, "the last save", p.asked("saveOrder")[len(p.asked("saveOrder"))-1], `saveOrder {"list":"devices","ids":["everest","kb7","motherboard","displaypad"]}`)
	p.away()
	p.devicesNow("once the G703 is back", "Everest Max, G703, KB7, X570 AORUS MASTER, DisplayPad")
}

func TestPageTheWindowOpensOn(t *testing.T) {
	each(t, map[string]struct {
		state string
		shown bool
		page  string
		rows  string
	}{
		"KB7 there":                  {calm, false, "kb7", "KB7, G703, DisplayPad, X570 AORUS MASTER"},
		"KB7 away":                   {"away", false, "g703", "G703, DisplayPad, X570 AORUS MASTER"},
		"KB7 away, every row shown":  {"away", true, "kb7", "KB7, G703, DisplayPad, X570 AORUS MASTER"},
		"nothing there":              {"nothing connected", false, "settings", ""},
		"nothing there, rows shown":  {"nothing connected", true, "kb7", "KB7, G703, DisplayPad, X570 AORUS MASTER"},
		"KB7 not in use by its user": {"rest as is", false, "kb7", "KB7, G703, DisplayPad, X570 AORUS MASTER"},
	}, func(t *testing.T, c struct {
		state string
		shown bool
		page  string
		rows  string
	}) {
		p := open(t, screen{state: c.state, setup: object{"settings": object{awaySwitch: c.shown}}})
		same(t, "the page", p.seen().Page, c.page)
		p.devicesNow("at the start", c.rows)
		if c.page == "settings" {
			same(t, "the tab", p.seen().Tab, "Settings:devices")
			same(t, "the line under Devices", p.noneLine(), noneYet)
		}
	})
}

func TestOtherListsKeepEveryDevice(t *testing.T) {
	p := rowsPage(t, screen{setup: onlyConnected()})
	p.visitTab("settings", "Settings:devices")
	p.become("nothing connected")
	p.devicesNow("with nothing but the Everest Max", "Everest Max")
	same(t, "Settings", p.namesShown("#main .device-name"), "KB7, G703, DisplayPad, X570 AORUS MASTER, Everest Max")
	p.visitTab("game:profiles/space-trader.toml", "")
	same(t, "what each device does", p.namesShown("#main .gdevice-name"), "KB7, G703, DisplayPad")
}

func TestDevicesFoundAtTheStart(t *testing.T) {
	setup := onlyConnected(everestSetup(object{"connected": false}))
	state := setup["state"].(object)
	for _, id := range []string{"g703", "displaypad", "motherboard"} {
		state["devices"] = append(state["devices"].([]object), object{"id": id, "connected": false})
	}
	p := rowsPage(t, screen{state: "starting", setup: setup})
	same(t, "the page", p.seen().Page, "settings")
	p.visitTab("updates", "")
	seen := []string{p.rowsOf("Devices")}
	for _, gone := range [][]string{{"kb7", "g703", "displaypad", "motherboard", "everest"}, {"kb7", "g703", "displaypad", "everest"}, {"g703"}} {
		p.become(calm)
		p.away(gone...)
		seen = append(seen, p.rowsOf("Devices"))
	}
	same(t, "the rows as they are found", seen, []string{"", "", "X570 AORUS MASTER", "KB7, DisplayPad, X570 AORUS MASTER, Everest Max"})
}

func TestLoopThatStartsAgain(t *testing.T) {
	each(t, map[string]struct{ before, want string }{
		"KB7 connected": {calm, "KB7, G703, DisplayPad, X570 AORUS MASTER"}, "KB7 away": {"away", "G703, DisplayPad, X570 AORUS MASTER"},
	}, func(t *testing.T, c struct{ before, want string }) {
		p := open(t, screen{state: c.before, setup: object{"settings": object{awaySwitch: false}}})
		p.visitTab("updates", "")
		p.devicesNow("before", c.want)
		p.become("starting")
		p.devicesNow("while it starts", c.want)
		p.become(c.before)
		p.devicesNow("after it", c.want)
	})
}

func TestLayoutOfTheSidebarSwitch(t *testing.T) {
	cases := map[string]screen{}
	for _, theme := range themes {
		for _, width := range []int{180, 232, 480} {
			for _, named := range []bool{false, true} {
				setup := onlyConnected()
				setup["settings"] = object{"sideWidth": width, awaySwitch: false}
				cases[fmt.Sprintf("%s %d %v", theme, width, named)] = screen{theme: theme, width: map[int]int{180: 900, 232: 1150, 480: 1440}[width], height: 900, named: named, setup: setup}
			}
		}
	}
	each(t, cases, func(t *testing.T, s screen) {
		p := rowsPage(t, s)
		p.visitTab("settings", "Settings:devices")
		look := func(when string) {
			p.pointAway()
			p.forward(time.Second)
			p.layout(t, t.Name()+" "+when)
			p.noFaintColors(s.theme)
		}
		look("off")
		p.hover(keyed("about:" + awaySwitch))
		p.layout(t, t.Name()+" explained")
		p.away("kb7", "g703", "displaypad", "motherboard", "everest")
		look("off, nothing connected")
		p.click(keyed(awaySwitch))
		p.forward(time.Second)
		look("on")
	})
}

func TestSwitchInAContrastTheme(t *testing.T) {
	p := rowsPage(t, screen{setup: onlyConnected()})
	p.do("Emulation.setEmulatedMedia", object{"features": []object{{"name": "forced-colors", "value": "active"}, {"name": "prefers-reduced-motion", "value": "reduce"}}})
	p.visitTab("settings", "Settings:devices")
	knob, track := keyed(awaySwitch)+" .knob", keyed(awaySwitch)+" .track"
	look := func() (out struct {
		Knob, Edge float64
		Left       string
	}) {
		p.js(`(function (knob, track) {
			var pen = document.createElement("canvas").getContext("2d", { willReadFrequently: true });
			function over(color, back) { pen.fillStyle = back; pen.fillRect(0, 0, 1, 1); pen.fillStyle = color; pen.fillRect(0, 0, 1, 1); return Array.from(pen.getImageData(0, 0, 1, 1).data).slice(0, 3); }
			function light(c) { return c.reduce(function (sum, v, i) { v /= 255; return sum + [0.2126, 0.7152, 0.0722][i] * (v <= 0.04045 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4)); }, 0); }
			function ratio(a, b) { var x = light(a), y = light(b); return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05); }
			var page = getComputedStyle(document.body).backgroundColor, on = getComputedStyle(track), k = getComputedStyle(knob);
			return { knob: ratio(over(k.backgroundColor, on.backgroundColor), over(on.backgroundColor, page)), edge: ratio(over(on.borderTopColor, page), over(page, page)), left: k.left };
		}(document.querySelector(`+text(t, knob)+`), document.querySelector(`+text(t, track)+`)))`, &out)
		return out
	}
	off := look()
	p.click(keyed(awaySwitch))
	p.forward(time.Second)
	on := look()
	if off.Knob < 3 || on.Knob < 3 || off.Edge < 3 || on.Edge < 3 || off.Left == on.Left {
		t.Errorf("the switch is %+v when off and %+v when on", off, on)
	}
}

func TestDeviceThatFails(t *testing.T) {
	const reason = "The reason is in the log."
	each(t, map[string]struct {
		id, field, mark, notice string
	}{
		"motherboard":            {"motherboard", "failed", "alert: X570 AORUS MASTER error / " + reason, "Commander can't use the X570 AORUS MASTER. / " + reason},
		"motherboard, no answer": {"motherboard", "unanswered", "alert: X570 AORUS MASTER not responding", "The X570 AORUS MASTER isn't responding."},
		"DisplayPad":             {"displaypad", "failed", "alert: DisplayPad error / " + reason, "Commander can't use the DisplayPad. / " + reason},
		"DisplayPad, no answer":  {"displaypad", "unanswered", "alert: DisplayPad not responding", "The DisplayPad isn't responding."},
		"Everest Max":            {"everest", "failed", "alert: Everest Max error / " + reason, "Commander can't use the Everest Max. / " + reason},
		"Everest Max, no answer": {"everest", "unanswered", "alert: Everest Max not responding", "The Everest Max isn't responding."},
		"G703":                   {"g703", "failed", "alert: G703 error / " + reason, "Could not read the G703. Access is denied."},
	}, func(t *testing.T, c struct{ id, field, mark, notice string }) {
		p := rowsPage(t, screen{setup: onlyConnected()})
		p.visitTab(c.id, "")
		if c.id == "g703" {
			p.next("mouse", object{"error": "mouse: access is denied"})
		}
		p.away(c.id)
		away := p.seen().Notices
		p.js(`(function (id, field) {
			var s = standIn.state();
			var d = s.devices.filter(function (d) { return d.id === id; })[0];
			d.connected = false;
			d[field] = true;
			if (s[id]) { s[id].connected = false; }
			standIn.emit("state", s);
		}(`+text(t, c.id)+`, `+text(t, c.field)+`))`, nil)
		p.forward(time.Second)
		same(t, "the mark", p.seen().Marks[c.id], c.mark)
		if c.id == "g703" {
			same(t, "the page of the G703", strings.Join(p.seen().Errors, " / "), c.notice)
		} else {
			same(t, "the notices", p.seen().Notices, []string{c.notice})
		}
		if len(away) == 1 && away[0] == c.notice {
			t.Error("a device that isn't connected has the same notice")
		}
		p.setFocus(keyed("nav:updates"))
		p.press("Enter", 0)
		p.forward(time.Second)
		p.devicesNow("on another page", deviceRows)
		p.pointAway()
		p.rest(keyed("nav:" + c.id))
		p.tip("of the row", map[string]string{"failed": "Error / " + reason, "unanswered": "Not responding"}[c.field])
	})
}
