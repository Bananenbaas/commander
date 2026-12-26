// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func init() {
	comparedTests = append(comparedTests,
		TestDotAtSettings, TestDotAtSettingsHasTheFormOfTheOneAtUpdates, TestDotAtSettingsPulses, TestDotAtSettingsKeepsStillWithReducedMotion, TestContrastOfTheDotAtSettings,
		TestDotGoesOnceTheLineWasSeen, TestDotOfTwoPlugins, TestDotGoesWhenThePluginIsTurnedOn, TestDotStaysWhenSeenIsNotSaved, TestDotStaysWhileTheWindowIsHidden,
		TestLayoutOfThePluginThatIsOff)
}

const (
	statusChanged = "Off. The plugin's files changed since you turned it on. Turn it on again if you trust the new files."
	statusAsks    = "Off. Commander needs your permission to run this plugin. Turn it on again if you trust it."
	changedSays   = " is off because its files changed. If you trust the new files, turn it on again in Settings, under Plugins."
	asksSays      = " is off because Commander needs your permission to run it. If you trust it, turn it on again in Settings, under Plugins."

	settingsRow   = `[data-key="nav:settings"]`
	settingsPlain = "Settings"
	settingsDot   = "Settings plugin turned off"
	pluginsTab    = `[data-key="tab:Settings:plugins"]`
)

func turnedOff(plugin object, off, unseen string) object {
	status := map[string]string{"changed": statusChanged, "asks": statusAsks}[off]
	out := with(with(with(with(plugin, "on", false), "asked", false), "status", status), "off", off)
	if unseen != "" {
		out["unseen"] = unseen
	}
	return out
}

func offPlugin(id, name, unseen string) object {
	return turnedOff(aPlugin(id, name, []object{}, []object{}), "changed", unseen)
}

func (p *page) row() string {
	p.t.Helper()
	var out struct {
		Dots int
		Said string
	}
	p.js(`(function (n) { return { dots: n.querySelectorAll(".offer-dot").length, said: n.textContent }; }(document.querySelector(`+text(p.t, settingsRow)+`)))`, &out)
	if out.Dots != 0 {
		return fmt.Sprintf("%s, %d dot", out.Said, out.Dots)
	}
	return out.Said
}

func (p *page) atSettings(when string, dot bool) {
	p.t.Helper()
	want := settingsPlain
	if dot {
		want = settingsDot + ", 1 dot"
	}
	same(p.t, "the row Settings "+when, p.row(), want)
}

func (p *page) pluginsNow(plugins ...object) {
	p.t.Helper()
	p.js("standIn.pluginsAre("+text(p.t, plugins)+")", nil)
	p.forward(0)
}

func seenCall(id, files string) string {
	return `pluginSeen {"id":"` + id + `","files":"` + files + `"}`
}

func TestDotAtSettings(t *testing.T) {
	each(t, map[string]struct {
		plugins []object
		want    bool
	}{
		"no plugins":                 {[]object{}, false},
		"every plugin runs":          {[]object{thePlugin(), smallPlugin()}, false},
		"turned off by the user":     {[]object{switchedOff(thePlugin())}, false},
		"stopped":                    {[]object{with(thePlugin(), "status", "Stopped")}, false},
		"its files changed":          {[]object{turnedOff(thePlugin(), "changed", "v2")}, true},
		"it needs a new yes":         {[]object{turnedOff(thePlugin(), "asks", "v1")}, true},
		"seen before the start":      {[]object{turnedOff(thePlugin(), "changed", ""), turnedOff(smallPlugin(), "asks", "")}, false},
		"the first of two was seen":  {[]object{turnedOff(thePlugin(), "changed", ""), turnedOff(smallPlugin(), "changed", "v2")}, true},
		"two that were not seen yet": {[]object{turnedOff(thePlugin(), "changed", "v2"), turnedOff(smallPlugin(), "changed", "v2")}, true},
	}, func(t *testing.T, c struct {
		plugins []object
		want    bool
	}) {
		p := open(t, screen{setup: withPlugins(c.plugins...)})
		p.atSettings("at the start", c.want)
		p.become("away")
		p.atSettings("after another state", c.want)
		p.tip("of the sidebar", "")
	})
}

