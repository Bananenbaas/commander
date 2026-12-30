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
		TestLookOfSeveralButtons, TestSwitchesOfSeveral, TestSeveralKeepTheirText, TestSeveralAreSavedInOneCall, TestMixedGivesEachItsOwn, TestRowsOfSeveral, TestIconSizeOfSeveral,
		TestPicturesStayAsTheyAre, TestSeveralPicturesWithText, TestFontOfSeveral, TestAnyColorForSeveral, TestCancelOfSeveral, TestSeveralChangedOutside, TestSaveOfSeveralFails, TestSeveralWhenTheWindowCloses,
		TestSeveralStayWhenThePageGoes, TestSeveralKeepHowTheyRun, TestValuesOfSeveral, TestPreviewOfSeveral, TestSeveralByKeyboard,
	)
}

const (
	mixedPaint = `[data-key="pop:color:mixed"]`
	mixedInk   = `[data-key="pop:text-color:mixed"]`
	mixedSize  = `[data-key="pop:icon-size:mixed"]`
	mixedText  = `[data-key="pop:size:mixed"]`
	colorCode  = `[data-key="pop:code"]`
	keepsOwn   = "Each button keeps its own text, icon, and steps."
	tenColors  = "Blue, Orange, Green, Red, Purple, Yellow, White, Dark, Any color"
)

func unlike(more ...object) []object {
	return append([]object{
		aButton(0, "Gear", object{"symbol": "media/symbols/lock.png", "color": "#00AAFF"}),
		aButton(1, "Boost", object{"symbol": "media/symbols/rocket.png", "color": "#FF9A3D", "frame": false, "hideTitle": true, "steps": []object{{"keys": []string{"B"}}}}),
		aButton(2, "Discord", object{"color": "#B388FF", "titleX": 0.5, "titleY": 0.5}),
		aButton(6, "Map", object{"color": "#3DDC84"}),
	}, more...)
}

func lookOfSeveral(t *testing.T, c onDevice, buttons []object, places ...int) *page {
	t.Helper()
	p := onSeveral(t, c, screen{}, buttons...)
	selecting(places...)(p)
	clicking(changeShows)(p)
	p.popupOpen("after Change", true)
	p.fromNow()
	return p
}

func (p *page) switches() []string {
	p.t.Helper()
	var out []string
	p.js(`Array.from(document.querySelectorAll(".bflips .toggle")).filter(testPage.shows).map(function (n) { return testPage.say(n) + ": " + n.getAttribute("aria-checked"); })`, &out)
	return out
}

func (p *page) sent(fields ...string) string {
	p.t.Helper()
	var out []string
	for _, b := range p.sentButtons() {
		var values []string
		for _, f := range fields {
			values = append(values, text(p.t, b[f]))
		}
		out = append(out, fmt.Sprintf("%v %s", b["position"], strings.Join(values, " ")))
	}
	return strings.Join(out, "; ")
}

func TestLookOfSeveralButtons(t *testing.T) {
	each(t, bothDevices, func(t *testing.T, c onDevice) {
		p := lookOfSeveral(t, c, unlike(), 0, 1, 2)
		same(t, "the heading", p.steps(), []string{"How these 3 buttons look now"})
		same(t, "the name of the popup", p.label(popup), "How these 3 buttons look")
		same(t, "the switches", p.switches(), []string{"Show text / Mixed: mixed", "Show frame / Mixed: mixed"})
		same(t, "the rows", p.rowsOfTheLook(), "Icon size, Icon color, Text color, Font")
		same(t, "the sizes", p.tilesOf("Icon size"), "Mixed now, Reset size")
		same(t, "Reset size", p.visible(resetSize), false)
		same(t, "the colors", p.tilesOf("Icon color"), "Mixed now, "+tenColors)
		same(t, "the colors of the text", p.tilesOf("Text color"), strings.Replace(tenColors, "White", "White now", 1))
		same(t, "the sizes of the text", p.tilesOf("Font"), "Small, Medium now, Large")
		same(t, "the line at the end", p.say(".bpop-body > .bends"), keepsOwn)
		same(t, "the line in the foot", p.footSays(), "")
		same(t, "the buttons of the popup", p.foot(), "Cancel, Save blue")
		p.focus("at first", "pop:as-text")
		near(t, "the line at the end under the last row", p.side(".bends").Top-p.side(".bstyle").Bottom, 12)
		near(t, "the last row at the end of its rows", p.side(".bstyle").Bottom, p.side(".bfont").Bottom)
	})
}

