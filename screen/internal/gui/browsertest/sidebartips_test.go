// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"strings"
	"testing"
	"time"
)

func init() {
	comparedTests = append(comparedTests, TestWhatEveryRowSays, TestBatteryThatChanges, TestPluginsThatAreOff, TestNamesThatAreCut, TestNameInThePopover, TestPopoverFollowsTheRoomOfTheName, TestStateIsHeardOnce, TestPointerThatDragsOverARow, TestPointerThatLeavesTheWindow, TestExplanationOfTheStatusWords, TestDotsInAContrastTheme)
}

func TestWhatEveryRowSays(t *testing.T) {
	each(t, map[string]struct {
		s    screen
		row  string
		says string
	}{
		"KB7":                         {row: "kb7", says: works},
		"G703":                        {row: "g703", says: "Connected / Battery: 82%"},
		"G703, charging":              {s: screen{setup: batteryOf("82%, charging")}, row: "g703", says: "Connected / Battery: 82%, charging"},
		"G703, battery unknown":       {s: screen{setup: batteryOf("")}, row: "g703", says: "Connected"},
		"G703, not connected":         {s: screen{state: "nothing connected"}, row: "g703", says: "Not connected"},
		"DisplayPad":                  {row: "displaypad", says: works},
		"DisplayPad alone":            {s: screen{state: "without KB7"}, row: "displaypad", says: works},
		"motherboard":                 {row: "motherboard", says: "Connected"},
		"active game profile":         {row: "game:profiles/space-trader.toml"},
		"active default profile":      {s: screen{setup: object{"state": object{"activeGame": object{"device": "kb7", "name": ""}}}}, row: "desktop"},
		"another game profile":        {row: "game:profiles/deep-dive.toml"},
		"default profile, not active": {row: "desktop"},
		"New":                         {row: "new"},
		"Settings":                    {row: "settings"},
		"Updates":                     {row: "updates", says: "Update available: v0.9.1"},
		"Updates, none":               {s: screen{setup: changes(t, "up to date")}, row: "updates"},
		"Help":                        {row: "help", says: "Opens in your browser"},
	}, func(t *testing.T, c struct {
		s    screen
		row  string
		says string
	}) {
		p := open(t, c.s)
		p.rest(keyed("nav:"+c.row) + " .label")
		p.tip("under the pointer", c.says)
		p.pointAway()
		p.forward(time.Second)
		p.setFocus(keyed("nav:" + c.row))
		p.press("Tab", 0)
		p.press("Tab", withShift)
		p.focus("with the keyboard", "nav:"+c.row)
		p.tip("with the keyboard", c.says)
	})
}

func batteryOf(level string) object {
	return object{"state": object{"devices": []object{{"id": "g703", "battery": level}}}}
}

func TestBatteryThatChanges(t *testing.T) {
	p := open(t, screen{})
	p.visitTab("kb7", "")
	p.rest(keyed("nav:g703"))
	p.js(`document.querySelector("#main h1").kept = true, 0`, nil)
	p.js(`standIn.batteryIs("g703", "81%")`, nil)
	p.forward(0)
	p.tip("after the battery changed", "Connected / Battery: 81%")
	p.js(`standIn.batteryIs("g703", "")`, nil)
	p.forward(0)
	p.tip("once the battery is unknown", "Connected")
	var kept bool
	if p.js(`document.querySelector("#main h1").kept === true`, &kept); !kept {
		t.Error("the page is drawn again for a battery")
	}
}

func TestPluginsThatAreOff(t *testing.T) {
	one, two := offPlugin("sc", "SC Link (unofficial)", "v2"), offPlugin("clock", "Clock", "v2")
	p := open(t, screen{setup: withPlugins(one)})
	p.rest(settingsRow)
	p.tip("with one plugin off", "Plugin turned off: SC Link (unofficial)")
	p.pluginsNow(one, two)
	p.tip("with two plugins off", "Plugins turned off: SC Link (unofficial), Clock")
	p.pluginsNow(thePlugin())
	p.tip("with every plugin on", "")
	same(t, "what a screen reader hears", p.hears(settingsRow), settingsPlain)
}

func (p *page) hoverText(row string) (out string) {
	p.t.Helper()
	p.hover(keyed("nav:"+row) + " .label")
	p.js(`Array.from(document.querySelectorAll('[data-key="nav:`+row+`"], [data-key="nav:`+row+`"] *')).map(function (n) { return n.title || ""; }).join("")`, &out)
	return out
}