func (p *page) dotOf(row string) (out struct {
	X, Y, Size float64
	Fill       string
}) {
	p.t.Helper()
	p.js(`(function (row) {
		var n = row.querySelector(".offer-dot"), at = row.getBoundingClientRect(), r = n.getBoundingClientRect();
		return { x: r.left - at.left, y: r.top - at.top, size: r.width, fill: getComputedStyle(n).fill };
	}(document.querySelector(`+text(p.t, keyed("nav:"+row))+`)))`, &out)
	return out
}

func TestDotAtSettingsHasTheFormOfTheOneAtUpdates(t *testing.T) {
	for _, theme := range themes {
		p := open(t, screen{theme: theme, setup: withPlugins(offPlugin("sc", "SC Link (unofficial)", "v2"))})
		other := p.dotOf("updates")
		if other.Size < 5 {
			t.Fatalf("the dot at Updates is %v px", other.Size)
		}
		same(t, "the dot at Settings, "+theme, p.dotOf("settings"), other)
		p.visitTab("updates", "")
		current := p.dotOf("updates")
		p.visitTab("settings", "")
		same(t, "the dot at Settings on its own page, "+theme, p.dotOf("settings"), current)
	}
}

func (p *page) motion(kind string) {
	p.t.Helper()
	p.do("Emulation.setEmulatedMedia", object{"features": []object{{"name": "prefers-reduced-motion", "value": kind}}})
}

func (p *page) pulses() string {
	p.t.Helper()
	var out []string
	p.js(`Array.from(document.querySelectorAll("#nav .offer-dot")).map(function (n) {
		return n.closest(".nav-item").getAttribute("data-key") + ":" + n.getAnimations().map(function (a) {
			var at = a.effect.getTiming();
			return " " + a.animationName + " " + at.iterations + " x " + at.duration + " from " + at.delay;
		}).join("");
	})`, &out)
	return strings.Join(out, ", ")
}

func TestDotAtSettingsPulses(t *testing.T) {
	sc, music := offPlugin("sc", "SC Link (unofficial)", "v2"), offPlugin("music", "Music", "v2")
	p := open(t, screen{setup: withPlugins(thePlugin())})
	p.motion("no-preference")
	same(t, "before it appears", p.pulses(), "nav:updates:")
	p.pluginsNow(sc)
	same(t, "when it appears", p.pulses(), "nav:settings: mark-pulse 3 x 1600 from 0, nav:updates:")
	p.forward(ms(1000))
	p.become("away")
	same(t, "after a redraw", p.pulses(), "nav:settings: mark-pulse 3 x 1600 from -1000, nav:updates:")
	p.pluginsNow(sc, music)
	same(t, "with a second plugin", p.pulses(), "nav:settings: mark-pulse 3 x 1600 from -1000, nav:updates:")
	p.forward(ms(3800))
	p.become(calm)
	same(t, "after three pulses", p.pulses(), "nav:settings:, nav:updates:")
	p.pluginsNow(thePlugin())
	p.pluginsNow(sc)
	same(t, "when it comes back", p.pulses(), "nav:settings: mark-pulse 3 x 1600 from 0, nav:updates:")
}

func TestDotAtSettingsKeepsStillWithReducedMotion(t *testing.T) {
	p := open(t, screen{setup: withPlugins(thePlugin())})
	p.motion("reduce")
	p.pluginsNow(offPlugin("sc", "SC Link (unofficial)", "v2"))
	same(t, "the pulses", p.pulses(), "nav:settings:, nav:updates:")
}

