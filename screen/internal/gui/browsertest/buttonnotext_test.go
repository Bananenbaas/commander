// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"strings"
	"testing"
	"time"
)

func init() {
	comparedTests = append(comparedTests,
		TestValueWithoutItsText, TestTextOfASavedValueGoesAndComesBack, TestValueWithoutTextAndIcon, TestEveryTextHasTheSwitch, TestSwitchOfTheTextByKeyboard,
		TestSwitchOfTheTextForAScreenReader, TestIconThatChangesWithAValueWithoutItsText, TestIconOfAValueThatIsNotKnown, TestValueWithoutItsTextGoesPlaces,
	)
}

const (
	valueSwitch = `[data-key="pop:as-text"]`
	speedIcon   = "media/symbols/sc-speed.png"
)

func (p *page) textSwitch() string {
	p.t.Helper()
	if !p.visible(valueSwitch) {
		return "no switch"
	}
	return p.say(valueSwitch) + ": " + p.attribute(valueSwitch, "aria-checked")
}

func (p *page) partsOfTheText() []bool {
	p.t.Helper()
	out := []bool{}
	for _, part := range []string{valueName, valueAfter, textSize("large"), fontList, ".bpop-stage.movable"} {
		out = append(out, p.visible(part))
	}
	return out
}

func iconOnly(symbol string) object {
	return with(with(aValue("sc", "speed", "{value}"), "symbol", symbol), "hideTitle", true)
}

func TestValueWithoutItsText(t *testing.T) {
	all, none := []bool{true, true, true, true, true}, []bool{false, false, false, false, false}
	p := onThePad(t, screen{}, nil)
	clicking(at(8), kindPlugin)(p)
	p.valueOf("Flight", "speed")
	clicking(popupNext)(p)
	p.focus("in step 2", "pop:name")
	same(t, "the switch at first", p.textSwitch(), "Show the text: true")
	same(t, "what the text has at first", p.partsOfTheText(), all)
	p.retype(valueName, "Velocity")
	p.retype(valueAfter, "now")
	clicking(textSize("large"))(p)
	p.fromNow()
	clicking(valueSwitch)(p)
	same(t, "the switch", p.textSwitch(), "Show the text: false")
	p.focus("after a click", "pop:as-text")
	same(t, "the text is kept", p.inWork("[b.pluginText, b.hideTitle]"), `["Velocity\n{value} now",true]`)
	same(t, "what the text has", p.partsOfTheText(), none)
	same(t, "the icon and the color stay", []bool{p.visible(icon("none")), p.visible(paint("red"))}, []bool{true, true})
	same(t, "the button", p.inWork(`[b.symbol, b.titleX]`), `["media/symbols/sc-speed.png",null]`)
	if got := p.lastDrawn(); !strings.Contains(got, `"hideTitle":true`) || !strings.Contains(got, `"large":true`) {
		t.Errorf("the preview is drawn as %s", got)
	}
	clicking(popupNext, popupBack)(p)
	p.focus("back in step 2", "pop:icon:sc/speed")
	clicking(valueSwitch)(p)
	same(t, "what the text has again", p.partsOfTheText(), all)
	same(t, "what was typed is there again", []string{p.value(valueName), p.value(valueAfter), p.inWork(`[b.pluginText, b.titleSize]`)}, []string{"Velocity", "now", `["Velocity\n{value} now","large"]`})
	clicking(valueSwitch, popupBack)(p)
	p.valueOf("Flight", "heading")
	same(t, "after another value", p.inWork("[b.pluginText, b.hideTitle, b.symbol]"), `["Velocity\n{value} now",true,"media/symbols/sc-heading.png"]`)
	clicking(popupNext, popupNext)(p)
	same(t, "the foot", p.foot(), "Cancel, Back, Save blue")
	p.fromNow()
	clicking(popupSave)(p)
	p.popupOpen("after Save", false)
	p.savedButton(8, object{"title": "", "plugin": "sc", "pluginValue": "heading", "pluginText": "Velocity\n{value} now", "hideTitle": true, "symbol": "media/symbols/sc-heading.png"})
	same(t, "what it shows", p.lines(firstCard), []string{"Plugin: Heading", "Text: None", "Icon: Heading", "Icon color: Blue"})
}

