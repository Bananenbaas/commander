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
		TestDotAtThePluginsTab, TestDotAtThePluginsTabStandsInTheLine, TestDotAtThePluginsTabStandsBeforeTheMark, TestDotStaysWhileThePluginsTabIsOpen, TestDotWhenTheFilesChangeWhileThePluginsTabIsOpen, TestDotAtThePluginsTabPulsesOnce, TestDotAtThePluginsTabGoesWithTheOther, TestContrastOfTheDotAtThePluginsTab,
		TestLayoutOfThePluginThatIsOff, TestLayoutOfTheDotAtThePluginsTab)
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

type dotCase struct {
	plugins []object
	want    bool
}

func dotCases() map[string]dotCase {
	return map[string]dotCase{
		"no plugins":                    {[]object{}, false},
		"every plugin runs":             {[]object{thePlugin(), smallPlugin()}, false},
		"turned off by the user":        {[]object{switchedOff(thePlugin())}, false},
		"stopped":                       {[]object{with(thePlugin(), "status", "Stopped")}, false},
		"named as a part of JavaScript": {[]object{aPlugin("constructor", "One", []object{}, []object{}), aPlugin("toString", "Two", []object{}, []object{})}, false},
		"its files changed":             {[]object{turnedOff(thePlugin(), "changed", "v2")}, true},
		"it needs a new yes":            {[]object{turnedOff(thePlugin(), "asks", "v1")}, true},
		"seen before the start":         {[]object{turnedOff(thePlugin(), "changed", ""), turnedOff(smallPlugin(), "asks", "")}, false},
		"the first of two was seen":     {[]object{turnedOff(thePlugin(), "changed", ""), turnedOff(smallPlugin(), "changed", "v2")}, true},
		"two that were not seen yet":    {[]object{turnedOff(thePlugin(), "changed", "v2"), turnedOff(smallPlugin(), "changed", "v2")}, true},
	}
}

func TestDotAtSettings(t *testing.T) {
	each(t, dotCases(), func(t *testing.T, c dotCase) {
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
	p.js(`(function (still) {
		still.forEach(function (s) { s.disabled = true; });
		var out = Array.from(document.querySelectorAll("#nav .offer-dot, .tab .offer-dot")).map(function (n) {
			return n.closest("[data-key]").getAttribute("data-key") + ":" + n.getAnimations().map(function (a) {
				var at = a.effect.getTiming();
				return " " + a.animationName + " " + at.iterations + " x " + at.duration + " from " + at.delay;
			}).join("");
		});
		still.forEach(function (s) { s.disabled = false; });
		return out;
	}(document.adoptedStyleSheets))`, &out)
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
		p.atSettings("once the line was seen, on its tab", true)
		same(t, "the calls", p.asked("pluginSeen"), []string{seenCall("sc", "v2")})
		p.focus("after that", "tab:Settings:plugins")
		p.visitTab("updates", "")
		p.atSettings("on another page", false)
		p.fromNow()
		p.pluginsNow(smallPlugin(), turnedOff(thePlugin(), off, "v3"))
		p.atSettings("when the files changed again", true)
		p.visitTab("settings", "")
		p.atSettings("when that was seen, on its tab", true)
		same(t, "the calls after that", p.asked("pluginSeen"), []string{seenCall("sc", "v3")})
		p.visitTab("updates", "")
		p.atSettings("after leaving the tab again", false)
	})
}

func TestDotStaysWhileThePluginsTabIsOpen(t *testing.T) {
	each(t, map[string]string{"to another tab": `[data-key="tab:Settings:general"]`, "to another page": keyed("nav:updates")}, func(t *testing.T, away string) {
		p := open(t, screen{setup: withPlugins(offPlugin("sc", "SC Link (unofficial)", "v2"), smallPlugin())})
		p.visitTab("settings", "")
		before := p.tabPlaces()
		p.next("pluginSeen", object{"wait": true})
		clicking(pluginsTab)(p)
		p.release("pluginSeen", 1)
		p.forward(time.Second)
		p.pluginsNow(offPlugin("sc", "SC Link (unofficial)", ""), smallPlugin())
		p.atPluginsTab("once Commander saved it", true)
		p.atSettings("once Commander saved it", true)
		same(t, "the tabs once Commander saved it", p.tabPlaces(), before)
		clicking(away)(p)
		p.atSettings("after leaving", false)
		p.visitTab("settings", "")
		clicking(pluginsTab)(p)
		p.atPluginsTab("when it is opened again", false)
		p.atSettings("when it is opened again", false)
	})
}