func TestSwitchesOfSeveral(t *testing.T) {
	each(t, map[string]struct {
		buttons []object
		places  []int
		want    []string
	}{
		"they differ":   {unlike(), []int{0, 1, 2}, []string{"mixed", "true", "false", "mixed", "true"}},
		"all are on":    {unlike(), []int{0, 2, 6}, []string{"true", "false", "true", "false", "true"}},
		"all are off":   {[]object{aButton(0, "Gear", with(unlike()[1], "position", 0)), unlike()[1]}, []int{0, 1}, []string{"false", "true", "false", "true", "false"}},
		"with a switch": {unlike(), []int{0, 1}, []string{"mixed", "true", "false", "mixed", "true"}},
	}, func(t *testing.T, c struct {
		buttons []object
		places  []int
		want    []string
	}) {
		p := lookOfSeveral(t, bothDevices["DisplayPad"], c.buttons, c.places...)
		for _, key := range []string{valueSwitch, frameSwitch} {
			for i, want := range c.want {
				if i > 0 {
					clicking(key)(p)
				}
				same(t, fmt.Sprintf("%s after %d", key, i), p.attribute(key, "aria-checked"), want)
				same(t, fmt.Sprintf("the word at %s after %d", key, i), strings.Contains(p.say(key), "Mixed"), want == "mixed")
			}
		}
	})
}

func TestSeveralKeepTheirText(t *testing.T) {
	const one, two = "Discord keeps its text, because it has nothing else to show.", "2 buttons keep their text, because they have nothing else to show."
	value := aButton(4, "", aValue("sc", "speed", "Speed\n{value}"))
	each(t, map[string]struct {
		places []int
		says   string
		hidden string
	}{
		"none":           {[]int{0, 1}, "", "0 true; 1 true; 2 false; 4 false; 6 false"},
		"one":            {[]int{0, 1, 2}, one, "0 true; 1 true; 2 false; 4 false; 6 false"},
		"two":            {[]int{0, 2, 6}, two, "0 true; 1 true; 2 false; 4 false; 6 false"},
		"a plugin value": {[]int{0, 4}, "Speed keeps its text, because it has nothing else to show.", "0 true; 1 true; 2 false; 4 false; 6 false"},
	}, func(t *testing.T, c struct {
		places []int
		says   string
		hidden string
	}) {
		p := lookOfSeveral(t, bothDevices["DisplayPad"], unlike(value), c.places...)
		if p.attribute(valueSwitch, "aria-checked") == "mixed" {
			clicking(valueSwitch)(p)
		}
		same(t, "the line while the text is on", p.say(".bkeeps"), "")
		clicking(valueSwitch)(p)
		same(t, "the switch", p.attribute(valueSwitch, "aria-checked"), "false")
		same(t, "the line", p.say(".bkeeps"), c.says)
		clicking(popupSave)(p)
		p.popupOpen("after Save", false)
		same(t, "what is saved", p.sent("hideTitle"), c.hidden)
	})
}