func TestTextOfASavedValueGoesAndComesBack(t *testing.T) {
	p := onThePad(t, screen{}, with(aValue("sc", "speed", "Speed {value} now"), "symbol", speedIcon))
	same(t, "what it shows with its text", p.lines(firstCard), []string{"Plugin: Speed", "Icon: Speed", "Icon color: Blue", plainFont})
	clicking(at(0), changeShows, lookStep)(p)
	same(t, "the switch of a button from before", p.textSwitch(), "Show the text: true")
	before := p.inWork("b")
	clicking(valueSwitch, valueSwitch)(p)
	same(t, "the button after off and on", p.inWork("b"), before)
	p.fromNow()
	clicking(valueSwitch, popupSave)(p)
	p.savedButton(0, object{"pluginValue": "speed", "pluginText": "Speed {value} now", "hideTitle": true, "symbol": speedIcon})
	same(t, "what it shows without its text", p.lines(firstCard), []string{"Plugin: Speed", "Text: None", "Icon: Speed", "Icon color: Blue"})
	p.wake()
	clicking(at(0), changeShows, lookStep)(p)
	p.focus("in step 2, opened again", "pop:icon:sc/speed")
	same(t, "the switch, opened again", p.textSwitch(), "Show the text: false")
	p.fromNow()
	clicking(valueSwitch, popupSave)(p)
	p.savedButton(0, object{"pluginText": "Speed {value} now", "hideTitle": false})
	same(t, "what it shows with its text again", p.lines(firstCard), []string{"Plugin: Speed", "Icon: Speed", "Icon color: Blue", plainFont})
}

func TestValueWithoutTextAndIcon(t *testing.T) {
	const off, on = "Cancel, Back, Save blue off", "Cancel, Back, Save blue"
	p := onThePad(t, screen{}, nil)
	clicking(at(8), popupNext, popupNext, addable("wait"))(p)
	same(t, "a new button without a text and an icon", p.foot(), off)
	clicking(popupCancel, at(8), kindPlugin)(p)
	p.valueOf("Quantum travel", "quantum_destination")
	clicking(popupNext, valueSwitch, popupNext)(p)
	same(t, "a value without its text and an icon", p.foot(), off)
	clicking(popupBack, icon("mic"), popupNext)(p)
	same(t, "with an icon", p.foot(), on)
	clicking(popupBack, icon("none"), valueSwitch, popupNext)(p)
	same(t, "with its text again", p.foot(), on)

	p = onThePad(t, screen{}, object{"title": "", "symbol": "media/symbols/mic.png"})
	clicking(at(0), changeShows, lookStep, icon("none"))(p)
	same(t, "a button from before without its icon", p.foot(), "Cancel, Save blue")
	p = onThePad(t, screen{}, iconOnly(speedIcon))
	clicking(at(0), changeShows, lookStep, icon("none"))(p)
	same(t, "a value from before without its icon", p.foot(), "Cancel, Save blue off")
}

func TestEveryTextHasTheSwitch(t *testing.T) {
	p := onThePad(t, screen{}, nil)
	clicking(at(8))(p)
	p.write(popupText, "Hello")
	clicking(popupNext)(p)
	same(t, "with a text", p.textSwitch(), "Show the text: true")
	clicking(popupBack)(p)
	p.picks("a.png")
	clicking(kindPicture, popupNext)(p)
	same(t, "with a picture", p.textSwitch(), "no switch")
	p = open(t, screen{setup: withPlugins(thePlugin())})
	clicking(at(0), changeShows, lookStep)(p)
	same(t, "on the KB7", p.textSwitch(), "Show the text: true")
}

func TestSwitchOfTheTextByKeyboard(t *testing.T) {
	p := onThePad(t, screen{}, with(aValue("sc", "speed", "Speed\n{value}"), "symbol", speedIcon))
	clicking(at(0), changeShows, lookStep)(p)
	p.setFocus(valueName)
	p.press("Tab", withShift)
	p.focus("before the text", "pop:frame")
	p.press("Tab", withShift)
	p.focus("before the frame", "pop:as-text")
	is, words := p.side(valueSwitch), p.side(valueSwitch+" > span:last-child")
	near(t, "the end of the switch after its words", is.Right-words.Right, 0)
	p.press(" ", 0)
	same(t, "after Space", p.textSwitch(), "Show the text: false")
	p.press("Enter", 0)
	same(t, "after Enter", p.textSwitch(), "Show the text: true")
	p.press("Enter", 0)
	p.popupOpen("after Enter", true)
	p.focus("after Enter", "pop:as-text")
	p.press("Tab", 0)
	p.press("Tab", 0)
	if now := p.seen().Focus; !strings.HasPrefix(now, "pop:icon:") {
		t.Errorf("the focus after Tab is at %q, want the icons", now)
	}
	p.fromNow()
	p.press("s", withCtrl)
	p.forward(time.Second)
	p.savedButton(0, object{"pluginText": "Speed\n{value}", "hideTitle": true})
}