func TestNamesThatAreCut(t *testing.T) {
	const long = "A game with a name that is too long for the sidebar"
	games := []object{
		{"id": "profiles/long.toml", "name": long, "program": "", "kb7": nil, "file": ""},
		{"id": "profiles/short.toml", "name": "Short", "program": "", "kb7": nil, "file": ""},
	}
	p := open(t, screen{named: true, state: "running", setup: object{
		"settings": object{"sideWidth": 180, "sideStatusText": true},
		"state":    object{"games": games, "activeGame": object{"device": "kb7", "name": ""}},
	}})
	same(t, "a name that is cut", p.hoverText("game:profiles/long.toml"), long)
	same(t, "a name that fits", p.hoverText("game:profiles/short.toml"), "")
	same(t, "a page", p.hoverText("settings"), "")
	for _, row := range []string{"kb7", "g703", "displaypad", "motherboard", "desktop", "updates", "help"} {
		same(t, "the row "+row+" with a popover", p.hoverText(row), "")
	}
	p.become("nothing connected")
	same(t, "the word beside a name", p.hoverText("kb7"), "")
	p.become("stopped")
	same(t, "a name that is cut and not in its popover", p.hoverText("kb7"), "Keyboard with a touchscreen left")
}

func TestNameInThePopover(t *testing.T) {
	narrow := object{"settings": object{"sideWidth": 180, "sideStatusText": true}}
	base := object{"state": object{
		"devices": []object{{"id": "displaypad", "name": "Base", "renamed": true}},
		"modules": []object{{"id": "displaypad", "name": "Base", "renamed": true}},
	}}
	each(t, map[string]struct {
		s    screen
		row  string
		says string
	}{
		"cut":                        {screen{named: true}, "kb7", "Keyboard with a touchscreen left connected / Game profile: Space Trader"},
		"cut, not connected":         {screen{named: true, state: "away"}, "kb7", "Keyboard with a touchscreen left not connected"},
		"fits beside a word":         {screen{state: "nothing connected", setup: changes(t, "status words")}, "motherboard", "Not connected"},
		"cut beside a word":          {screen{state: "nothing connected", setup: narrow}, "motherboard", "X570 AORUS MASTER not connected"},
		"error":                      {screen{state: "error"}, "kb7", "Error / Opening the sound of this PC failed"},
		"on default settings":        {screen{state: "rest"}, "kb7", "On default settings"},
		"not in use":                 {screen{state: "rest as is"}, "kb7", "Not in use by Commander"},
		"stopped":                    {screen{state: "stopped"}, "kb7", "Stopped"},
		"another program":            {screen{state: "swarm"}, "kb7", "Waiting for Swarm II to close"},
		"another program, whole":     {screen{state: "taken"}, "displaypad", "Base Camp is controlling the DisplayPad. / Close Base Camp to use the DisplayPad in Commander."},
		"named as the other program": {screen{state: "taken", setup: base}, "displaypad", "Base Camp is controlling Base. / Close Base Camp to use Base in Commander."},
		"firmware that is not known": {screen{state: "firmware"}, "motherboard", "Not in use by Commander / The X570 AORUS MASTER is connected, but Commander doesn't support its firmware (version 9.9.9) yet. / Check for a Commander update. / If there's no update, select Help to report the problem."},
	}, func(t *testing.T, c struct {
		s    screen
		row  string
		says string
	}) {
		p := open(t, c.s)
		p.rest(keyed("nav:" + c.row))
		p.tip("under the pointer", c.says)
	})
}

func TestPopoverFollowsTheRoomOfTheName(t *testing.T) {
	const cut = "Keyboard with a touchscreen left connected / Game profile: Space Trader"
	p := open(t, screen{named: true})
	p.setFocus(grip)
	p.rest(kb7Row)
	p.tip("in a narrow sidebar", cut)
	p.press("End", 0)
	p.drawn()
	p.tip("in a wide sidebar", works)
	p.press("Home", 0)
	p.drawn()
	p.tip("in the narrowest sidebar", cut)
	p.js(`standIn.nameIs("kb7", "Board")`, nil)
	p.forward(0)
	p.tip("with a short name", works)
	p.js(`standIn.nameIs("kb7", "Board with a name that is long")`, nil)
	p.forward(0)
	p.tip("with a long name", "Board with a name that is long connected / Game profile: Space Trader")
}