func TestSeveralAreSavedInOneCall(t *testing.T) {
	each(t, bothDevices, func(t *testing.T, c onDevice) {
		p := lookOfSeveral(t, c, unlike(), 0, 1, 2)
		clicking(paint("yellow"), frameSwitch, textSize("large"), ink("orange"))(p)
		same(t, "the colors", strings.HasPrefix(p.tilesOf("Icon color"), "Mixed, Blue"), true)
		same(t, "the saves before Save", p.savesAsked(), "")
		clicking(popupSave)(p)
		p.popupOpen("after Save", false)
		same(t, "the calls", p.asked("saveDeviceProfile", "saveDeviceProfiles")[1:], []string{})
		same(t, "the colors that are saved", p.sent("color"), `0 "#FFD23F"; 1 "#FFD23F"; 2 "#FFD23F"; 6 "#3DDC84"`)
		same(t, "the frames that are saved", p.sent("frame"), `0 true; 1 true; 2 true; 6 true`)
		same(t, "the texts that are saved", p.sent("title", "hideTitle", "titleSize", "titleColor"),
			`0 "Gear" false "large" "#FF9A3D"; 1 "Boost" true "large" "#FF9A3D"; 2 "Discord" false "large" "#FF9A3D"; 6 "Map" false "" "#FFFFFF"`)
		same(t, "what each keeps", p.sent("symbol", "titleX", "steps"),
			`0 "media/symbols/lock.png" null [{"keys":["A"]}]; 1 "media/symbols/rocket.png" null [{"keys":["B"]}]; 2 "" 0.5 [{"keys":["A"]}]; 6 "" null [{"keys":["A"]}]`)
		same(t, "the selected places after Save", p.marked(), "0 1 2")
		p.focus("after Save", "change:shows")
		same(t, "the card after Save", p.lines(firstCard)[2], "Icon color: Yellow")
		p.bar("after Save", "")
		same(t, "the errors", p.seen().Errors, []string{})
	})
}

func TestMixedGivesEachItsOwn(t *testing.T) {
	buttons := unlike()
	for i, more := range []object{{"font": "Orbitron", "titleSize": "small", "titleColor": "#FFD23F"}, {}, {}} {
		for key, v := range more {
			buttons[i][key] = v
		}
	}
	p := lookOfSeveral(t, bothDevices["DisplayPad"], buttons, 0, 1, 2)
	same(t, "the colors of the text", p.tilesOf("Text color"), "Mixed now, "+tenColors)
	same(t, "the sizes of the text", p.tilesOf("Font"), "Mixed now, Small, Medium, Large")
	same(t, "the font", p.value(fontList), ":mixed")
	clicking(paint("red"), ink("green"), textSize("large"))(p)
	p.setFocus(sizeSlider)
	p.press("End", 0)
	p.setFocus(fontList)
	p.js(`(function (n) { n.value = "Rajdhani SemiBold"; n.dispatchEvent(new Event("change", { bubbles: true })); }(document.querySelector(`+text(t, fontList)+`))), 0`, nil)
	p.forward(time.Second)
	same(t, "the font that is chosen", p.value(fontList), "Rajdhani SemiBold")
	for _, key := range []string{mixedPaint, mixedInk, mixedSize, mixedText} {
		same(t, key+" after another choice", p.attribute(key, "aria-pressed"), "false")
	}
	p.closeWindow()
	same(t, "the question while something differs", strings.Contains(p.say(".bpop-foot"), "Keep editing"), true)
	clicking(saveKeep, valueSwitch, frameSwitch)(p)
	same(t, "the sizes once each has the same room", p.tilesOf("Icon size"), "Reset size")
	clicking(valueSwitch, valueSwitch, frameSwitch, frameSwitch)(p)
	clicking(mixedPaint, mixedInk, mixedText, mixedSize)(p)
	p.js(`(function (n) { n.value = ":mixed"; n.dispatchEvent(new Event("change", { bubbles: true })); }(document.querySelector(`+text(t, fontList)+`))), 0`, nil)
	same(t, "the switches", p.switches(), []string{"Show text / Mixed: mixed", "Show frame / Mixed: mixed"})
	p.fromNow()
	clicking(popupSave)(p)
	same(t, "what is saved", p.sent("color", "titleColor", "titleSize", "font", "symbolSize", "frame", "hideTitle"),
		`0 "#00AAFF" "#FFD23F" "small" "Orbitron" null true false; 1 "#FF9A3D" "#FFFFFF" "" "" null false true; 2 "#B388FF" "#FFFFFF" "" "" null true false; 6 "#3DDC84" "#FFFFFF" "" "" null true false`)
}