func TestContrastOfTheDotAtSettings(t *testing.T) {
	for _, theme := range themes {
		p := open(t, screen{theme: theme, setup: withPlugins(offPlugin("sc", "SC Link (unofficial)", "v2"))})
		measured := func(when string) {
			t.Helper()
			p.drawn()
			var at struct{ Dot, Row point }
			p.js(`(function (row) {
				var d = row.querySelector(".offer-dot").getBoundingClientRect(), r = row.getBoundingClientRect();
				return { dot: { x: d.left + d.width / 2, y: d.top + d.height / 2 }, row: { x: d.right + 6, y: r.top + 4 } };
			}(document.querySelector(`+text(t, settingsRow)+`)))`, &at)
			a, b := p.luminance(at.Dot), p.luminance(at.Row)
			if is := (max(a, b) + 0.05) / (min(a, b) + 0.05); is < 3 {
				t.Errorf("%s, %s: the dot has a contrast of %.2f, want 3", theme, when, is)
			} else {
				t.Logf("%s, %s: %.2f", theme, when, is)
			}
		}
		stillAndPulsing := func(when string) {
			t.Helper()
			p.motion("reduce")
			measured(when)
			p.motion("no-preference")
			p.js(`document.querySelector("#nav .offer-dot.sign").getAnimations().forEach(function (a) { a.pause(); a.currentTime = 800; }), 0`, nil)
			measured(when + ", halfway a pulse")
		}
		p.pluginsNow(thePlugin())
		p.pluginsNow(offPlugin("sc", "SC Link (unofficial)", "v2"))
		stillAndPulsing("on its row")
		p.hover(settingsRow)
		stillAndPulsing("under the pointer")
		p.pluginsNow(thePlugin())
		p.visitTab("settings", "")
		p.pluginsNow(offPlugin("sc", "SC Link (unofficial)", "v2"))
		p.pointAway()
		stillAndPulsing("on the page shown")
	}
}

func TestDotGoesOnceTheLineWasSeen(t *testing.T) {
	each(t, map[string]string{"its files changed": "changed", "it needs a new yes": "asks"}, func(t *testing.T, off string) {
		p := open(t, screen{setup: withPlugins(smallPlugin(), turnedOff(thePlugin(), off, "v2"))})
		p.visitTab("settings", "")
		p.atSettings("on another tab of Settings", true)
		same(t, "the calls on another tab", p.asked("pluginSeen"), []string{})
		clicking(pluginsTab)(p)
		p.atSettings("once the line was seen", false)
		same(t, "the calls", p.asked("pluginSeen"), []string{seenCall("sc", "v2")})
		p.focus("after that", "tab:Settings:plugins")
		p.visitTab("settings", "")
		p.visitTab("updates", "")
		p.atSettings("on another page", false)
		p.fromNow()
		p.pluginsNow(smallPlugin(), turnedOff(thePlugin(), off, "v3"))
		p.atSettings("when the files changed again", true)
		p.visitTab("settings", "")
		p.atSettings("when that was seen", false)
		same(t, "the calls after that", p.asked("pluginSeen"), []string{seenCall("sc", "v3")})
	})
}

func TestDotOfTwoPlugins(t *testing.T) {
	list := []object{offPlugin("first", "First", "v2")}
	for i := range 8 {
		list = append(list, aPlugin(fmt.Sprint("runs", i), fmt.Sprint("Runs ", i), []object{}, []object{}))
	}
	list = append(list, offPlugin("last", "Last", "v2"))
	p := open(t, screen{width: 900, height: 600, setup: withPlugins(list...)})
	p.visitTab("settings", "Settings:plugins")
	p.atSettings("with the second line out of view", true)
	same(t, "the calls", p.asked("pluginSeen"), []string{seenCall("first", "v2")})
	p.js(`document.getElementById("main").scrollTop = 1e6`, nil)
	p.drawn()
	p.forward(time.Second)
	p.atSettings("with the second line in view", false)
	same(t, "the calls after scrolling", p.asked("pluginSeen"), []string{seenCall("first", "v2"), seenCall("last", "v2")})
}

func TestDotGoesWhenThePluginIsTurnedOn(t *testing.T) {
	p := open(t, screen{setup: withPlugins(offPlugin("sc", "SC Link (unofficial)", "v2"))})
	p.next("pluginSeen", object{"wait": true})
	p.visitTab("settings", "Settings:plugins")
	p.atSettings("before the answer", true)
	clicking(keyed("plugin:sc"), dialogGo)(p)
	p.atSettings("once it is on", false)
	same(t, "the switch", p.state(keyed("plugin:sc")), "true")
	p.release("pluginSeen", 1)
	p.forward(time.Second)
	p.atSettings("after the late answer", false)
	same(t, "the switch after the late answer", p.state(keyed("plugin:sc")), "true")
}

