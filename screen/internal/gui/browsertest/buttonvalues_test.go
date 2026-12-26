// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

func init() {
	comparedTests = append(comparedTests,
		TestPageFollowsAValue, TestPageKeepsAPictureUntilTheNextOne, TestCallsOfAPageWithTwelveValues, TestPageWithoutAValueAsksNothing, TestPageAsksNothingWhileItIsNotSeen,
		TestPageLeavesTheValuesToThePopup, TestPageAfterAnotherPage, TestPageOfAPluginThatStops, TestPageWhenTheValuesCannotBeRead, TestCardsStayAsTheyAreWhenAValueChanges)
}

const largePicture = ".blarge img"

var twelveValues = []string{
	"speed", "speed_or_time_left_in_quantum", "altitude_above_ground", "altitude_above_sea_level", "vertical_speed", "heading",
	"g_force", "hydrogen_fuel", "quantum_fuel", "boost_fuel", "boost_fuel_low", "quantum_drive_status",
}

func withValues(t *testing.T, s screen, buttons ...object) *page {
	t.Helper()
	s.setup = with(withPlugins(thePlugin(), smallPlugin()), "deviceProfile.displaypad", aProfile("v1", buttons...)["change"])
	p := onThePad(t, s, nil)
	p.forward(2 * time.Second)
	p.fromNow()
	return p
}

func (p *page) valueNow(id, value string) {
	p.t.Helper()
	p.js(`testAnswers["plugins.values"].values.`+id+` = `+value+`, 0`, nil)
}

func (p *page) drawnValues() []string {
	p.t.Helper()
	out := []string{}
	for _, call := range p.asked("renderButton") {
		_, id, _ := strings.Cut(call, `"pluginValue":"`)
		id, _, _ = strings.Cut(id, `"`)
		if strings.Contains(call, `"large":true`) {
			id += " large"
		}
		out = append(out, id)
	}
	return sorted(out)
}

func (p *page) valuesAndPictures() []int {
	p.t.Helper()
	return []int{len(p.askedFor("values")), len(p.asked("renderButton"))}
}

func (p *page) comes(id string) string {
	p.t.Helper()
	var png string
	p.js(`testIcon(`+text(p.t, id)+`, 40)`, &png)
	return png
}

func someValues() []object {
	return []object{
		aButton(0, "", with(aValue("sc", "speed", ""), "symbol", speedIcon)), aButton(1, "", aValue("sc", "heading", "Heading\n{value}")),
		aButton(2, "", aValue("music", "track", "{value}")), aButton(3, "Plain", nil),
	}
}

func TestPageFollowsAValue(t *testing.T) {
	p := withValues(t, screen{}, someValues()...)
	for _, c := range []struct{ id, now string }{
		{"speed", `{ text: "141 m/s", symbol: "fast" }`}, {"speed", `{ text: "9 m/s", symbol: "fast" }`}, {"speed", `{ text: "9 m/s", symbol: "fast", color: "#ff3030" }`},
		{"speed", `{ text: "" }`}, {"heading", `{ text: "12" }`}, {"track", `{ text: "Another" }`}, {"track", `{ text: "", picture: true, drawing: 1 }`}, {"track", `{ text: "", picture: true, drawing: 2 }`},
	} {
		p.valueNow(c.id, c.now)
		p.fromNow()
		p.forward(time.Second + ms(10))
		want := []string{c.id}
		if c.id == "speed" {
			want = append(want, "speed large")
		}
		same(t, "what is drawn after "+c.id+" is "+c.now, p.drawnValues(), want)
	}
	clicking(at(1))(p)
	p.valueNow("heading", `{ text: "13" }`)
	p.fromNow()
	p.forward(time.Second + ms(10))
	same(t, "what is drawn of the chosen button", p.drawnValues(), []string{"heading", "heading large"})
}

func TestPageKeepsAPictureUntilTheNextOne(t *testing.T) {
	small, large, plain := at(0)+" img", largePicture, at(3)+" img"
	p := withValues(t, screen{}, someValues()...)
	before, still := []string{p.attribute(small, "src"), p.attribute(large, "src")}, p.attribute(plain, "src")
	next := []string{p.comes("gear"), p.comes("lock")}
	for _, png := range next {
		p.next("renderButton", object{"wait": true, "change": object{"png": png}})
	}
	p.valueNow("speed", `{ text: "", symbol: "fast" }`)
	p.forward(3 * time.Second)
	same(t, "the pictures before the answer", []string{p.attribute(small, "src"), p.attribute(large, "src")}, before)
	same(t, "both show", []bool{p.visible(small), p.visible(large)}, []bool{true, true})
	same(t, "what is asked while it waits", p.drawnValues(), []string{"speed", "speed large"})
	p.release("renderButton", 2)
	p.forward(ms(10))
	same(t, "both have a new picture", []bool{slices.Contains(next, p.attribute(small, "src")), slices.Contains(next, p.attribute(large, "src"))}, []bool{true, true})
	same(t, "the button without a value", p.attribute(plain, "src"), still)
}