func TestRowsOfSeveral(t *testing.T) {
	bare := object{"frame": false}
	iconOnly := object{"hideTitle": true, "symbol": "media/symbols/lock.png"}
	each(t, map[string]struct {
		first, second object
		switches      int
		rows          string
	}{
		"texts without an icon":            {object{}, object{}, 2, "Icon color, Text color, Font"},
		"texts without an icon or a frame": {bare, bare, 2, "Text color, Font"},
		"icons without a text":             {iconOnly, iconOnly, 2, "Icon size, Icon color"},
		"icons that never had a text":      {with(iconOnly, "title", ""), with(iconOnly, "title", ""), 1, "Icon size, Icon color"},
		"an icon and a text":               {iconOnly, bare, 2, "Icon size, Icon color, Text color, Font"},
	}, func(t *testing.T, c struct {
		first, second object
		switches      int
		rows          string
	}) {
		p := lookOfSeveral(t, bothDevices["DisplayPad"], []object{aButton(0, "Gear", c.first), aButton(1, "Boost", c.second)}, 0, 1)
		same(t, "the rows", p.rowsOfTheLook(), c.rows)
		same(t, "the switches", len(p.switches()), c.switches)
	})
	p := lookOfSeveral(t, bothDevices["DisplayPad"], []object{aButton(0, "Gear", bare), aButton(1, "Boost", with(bare, "color", "#FF9A3D"))}, 0, 1)
	clicking(frameSwitch)(p)
	same(t, "the rows once the frame is on", p.rowsOfTheLook(), "Icon color, Text color, Font")
	same(t, "the colors once the frame is on", strings.HasPrefix(p.tilesOf("Icon color"), "Mixed now, "), true)
}

func TestIconSizeOfSeveral(t *testing.T) {
	both := []object{unlike()[0], unlike()[1]}
	p := lookOfSeveral(t, bothDevices["DisplayPad"], both, 0, 1)
	same(t, "the size at first", p.say(".bslide:has("+sizeSlider+")"), "Mixed")
	same(t, "Reset size at first", p.visible(resetSize), false)
	p.setFocus(sizeSlider)
	p.press("End", 0)
	same(t, "the largest that fits them all", p.sizeShown(), "Mixed / 54% / Reset size of 30 to 54")
	p.press("ArrowLeft", 0)
	clicking(popupSave)(p)
	same(t, "what is saved", p.sent("symbolSize"), "0 53; 1 53")
	clicking(changeShows)(p)
	same(t, "the size once it is the same", p.sizeShown(), "53% / Reset size of 30 to 54")
	p.fromNow()
	clicking(resetSize, popupSave)(p)
	same(t, "what is saved after Reset size", p.sent("symbolSize"), "0 null; 1 null")
}

func TestPicturesStayAsTheyAre(t *testing.T) {
	picture := aButton(4, "", object{"picture": "media/pictures/sky.png", "color": "#123456"})
	p := lookOfSeveral(t, bothDevices["DisplayPad"], unlike(picture), 0, 2, 4)
	same(t, "the lines at the end", p.say(".bpop-body > .bends"), keepsOwn+" / Buttons that show only a picture have no color or font to change.")
	same(t, "the switches", p.switches(), []string{"Show text: true", "Show frame: true"})
	clicking(paint("yellow"), frameSwitch, popupSave)(p)
	same(t, "what is saved", p.sent("color", "frame"), `0 "#FFD23F" false; 1 "#FF9A3D" false; 2 "#FFD23F" false; 4 "#123456" true; 6 "#3DDC84" true`)
}

func TestSeveralPicturesWithText(t *testing.T) {
	each(t, bothDevices, func(t *testing.T, c onDevice) {
		p := lookOfSeveral(t, c, []object{
			aButton(0, "Gear", aPicture(object{"title": "Gear", "pictureText": true})),
			aButton(1, "Map", aPicture(object{"title": "Map", "pictureText": true})),
			aButton(2, "", aPicture(nil)),
		}, 0, 1, 2)
		same(t, "rows", p.rowsOfTheLook(), "Text color, Font")
		same(t, "switches", len(p.switches()), 0)
		clicking(textSize("large"), keyed("pop:text-color:red"), popupSave)(p)
		same(t, "text sizes", p.sent("titleSize"), `0 "large"; 1 "large"; 2 ""`)
	})
}