func (p *page) hears(row string) (out string) {
	p.t.Helper()
	p.js(`(function (n) {
		var more = (n.getAttribute("aria-describedby") || "").split(" ").filter(Boolean).map(function (id) { return document.getElementById(id).textContent; });
		return [n.textContent].concat(more).join(" | ");
	}(document.querySelector(`+text(p.t, row)+`)))`, &out)
	return out
}

func TestStateIsHeardOnce(t *testing.T) {
	each(t, map[string]struct{ state, row, want string }{
		"works":            {calm, "kb7", "KB7 connected | Game profile: Space Trader"},
		"works, one line":  {calm, "motherboard", "X570 AORUS MASTER connected"},
		"not connected":    {"away", "kb7", "KB7 not connected"},
		"not responding":   {"not responding", "kb7", "KB7 not responding | Close the menu on the KB7's screen. | If that doesn't help, unplug the KB7 and plug it back in."},
		"another program":  {"taken", "displaypad", "DisplayPad Base Camp is controlling the DisplayPad. | Close Base Camp to use the DisplayPad in Commander."},
		"active profile":   {calm, "game:profiles/space-trader.toml", "Space Trader active"},
		"update available": {calm, "updates", "Updates | Update available: v0.9.1"},
		"help":             {calm, "help", "Help | Opens in your browser"},
	}, func(t *testing.T, c struct{ state, row, want string }) {
		p := open(t, screen{state: c.state})
		row := keyed("nav:" + c.row)
		p.setFocus(row)
		p.press("Tab", 0)
		p.press("Tab", withShift)
		p.focus("on the row", "nav:"+c.row)
		same(t, "what a screen reader hears", p.hears(row), c.want)
		p.press("Tab", withShift)
		if got := p.hears(row); strings.Contains(got, "|") {
			t.Errorf("the row is still described without the focus: %s", got)
		}
	})
}

func TestPointerThatDragsOverARow(t *testing.T) {
	p := open(t, screen{})
	from, to := p.middle("#main h1"), p.middle(kb7Name)
	p.mouse("Moved", from, 0)
	p.mouse("Pressed", from, 1)
	p.mouse("Moved", to, 1)
	p.forward(time.Second)
	p.tip("with the button pressed", "")
	p.mouse("Released", to, 1)
}

func TestPointerThatLeavesTheWindow(t *testing.T) {
	p := open(t, screen{})
	p.rest(kb7Name)
	p.tip("on the row", works)
	p.js(`document.documentElement.dispatchEvent(new MouseEvent("mouseleave")), 0`, nil)
	p.forward(ms(300))
	p.tip("once the pointer left the window", "")
}

func TestExplanationOfTheStatusWords(t *testing.T) {
	const words = "Adds a word next to a device that needs attention or isn't in use. A device that works has only its green dot."
	const mark = `[data-key="about:sideStatusText"]`
	p := open(t, screen{})
	p.visitTab("settings", "Settings:general")
	p.setFocus(keyed("sideStatusText"))
	p.press("Tab", 0)
	p.focus("after the switch", "about:sideStatusText")
	same(t, "the explanation", p.say(".btip"), words)
	var name string
	p.js(`document.querySelector('`+mark+`').getAttribute("aria-label")`, &name)
	same(t, "its name", name, "About this setting")
	p.fromNow()
	p.click(mark)
	p.forward(time.Second)
	same(t, "the saves after a click on the mark", p.asked("saveSettings"), []string{})
	p.click(keyed("sideStatusText"))
	p.forward(time.Second)
	same(t, "the saves after a click on the switch", p.asked("saveSettings"), []string{`saveSettings {"sideStatusText":true}`})
}

func TestDotsInAContrastTheme(t *testing.T) {
	p := open(t, screen{})
	p.do("Emulation.setEmulatedMedia", object{"features": []object{{"name": "forced-colors", "value": "active"}}})
	p.silence()
	for _, dot := range []string{".nav-mark .pip:not(.ring)", ".nav-mark .bar", ".runstate .dot"} {
		var isFilled bool
		p.js(`(function (n) { var s = getComputedStyle(n); return parseFloat(s.borderLeftWidth) * 2 >= n.offsetWidth && s.borderLeftColor === getComputedStyle(document.body).color; }(document.querySelector("`+dot+`")))`, &isFilled)
		same(t, dot+" shows", isFilled, true)
	}
}