func TestDotWhenTheFilesChangeWhileThePluginsTabIsOpen(t *testing.T) {
	p := open(t, screen{setup: withPlugins(offPlugin("sc", "SC Link (unofficial)", "v2"))})
	p.visitTab("settings", "Settings:plugins")
	p.pluginsNow(offPlugin("sc", "SC Link (unofficial)", "v3"))
	p.atPluginsTab("with new files", true)
	p.atSettings("with new files", true)
	p.pluginsNow(offPlugin("sc", "SC Link (unofficial)", ""))
	p.atPluginsTab("once those were saved too", true)
	p.pluginsNow(thePlugin())
	p.atPluginsTab("once it is on", false)
	p.atSettings("once it is on", false)
	p.pluginsNow(offPlugin("sc", "SC Link (unofficial)", ""))
	p.atPluginsTab("turned off again, with nothing new", false)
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
	p.atSettings("with the second line in view", true)
	same(t, "the calls after scrolling", p.asked("pluginSeen"), []string{seenCall("first", "v2"), seenCall("last", "v2")})
	p.visitTab("updates", "")
	p.atSettings("after leaving with both seen", false)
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
	p.atSettings("on the next visit of the tab", true)
	same(t, "the calls after the next visit", p.asked("pluginSeen"), []string{seenCall("sc", "v2"), seenCall("sc", "v2")})
	p.visitTab("updates", "")
	p.atSettings("after leaving once it was saved", false)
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
	p.atSettings("once the window shows", true)
	same(t, "the calls once it shows", p.asked("pluginSeen"), []string{seenCall("sc", "v2")})
	p.visitTab("updates", "")
	p.atSettings("after leaving the tab", false)
}

func (p *page) atPluginsTab(when string, dot bool) {
	p.t.Helper()
	var got string
	p.js(`(function (n) { return n.textContent + ", " + n.querySelectorAll(".offer-dot").length; }(document.querySelector(`+text(p.t, pluginsTab)+`)))`, &got)
	want := "Plugins, 0"
	if dot {
		want = "Plugins plugin turned off, 1"
	}
	same(p.t, "the tab Plugins "+when, got, want)
	var others int
	p.js(`document.querySelectorAll('.tab:not([data-key="tab:Settings:plugins"]) .offer-dot').length`, &others)
	same(p.t, "the dots at other tabs "+when, others, 0)
}

func TestDotAtThePluginsTab(t *testing.T) {
	each(t, dotCases(), func(t *testing.T, c dotCase) {
		p := open(t, screen{setup: withPlugins(c.plugins...)})
		p.visitTab("settings", "")
		p.atPluginsTab("when Settings opens", c.want)
		same(t, "the tab that shows", p.seen().Tab, "Settings:general")
		p.become("away")
		p.atPluginsTab("after another state", c.want)
		p.visitTab("g703", "")
		var dots int
		p.js(`document.querySelectorAll(".tab .offer-dot").length`, &dots)
		same(t, "the dots at the tabs of a device", dots, 0)
	})
}

func (p *page) tabPlaces() (out []struct{ X, Y, Width, Height float64 }) {
	p.t.Helper()
	p.js(`Array.from(document.querySelectorAll(".tab")).map(function (n) {
		var r = n.getBoundingClientRect();
		return { x: r.left, y: r.top, width: r.width, height: r.height };
	})`, &out)
	return out
}

type box struct{ Left, Right, Top, Bottom float64 }

type tabLine struct {
	Name, Dot, Mark, Tab box
	Circle               box
	Middle               float64
}

func (p *page) tabLine() (out tabLine) {
	p.t.Helper()
	p.js(`(function (tab) {
		function box(r) { return { left: r.left, right: r.right, top: r.top, bottom: r.bottom }; }
		function of(s) { var n = tab.querySelector(s); return box(n ? n.getBoundingClientRect() : { left: 0, right: 0, top: 0, bottom: 0 }); }
		var r = document.createRange();
		r.selectNodeContents(tab.firstChild);
		var probe = document.createElement("span"), pen = document.createElement("canvas").getContext("2d");
		probe.style.display = "inline-block";
		tab.appendChild(probe);
		var baseline = probe.getBoundingClientRect().bottom;
		probe.remove();
		pen.font = getComputedStyle(tab).font;
		return { name: box(r.getBoundingClientRect()), dot: of(".tab-dot"), mark: of(".tab-mark"), circle: of(".offer-dot"),
			tab: box(tab.getBoundingClientRect()), middle: baseline - pen.measureText("x").actualBoundingBoxAscent / 2 };
	}(document.querySelector(`+text(p.t, pluginsTab)+`)))`, &out)
	return out
}