func TestFontOfSeveral(t *testing.T) {
	p := lookOfSeveral(t, bothDevices["DisplayPad"], unlike(), 0, 1, 2)
	p.fetchedFont("Mine.ttf", nil)
	p.moreFonts()
	p.forward(time.Second)
	same(t, "the font from a file", p.value(fontList), "media/fonts/Mine.ttf")
	clicking(popupSave)(p)
	same(t, "what is saved", p.sent("font"), `0 "media/fonts/Mine.ttf"; 1 "media/fonts/Mine.ttf"; 2 "media/fonts/Mine.ttf"; 6 ""`)
}

func TestAnyColorForSeveral(t *testing.T) {
	p := lookOfSeveral(t, bothDevices["DisplayPad"], unlike(), 1, 2)
	clicking(anyPaint)(p)
	same(t, "the code at first", p.value(colorCode), "#FF9A3D")
	same(t, "the buttons of the popup", p.foot(), "Cancel, Back, Save blue")
	clicking(popupBack)(p)
	same(t, "the colors when nothing was chosen", strings.HasPrefix(p.tilesOf("Icon color"), "Mixed now, "), true)
	p.focus("after Back", "pop:color:any")
	clicking(anyPaint)(p)
	p.retype(colorCode, "#7A3DFF")
	clicking(popupBack)(p)
	same(t, "the colors", p.tilesOf("Icon color"), "Mixed, "+strings.Replace(tenColors, "Any color", "Any color now", 1))
	clicking(popupSave)(p)
	same(t, "what is saved", p.sent("color"), `0 "#00AAFF"; 1 "#7A3DFF"; 2 "#7A3DFF"; 6 "#3DDC84"`)
}

func TestCancelOfSeveral(t *testing.T) {
	each(t, map[string]func(*page){"Cancel": clicking(popupCancel), "Esc": keying("Escape")}, func(t *testing.T, leave func(*page)) {
		for _, c := range byName(bothDevices) {
			p := lookOfSeveral(t, c, unlike(), 0, 1, 2)
			before := p.lines(firstCard)
			clicking(paint("yellow"), valueSwitch, valueSwitch)(p)
			leave(p)
			p.popupOpen("after it", false)
			same(t, "the saves", p.savesAsked(), "")
			same(t, "the card", p.lines(firstCard), before)
			same(t, "the selected places", p.marked(), "0 1 2")
			p.bar("after it", "")
		}
	})
}

func TestSeveralChangedOutside(t *testing.T) {
	theirs := func(at int, change object) object {
		buttons := unlike()
		for i, b := range buttons {
			if b["position"] == at {
				if change == nil {
					buttons = append(buttons[:i:i], buttons[i+1:]...)
				} else {
					for key, v := range change {
						b[key] = v
					}
				}
				break
			}
		}
		return aProfile("v2", buttons...)
	}
	const yellow = `"#FFD23F"`
	each(t, map[string]struct {
		change      object
		stays       bool
		first, next string
	}{
		"another button": {theirs(6, object{"color": "#111111"}), false, "", `0 ` + yellow + ` "Gear"; 1 ` + yellow + ` "Boost"; 2 ` + yellow + ` "Discord"; 6 "#111111" "Map"`},
		"one of them":    {theirs(1, object{"title": "Afterburner"}), true, "Icon color: Mixed", `0 ` + yellow + ` "Gear"; 1 ` + yellow + ` "Boost"; 2 ` + yellow + ` "Discord"; 6 "#3DDC84" "Map"`},
		"one is gone":    {theirs(2, nil), true, "Icon color: Mixed", `0 ` + yellow + ` "Gear"; 1 ` + yellow + ` "Boost"; 2 ` + yellow + ` "Discord"; 6 "#3DDC84" "Map"`},
	}, func(t *testing.T, c struct {
		change      object
		stays       bool
		first, next string
	}) {
		for _, on := range byName(bothDevices) {
			p := lookOfSeveral(t, on, unlike(), 0, 1, 2)
			clicking(paint("yellow"))(p)
			p.next("saveDeviceProfile", object{"file": "save.changed"})
			p.next("deviceProfile", c.change)
			clicking(popupSave)(p)
			if c.stays {
				p.popupOpen("after the save", true)
				same(t, "the calls that save", len(p.asked("saveDeviceProfile")), 1)
				same(t, "the line in the foot", p.footSays(), outsideInPopup)
				same(t, "the card", p.lines(firstCard)[2], c.first)
				same(t, "the colors", strings.Contains(p.tilesOf("Icon color"), "Yellow now"), true)
				clicking(popupSave)(p)
			}
			p.popupOpen("at the end", false)
			same(t, "what is saved", p.sent("color", "title"), c.next)
			same(t, "the version", strings.Contains(p.saves()[1], " v2: "), true)
			same(t, "the errors", p.seen().Errors, []string{})
			p.bar("at the end", "")
		}
	})
}