func TestDotStaysWhenSeenIsNotSaved(t *testing.T) {
	p := open(t, screen{setup: withPlugins(offPlugin("sc", "SC Link (unofficial)", "v2"))})
	p.next("pluginSeen", object{"error": "pluginSeen: the drive is full"})
	p.visitTab("settings", "Settings:plugins")
	p.become("away")
	p.become(calm)
	p.atSettings("after a save that failed", true)
	same(t, "the errors", p.seen().Errors, []string{})
	same(t, "the calls", p.asked("pluginSeen"), []string{seenCall("sc", "v2")})
	p.visitTab("updates", "")
	p.visitTab("settings", "")
	p.atSettings("after the next visit", false)
	same(t, "the calls after the next visit", p.asked("pluginSeen"), []string{seenCall("sc", "v2"), seenCall("sc", "v2")})
}

func TestDotStaysWhileTheWindowIsHidden(t *testing.T) {
	p := open(t, screen{
		setup:  withPlugins(offPlugin("sc", "SC Link (unofficial)", "")),
		before: `Object.defineProperty(document, "visibilityState", { get: function () { return window.testHidden ? "hidden" : "visible"; } });`,
	})
	p.visitTab("settings", "Settings:plugins")
	p.js("window.testHidden = true, 0", nil)
	p.pluginsNow(offPlugin("sc", "SC Link (unofficial)", "v2"))
	p.forward(time.Second)
	p.atSettings("while the window is hidden", true)
	same(t, "the calls", p.asked("pluginSeen"), []string{})
	p.js(`window.testHidden = false, document.dispatchEvent(new Event("visibilitychange")), 0`, nil)
	p.forward(time.Second)
	p.atSettings("once the window shows", false)
}

func TestLayoutOfThePluginThatIsOff(t *testing.T) {
	alongside(t)
	for _, theme := range themes {
		for _, size := range []struct{ width, height int }{{1150, 950}, {900, 600}} {
			t.Run(fmt.Sprintf("%s %d", theme, size.width), func(t *testing.T) {
				name := func(what string) string { return fmt.Sprintf("plugin off %s %s %d", what, theme, size.width) }
				for what, update := range byName(map[string]string{"dot alone": "", "both dots": "v0.9.0"}) {
					setup := with(withPlugins(turnedOff(thePlugin(), "changed", "v2"), smallPlugin()), "update", object{"available": update})
					p := open(t, screen{width: size.width, height: size.height, theme: theme, setup: setup})
					p.visitTab("kb7", "")
					p.middle(keyed("nav:updates"))
					p.pointAway()
					p.layout(t, name(what))
				}
				p := open(t, screen{width: size.width, height: size.height, theme: theme, setup: withPlugins(turnedOff(thePlugin(), "changed", "v2"), smallPlugin())})
				p.visitTab("settings", "")
				p.layout(t, name("settings opened"))
				p.next("pluginSeen", object{"wait": true})
				clicking(pluginsTab)(p)
				p.layout(t, name("settings line"))
				for off, says := range byName(map[string]string{"changed": changedSays, "asks": asksSays}) {
					p := onThePad(t, screen{width: size.width, height: size.height, theme: theme, setup: withPlugins(turnedOff(thePlugin(), off, "v2"), smallPlugin())},
						with(aValue("sc", "speed", "Speed\n{value}"), "steps", []object{{"plugin": "sc", "action": "ship_lights_off"}}))
					clicking(at(0), changeDoes)(p)
					same(t, "the note in step 3", p.namesIn(".bsteprow .note"), []string{"SC Link (unofficial)" + says})
					p.layout(t, name("step 3 "+off))
					clicking(popupCancel, at(0), changeShows)(p)
					p.layout(t, name("step 1 "+off))
				}
			})
		}
	}
}