func within(t *testing.T, what string, got, want, slack float64) {
	t.Helper()
	if got-want > slack || want-got > slack {
		t.Errorf("%s is %.2f px, want %.2f", what, got, want)
	}
}

func TestDotAtThePluginsTabStandsInTheLine(t *testing.T) {
	for _, size := range []struct{ width, height int }{{1150, 950}, {900, 600}} {
		p := open(t, screen{width: size.width, height: size.height, setup: withPlugins(smallPlugin())})
		p.visitTab("settings", "")
		before := p.tabPlaces()
		p.pluginsNow(offPlugin("sc", "SC Link (unofficial)", "v2"))
		p.atPluginsTab("with a plugin that is off", true)
		at := p.tabLine()
		within(t, "the middle of the dot", (at.Circle.Top+at.Circle.Bottom)/2, at.Middle, 1)
		within(t, "the space after the name", at.Dot.Left-at.Name.Right, 6, 0.1)
		within(t, "the width of the dot's place", at.Dot.Right-at.Dot.Left, 8, 0.1)
		within(t, "the width of the dot", at.Circle.Right-at.Circle.Left, 7.2, 0.1)
		within(t, "the end of the tab", at.Tab.Right, at.Dot.Right, 0.1)
		after := p.tabPlaces()
		plugins := 3
		for i := range before {
			want := before[i]
			if i == plugins {
				want.Width += 14
			}
			if i > plugins {
				want.X += 14
			}
			within(t, fmt.Sprintf("the left of tab %d", i), after[i].X, want.X, 0.1)
			within(t, fmt.Sprintf("the width of tab %d", i), after[i].Width, want.Width, 0.1)
			within(t, fmt.Sprintf("the top of tab %d", i), after[i].Y, want.Y, 0.1)
			within(t, fmt.Sprintf("the height of tab %d", i), after[i].Height, want.Height, 0.1)
		}
	}
}

func TestDotAtThePluginsTabStandsBeforeTheMark(t *testing.T) {
	p := open(t, screen{setup: withPlugins(offPlugin("sc", "SC Link (unofficial)", "v2"))})
	p.next("pluginSeen", object{"wait": true})
	p.next("setPlugin", object{"error": "setPlugin: the drive is full"})
	p.visitTab("settings", "Settings:plugins")
	clicking(keyed("plugin:sc"))(p)
	at := p.tabLine()
	within(t, "the space between the name and the dot", at.Dot.Left-at.Name.Right, 6, 0.1)
	within(t, "the space between the dot and the triangle", at.Mark.Left-at.Dot.Right, 6, 0.1)
	within(t, "the end of the tab", at.Tab.Right, at.Mark.Right, 0.1)
	p.release("pluginSeen", 1)
	p.forward(time.Second)
	clicking(`[data-key="tab:Settings:general"]`)(p)
	alone := p.tabLine()
	within(t, "the dot once the tab was left", alone.Circle.Right-alone.Circle.Left, 0, 0.1)
	within(t, "the space before a triangle without the dot", alone.Mark.Left-alone.Name.Right, 4, 0.1)
}

func TestDotAtThePluginsTabPulsesOnce(t *testing.T) {
	const alone = "nav:settings:, nav:updates:"
	p := open(t, screen{setup: withPlugins(offPlugin("sc", "SC Link (unofficial)", "v2"))})
	p.motion("no-preference")
	p.forward(5 * time.Second)
	p.become("away")
	same(t, "before Settings opens", p.pulses(), alone)
	p.click(settingsRow)
	p.forward(ms(500))
	p.become(calm)
	same(t, "in Settings", p.pulses(), alone+", tab:Settings:plugins: mark-pulse 3 x 1600 from -500")
	p.forward(5 * time.Second)
	p.become("away")
	same(t, "after three pulses", p.pulses(), alone+", tab:Settings:plugins:")
	p.visitTab("updates", "")
	p.visitTab("settings", "")
	same(t, "on the next visit", p.pulses(), alone+", tab:Settings:plugins:")
	p.pluginsNow(thePlugin())
	p.pluginsNow(offPlugin("sc", "SC Link (unofficial)", "v3"))
	same(t, "when it comes back", p.pulses(), "nav:settings: mark-pulse 3 x 1600 from 0, nav:updates:, tab:Settings:plugins: mark-pulse 3 x 1600 from 0")
	p.motion("reduce")
	same(t, "with reduced motion", p.pulses(), alone+", tab:Settings:plugins:")
}