func TestCallsOfAPageWithTwelveValues(t *testing.T) {
	var buttons []object
	for i, id := range twelveValues {
		buttons = append(buttons, aButton(i, "", with(aValue("sc", id, "{value}"), "symbol", speedIcon)))
	}
	p := withValues(t, screen{}, buttons...)
	counted := func(what string, values, small, large int) {
		t.Helper()
		all := len(p.calls()[p.from:])
		got := []int{len(p.askedFor("values")), len(p.asked("renderButton")) - p.drawnLarge(), p.drawnLarge()}
		t.Logf("%s: %d calls, %d for the values, %d small and %d large pictures", what, all, got[0], got[1], got[2])
		same(t, what, append(got, all), []int{values, small, large, values + small + large})
	}
	p.forward(10 * time.Second)
	counted("ten seconds without a change", 10, 0, 0)
	p.fromNow()
	for i := range 10 {
		p.valueNow(twelveValues[i+1], fmt.Sprintf(`{ text: "now %d" }`, i))
		p.forward(time.Second)
	}
	p.forward(ms(10))
	counted("ten seconds with a change each second", 10, 10, 0)
	p.fromNow()
	for i := range 10 {
		p.valueNow("speed", fmt.Sprintf(`{ text: "now %d" }`, i))
		p.forward(time.Second)
	}
	p.forward(ms(10))
	counted("ten seconds with a change of the chosen button each second", 10, 10, 10)
}

func TestPageWithoutAValueAsksNothing(t *testing.T) {
	p := withValues(t, screen{}, aButton(0, "Plain", nil), aButton(1, "Other", nil))
	p.forward(5 * time.Second)
	same(t, "the calls without a value", len(p.calls()[p.from:]), 0)
	p = withValues(t, screen{}, someValues()[:2]...)
	p.forward(3 * time.Second)
	same(t, "the calls with values of one plugin", p.askedFor("values"), []string{`plugins {"values":"sc"}`, `plugins {"values":"sc"}`, `plugins {"values":"sc"}`})
}

func TestPageAsksNothingWhileItIsNotSeen(t *testing.T) {
	p := withValues(t, screen{before: `Object.defineProperty(document, "visibilityState", { get: function () { return window.testHidden ? "hidden" : "visible"; } });`}, someValues()...)
	p.js("window.testHidden = true, 0", nil)
	p.valueNow("speed", `{ text: "1" }`)
	p.forward(5 * time.Second)
	same(t, "the calls while the window is hidden", p.valuesAndPictures(), []int{0, 0})
	p.js("window.testHidden = false, 0", nil)
	p.forward(time.Second + ms(10))
	same(t, "what is drawn once it shows", p.drawnValues(), []string{"speed", "speed large"})
	clicking(keyed("tab:displaypad:screen"))(p)
	p.fromNow()
	p.valueNow("speed", `{ text: "2" }`)
	p.forward(5 * time.Second)
	same(t, "the calls on another tab", p.valuesAndPictures(), []int{0, 0})
	clicking(keyed("tab:displaypad:buttons"))(p)
	p.forward(ms(10))
	same(t, "what is drawn back on the tab", p.drawnValues(), []string{"speed", "speed large"})
}

func TestPageLeavesTheValuesToThePopup(t *testing.T) {
	p := withValues(t, screen{}, someValues()...)
	clicking(at(3), changeShows)(p)
	p.fromNow()
	p.valueNow("heading", `{ text: "9" }`)
	p.forward(5 * time.Second)
	same(t, "the calls with the popup of a button without a value", p.valuesAndPictures(), []int{0, 0})
	clicking(popupCancel)(p)
	p.forward(ms(10))
	same(t, "what is drawn after it", p.drawnValues(), []string{"heading"})
}

func TestPageAfterAnotherPage(t *testing.T) {
	p := withValues(t, screen{}, someValues()...)
	p.visitTab("settings", "")
	p.valueNow("speed", `{ text: "", symbol: "fast" }`)
	p.fromNow()
	p.visitTab("displaypad", "displaypad:buttons")
	p.forward(ms(10))
	same(t, "what is drawn back on the page", p.drawnValues(), []string{"speed", "speed large"})
	p.fromNow()
	p.forward(3 * time.Second)
	same(t, "what is drawn after that", p.drawnValues(), []string{})
}

func TestPageOfAPluginThatStops(t *testing.T) {
	all := []string{"heading", "speed", "speed large"}
	p := withValues(t, screen{}, someValues()...)
	p.pluginsNow(with(thePlugin(), "status", "Stopped"), smallPlugin())
	p.forward(time.Second + ms(10))
	same(t, "what is drawn once it stopped", p.drawnValues(), all)
	p.fromNow()
	p.forward(3 * time.Second)
	same(t, "what is asked while it is stopped", p.valuesAndPictures(), []int{3, 0})
	p.fromNow()
	p.pluginsNow(thePlugin(), smallPlugin())
	p.forward(time.Second + ms(10))
	same(t, "what is drawn once it runs again", p.drawnValues(), all)
}

func TestPageWhenTheValuesCannotBeRead(t *testing.T) {
	p := withValues(t, screen{}, someValues()[:2]...)
	for range 3 {
		p.next("plugins", object{"error": "plugins: The connection is gone."})
	}
	p.forward(3*time.Second + ms(10))
	same(t, "the calls without an answer", p.valuesAndPictures(), []int{3, 0})
	same(t, "the errors", p.seen().Errors, []string{})
	p.valueNow("heading", `{ text: "5" }`)
	p.forward(time.Second)
	same(t, "what is drawn once they can be read", p.drawnValues(), []string{"heading"})
}

func TestCardsStayAsTheyAreWhenAValueChanges(t *testing.T) {
	p := withValues(t, screen{}, someValues()...)
	p.js(`window.testLine = document.querySelector(".bcard .bline"), 0`, nil)
	p.valueNow("speed", `{ text: "7" }`)
	p.forward(time.Second + ms(10))
	same(t, "what is drawn", p.drawnValues(), []string{"speed", "speed large"})
	var is bool
	p.js(`testLine.isConnected`, &is)
	same(t, "the lines of the card are the same ones", is, true)
}