func TestSaveOfSeveralFails(t *testing.T) {
	each(t, map[string]struct {
		answer object
		says   string
	}{
		"the file can't be written": {object{"file": "save.failed"}, "Could not save. The drive is full."},
		"a text that doesn't fit":   {refusedFor(1, 0, "title", "This text doesn't fit on the button. Shorten it."), "Gear: This text doesn't fit on the button. Shorten it."},
		"another button":            {refusedFor(1, 6, "title", "This text doesn't fit on the button. Shorten it."), "Could not save. Fix the problem on one of your buttons first."},
	}, func(t *testing.T, c struct {
		answer object
		says   string
	}) {
		for _, on := range byName(bothDevices) {
			p := lookOfSeveral(t, on, unlike(), 0, 1, 2)
			clicking(paint("yellow"))(p)
			p.next("saveDeviceProfile", c.answer)
			clicking(popupSave)(p)
			p.popupOpen("after the save", true)
			same(t, "the line in the foot", p.footSays(), c.says)
			same(t, "the card", p.lines(firstCard)[2], "Icon color: Mixed")
			p.fromNow()
			clicking(popupSave)(p)
			p.popupOpen("after the next save", false)
			same(t, "what is saved", p.sent("color"), `0 "#FFD23F"; 1 "#FFD23F"; 2 "#FFD23F"; 6 "#3DDC84"`)
		}
	})
}

func TestSeveralWhenTheWindowCloses(t *testing.T) {
	p := lookOfSeveral(t, bothDevices["KB7"], unlike(), 0, 1, 2)
	p.closeWindow()
	p.popupOpen("when nothing changed", false)
	same(t, "the calls when nothing changed", len(p.asked("__close")), 1)
	p = lookOfSeveral(t, bothDevices["KB7"], unlike(), 0, 1, 2)
	clicking(paint("yellow"))(p)
	p.closeWindow()
	same(t, "the calls when something changed", len(p.asked("__close")), 0)
	clicking(saveButton)(p)
	same(t, "what is saved", p.sent("color"), `0 "#FFD23F"; 1 "#FFD23F"; 2 "#FFD23F"; 6 "#3DDC84"`)
	same(t, "the calls after Save", len(p.asked("__close")), 1)
}

func TestSeveralStayWhenThePageGoes(t *testing.T) {
	each(t, bothDevices, func(t *testing.T, c onDevice) {
		p := lookOfSeveral(t, c, unlike(), 0, 1, 2)
		clicking(paint("yellow"))(p)
		for range 2 {
			p.next("deviceProfile", object{"error": "deviceProfile: the file is used by another program"})
		}
		p.wake()
		p.popupOpen("after the page went", false)
		p.wake()
		p.fromNow()
		clicking(saveButton)(p)
		same(t, "what is saved", p.sent("color"), `0 "#FFD23F"; 1 "#FFD23F"; 2 "#FFD23F"; 6 "#3DDC84"`)
	})
}