func TestDotAtThePluginsTabGoesWithTheOther(t *testing.T) {
	p := open(t, screen{setup: withPlugins(offPlugin("sc", "SC Link (unofficial)", "v2"))})
	p.next("pluginSeen", object{"wait": true})
	p.visitTab("settings", "Settings:plugins")
	p.atPluginsTab("before the answer", true)
	p.atSettings("before the answer", true)
	p.release("pluginSeen", 1)
	p.forward(time.Second)
	p.atPluginsTab("once the line was seen, on its tab", true)
	p.atSettings("once the line was seen, on its tab", true)
	p.focus("after that", "tab:Settings:plugins")
	clicking(`[data-key="tab:Settings:general"]`)(p)
	p.atPluginsTab("on another tab", false)
	p.atSettings("on another tab", false)
	clicking(pluginsTab)(p)
	p.pluginsNow(offPlugin("sc", "SC Link (unofficial)", ""))
	p.atPluginsTab("while it stays off", false)
	p.next("setPlugin", object{"error": "setPlugin: the drive is full"})
	p.next("pluginSeen", object{"wait": true})
	p.pluginsNow(offPlugin("sc", "SC Link (unofficial)", "v3"))
	clicking(keyed("plugin:sc"))(p)
	var after string
	p.js(`Array.from(document.querySelector(`+text(t, pluginsTab)+`).children).map(function (n) { return n.className.replace("nav-mark ", ""); }).join(", ")`, &after)
	same(t, "the dot stays at the name beside the mark of a problem", after, "tab-dot pulse, alert tab-mark, sr-only, sr-only")
}

func TestContrastOfTheDotAtThePluginsTab(t *testing.T) {
	for _, theme := range themes {
		p := open(t, screen{theme: theme, setup: withPlugins(offPlugin("sc", "SC Link (unofficial)", "v2"))})
		p.visitTab("settings", "")
		for _, when := range []string{"reduce", "no-preference"} {
			p.motion(when)
			p.js(`document.querySelector(".tab .offer-dot").getAnimations().forEach(function (a) { a.pause(); a.currentTime = 800; }), 0`, nil)
			p.drawn()
			var at struct{ Dot, Page point }
			p.js(`(function (n) {
				var d = n.getBoundingClientRect();
				return { dot: { x: d.left + d.width / 2, y: d.top + d.height / 2 }, page: { x: d.right + 6, y: d.top } };
			}(document.querySelector(".tab .offer-dot")))`, &at)
			a, b := p.luminance(at.Dot), p.luminance(at.Page)
			if is := (max(a, b) + 0.05) / (min(a, b) + 0.05); is < 3 {
				t.Errorf("%s, motion %s: %.2f, want 3", theme, when, is)
			} else {
				t.Logf("%s, motion %s: %.2f", theme, when, is)
			}
		}
	}
}

func TestLayoutOfTheDotAtThePluginsTab(t *testing.T) {
	alongside(t)
	for _, theme := range themes {
		for _, size := range []struct{ width, height int }{{1150, 950}, {900, 600}} {
			t.Run(fmt.Sprintf("%s %d", theme, size.width), func(t *testing.T) {
				p := open(t, screen{width: size.width, height: size.height, theme: theme, setup: withPlugins(offPlugin("sc", "SC Link (unofficial)", "v2"), smallPlugin())})
				p.next("pluginSeen", object{"wait": true})
				p.next("setPlugin", object{"error": "setPlugin: the drive is full"})
				p.visitTab("settings", "")
				p.pointAway()
				shown := func(what string) { p.layout(t, fmt.Sprintf("plugins tab %s %s %d", what, theme, size.width)) }
				shown("resting")
				p.hover(pluginsTab)
				shown("hovered")
				p.pointAway()
				p.setFocus(`[data-key="tab:Settings:games"]`)
				p.press("ArrowRight", 0)
				p.forward(time.Second)
				p.focus("after the arrow key", "tab:Settings:plugins")
				shown("selected and focused")
				p.js("document.activeElement.blur(), 0", nil)
				shown("selected")
				clicking(keyed("plugin:sc"))(p)
				p.js("document.activeElement.blur(), 0", nil)
				p.pointAway()
				shown("with the mark of a problem")
			})
		}
	}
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