func TestSwitchOfTheTextForAScreenReader(t *testing.T) {
	p := onThePad(t, screen{}, iconOnly(speedIcon))
	clicking(at(0), changeShows, lookStep)(p)
	var tree struct {
		Nodes []struct {
			Role       struct{ Value string }
			Name       struct{ Value string }
			Properties []struct {
				Name  string
				Value struct{ Value any }
			}
		}
	}
	if err := p.pipe.call(p.session, "Accessibility.getFullAXTree", object{}, &tree); err != nil {
		t.Fatal(err)
	}
	var found []string
	for _, n := range tree.Nodes {
		if n.Role.Value != "switch" {
			continue
		}
		for _, is := range n.Properties {
			if is.Name == "checked" {
				found = append(found, n.Name.Value+" "+text(t, is.Value.Value))
			}
		}
	}
	same(t, "the switches", found, []string{`Show the text "false"`, `Show the frame "true"`})
}

func TestIconThatChangesWithAValueWithoutItsText(t *testing.T) {
	p := onThePad(t, screen{}, iconOnly(speedIcon))
	clicking(at(0), changeShows, lookStep)(p)
	p.forward(2 * time.Second)
	for _, symbol := range []string{"fast", "slow"} {
		p.js(`testAnswers["plugins.values"].values.speed.symbol = "`+symbol+`"`, nil)
		p.fromNow()
		p.forward(time.Second + ms(10))
		same(t, "the preview with the icon "+symbol, p.drawnLarge(), 1)
		if got := p.lastDrawn(); !strings.Contains(got, `"hideTitle":true`) {
			t.Errorf("the preview is drawn as %s", got)
		}
	}
	p.fromNow()
	p.forward(2 * time.Second)
	same(t, "the preview of the same icon", p.drawnLarge(), 0)
}

func TestIconOfAValueThatIsNotKnown(t *testing.T) {
	p := onThePad(t, screen{}, iconOnly(speedIcon))
	clicking(at(0), changeShows, lookStep)(p)
	p.forward(2 * time.Second)
	for _, c := range []struct{ says, now string }{
		{"an empty text", `values.speed = { text: "" }`},
		{"a text", `values.speed = { text: "9 m/s" }`},
		{"no value", `values = {}`},
		{"an icon alone", `values = { speed: { text: "", symbol: "fast" } }`},
	} {
		p.js(`testAnswers["plugins.values"].`+c.now+`, 0`, nil)
		p.fromNow()
		p.forward(time.Second + ms(10))
		same(t, "the preview after "+c.says, p.drawnLarge(), 1)
	}
	p.fromNow()
	p.pluginsBecome(switchedOff(thePlugin()))
	same(t, "the preview when the plugin goes off", p.drawnLarge(), 1)
}

func TestValueWithoutItsTextGoesPlaces(t *testing.T) {
	each(t, map[string]struct {
		do func(*page)
		at []int
	}{
		"dragged":           {func(p *page) { p.dragAndDrop(at(0), at(8), still) }, []int{8}},
		"dragged with Ctrl": {func(p *page) { p.dragWith(withCtrl, at(0), at(8), still) }, []int{0, 8}},
		"with Copy to...":   {clicking(copyButton, goal(8)), []int{0, 8}},
		"with Move to...":   {clicking(moveButton, goal(8)), []int{8}},
		"there and back":    {func(p *page) { p.dragAndDrop(at(0), at(8), still); p.dragAndDrop(at(8), at(7), still) }, []int{7}},
		"changed in between": {func(p *page) {
			p.dragAndDrop(at(0), at(8), still)
			clicking(at(8), changeShows, lookStep, popupCancel)(p)
		}, []int{8}},
		"after the page woke": {func(p *page) { p.dragAndDrop(at(0), at(8), still); p.wake() }, []int{8}},
	}, func(t *testing.T, c struct {
		do func(*page)
		at []int
	}) {
		p := onThePad(t, screen{}, iconOnly(speedIcon))
		clicking(at(0))(p)
		c.do(p)
		p.fromNow()
		clicking(saveButton)(p)
		found := []int{}
		for _, b := range p.sentButtons() {
			if b["plugin"] != "sc" {
				continue
			}
			same(t, "what is saved", []any{b["plugin"], b["pluginValue"], b["hideTitle"], b["symbol"]}, []any{"sc", "speed", true, speedIcon})
			found = append(found, int(b["position"].(float64)))
		}
		same(t, "where it is", found, c.at)
	})
	t.Run("to the KB7", func(t *testing.T) {
		p := onThePad(t, screen{}, iconOnly(speedIcon))
		p.toTheKB7(copyButton)
		same(t, "the line", p.say(placeLost), "The KB7 can't show plugin values, so the button has no text there.")
		clicking(goal(8), saveButton)(p)
		same(t, "the errors", p.seen().Errors, []string{})
	})
}