func TestSeveralKeepHowTheyRun(t *testing.T) {
	buttons := []object{
		aButton(0, "Gear", object{"hold": true}), aButton(1, "Boost", object{"confirmMs": 1500, "state": "Radio"}),
		aButton(2, "Eject", with(runsAction("eject"), "confirmOff", offFor(2, "eject"))), aButton(4, "", with(aValue("sc", "speed", "{value} now"), "steps", []object{})),
	}
	fields := []string{"hold", "confirmMs", "state", "confirmOff", "steps", "plugin", "pluginValue", "pluginText", "font", "titleX"}
	p := onSeveral(t, bothDevices["DisplayPad"], screen{setup: withPlugins(riskyPlugin())}, buttons...)
	selecting(0, 1, 2, 4)(p)
	clicking(changeShows, popupSave)(p)
	before := p.sent(fields...)
	for _, want := range []string{"0 true 0", "1 false 1500 \"Radio\"", `"action":"eject"`, `"{value} now"`} {
		same(t, "it has "+want, strings.Contains(before, want), true)
	}
	clicking(changeShows, paint("yellow"), frameSwitch, textSize("large"))(p)
	p.fromNow()
	clicking(popupSave)(p)
	same(t, "how they run after a change of the look", p.sent(fields...), before)
	same(t, "the colors", p.sent("color"), `0 "#FFD23F"; 1 "#FFD23F"; 2 "#FFD23F"; 4 "#FFD23F"`)
}

func TestValuesOfSeveral(t *testing.T) {
	p := withValues(t, screen{}, someValues()...)
	selecting(0, 1, 3)(p)
	clicking(changeShows)(p)
	p.forward(2 * time.Second)
	for id, now := range byName(map[string]string{"speed": `{ text: "9 m/s" }`, "heading": `{ text: "12" }`}) {
		p.valueNow(id, now)
		p.fromNow()
		p.forward(2 * time.Second)
		same(t, "what is drawn after "+id+" changed", slices.Contains(p.drawnValues(), id+" large"), true)
	}
	p.fromNow()
	p.forward(5 * time.Second)
	same(t, "what is drawn when nothing changes", p.drawnValues(), []string{})
}

func TestPreviewOfSeveral(t *testing.T) {
	each(t, bothDevices, func(t *testing.T, c onDevice) {
		p := lookOfSeveral(t, c, unlike(), 0, 1, 2)
		var seen struct {
			Large, Here []bool
			Others      int
		}
		p.js(`(function () {
			var drawn = function (n) { return testPage.shows(n) && /^data:image/.test(n.getAttribute("src") || ""); };
			return {
				Large: Array.from(document.querySelectorAll(".bpop-stage .btogether img")).map(drawn),
				Here: Array.from(document.querySelectorAll(".bloupe-place.here img")).map(drawn),
				Others: document.querySelectorAll(".bloupe-place:not(.here)").length
			};
		}())`, &seen)
		same(t, "the large pictures", seen.Large, []bool{true, true, true})
		same(t, "the ones that are marked in the small view", seen.Here, []bool{true, true, true})
		same(t, "the other places in the small view", seen.Others, 9)
		clicking(paint("yellow"))(p)
		drawn := map[string]bool{}
		for _, call := range p.asked("renderButton") {
			if strings.Contains(call, `"color":"#FFD23F"`) {
				for _, title := range []string{"Gear", "Boost", "Discord"} {
					if strings.Contains(call, `"title":"`+title+`"`) {
						drawn[title] = true
					}
				}
			}
		}
		same(t, "the buttons that are drawn again", len(drawn), 3)
	})
}

func TestSeveralByKeyboard(t *testing.T) {
	each(t, bothDevices, func(t *testing.T, c onDevice) {
		p := onSeveral(t, c, screen{}, unlike()...)
		p.setFocus(at(0))
		p.press("ArrowRight", withShift)
		p.press("ArrowRight", withShift)
		p.press("Enter", 0)
		p.forward(time.Second)
		for _, key := range []string{"pop:as-text", "pop:frame", "pop:icon-size:mixed", "pop:icon-size", "pop:color:mixed", "pop:text-color:white", "pop:size:medium", "pop:font"} {
			p.focus("with Tab", key)
			p.press("Tab", 0)
		}
		p.setFocus(mixedPaint)
		p.press("ArrowRight", 0)
		p.press(" ", 0)
		p.forward(time.Second)
		p.press("s", withCtrl)
		p.forward(time.Second)
		p.popupOpen("after Ctrl+S", false)
		same(t, "what is saved", p.sent("color"), `0 "#00AAFF"; 1 "#00AAFF"; 2 "#00AAFF"; 6 "#3DDC84"`)
		p.focus("after Ctrl+S", "place:2")
		same(t, "the selected places", p.marked(), "0 1 2")
	})
}
