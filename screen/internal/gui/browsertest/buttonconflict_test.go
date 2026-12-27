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
		TestChangeInAnotherProfileDuringASave, TestChangeInAnotherProfileDuringASaveOfThePopup, TestBackInAProfileThatWasChanged, TestSaveEndsWhileThePageIsReadAgain, TestProfileThatGoesDuringASave, TestBackInAProfileDuringItsSave, TestLayoutOfAChangeInAnotherProfile,
	)
}

const (
	padElsewhere = "Desktop on the DisplayPad was changed outside Commander in the meantime."
	notReadLine  = "Could not read the game profile Desktop on the DisplayPad. Something broke."
)

func padWith(version string, buttons ...object) object {
	return aProfile(version, append([]object{aButton(0, "Boost", nil)}, buttons...)...)
}

type elsewhere struct {
	reads       []object
	saves, next []string
	says        string
}

func changedElsewhere() map[string]elsewhere {
	const own, first = "kb7 1 b1: 1:1 Horn, 1:2 Map", "displaypad desktop b1: 1:0 Power, 1:5 Lights"
	return map[string]elsewhere{
		"at another place": {[]object{{}, padWith("b2")}, []string{own + " and " + first, own + " and displaypad desktop b2: 1:0 Boost, 1:5 Lights"}, nil, ""},
		"at the same place": {
			[]object{{}, padWith("b2", aButton(5, "Siren", nil))}, []string{own + " and " + first}, []string{own + " and displaypad desktop b2: 1:0 Boost, 1:5 Lights"}, padElsewhere,
		},
		"in both profiles, at other places": {
			[]object{aProfile("b3", aButton(0, "Lights", nil), aButton(1, "Horn", nil), aButton(2, "Chart", nil)), padWith("b2")},
			[]string{own + " and " + first, "kb7 1 b3: 1:1 Horn, 1:2 Chart and displaypad desktop b2: 1:0 Boost, 1:5 Lights"}, nil, "",
		},
		"in both profiles, at the same place": {
			[]object{aProfile("b3", aButton(0, "Lamps", nil), aButton(1, "Horn", nil), aButton(2, "Map", nil)), padWith("b2", aButton(5, "Siren", nil))},
			[]string{own + " and " + first}, []string{"kb7 1 b3: 1:1 Horn, 1:2 Map and displaypad desktop b2: 1:0 Boost, 1:5 Lights"}, outsideInPopup + " " + padElsewhere,
		},
		"and it can't be read": {
			[]object{{}, {"error": "deviceProfile: something broke"}, {}, {}}, []string{own + " and " + first}, []string{own + " and " + first}, notReadLine,
		},
		"and the answer has no buttons": {
			[]object{{}, {"change": object{"buttons": nil}}, {}, {}}, []string{own + " and " + first}, []string{own + " and " + first}, "Could not read the game profile Desktop on the DisplayPad. The reason is unknown.",
		},
	}
}

func movedToThePad(t *testing.T) *page {
	t.Helper()
	first := outside(-1, "")
	first["change"].(object)["version"] = "b1"
	p := open(t, screen{before: keepStores, setup: object{
		"deviceProfile.kb7":        first["change"],
		"deviceProfile.displaypad": object{"version": "b1", "buttons": []object{aButton(0, "Power", nil)}},
	}})
	p.sendsToThePad(moveButton, 5, nil)
	return p
}

func TestChangeInAnotherProfileDuringASave(t *testing.T) {
	each(t, changedElsewhere(), func(t *testing.T, c elsewhere) {
		p := movedToThePad(t)
		p.next("saveDeviceProfiles", object{"file": "save.changed"})
		for _, read := range c.reads {
			p.next("deviceProfile", read)
		}
		p.fromNow()
		clicking(saveButton)(p)
		same(t, "the saves", p.saves(), c.saves)
		if c.next == nil {
			p.bar("after the save", "")
			same(t, "the errors", p.seen().Errors, []string{})
			return
		}
		bar := kb7Waits
		if strings.HasPrefix(c.says, "Could not read") {
			bar = undoWaits
		}
		p.bar("after the save", bar)
		if said := p.say(".bnote"); !strings.HasPrefix(said, c.says) {
			t.Errorf("the lines are %q, want %q", said, c.says)
		}
		p.fromNow()
		clicking(saveButton)(p)
		same(t, "the next saves", p.saves(), c.next)
		p.bar("after the next save", "")
		same(t, "the errors after the next save", p.seen().Errors, []string{})
	})
	t.Run("and that profile is gone", func(t *testing.T) {
		p := movedToThePad(t)
		clicking(saveDiscard)(p)
		p.put("move", 0, "displaypad", "profiles/deep-dive.toml")
		p.js(`chrome.webview.postMessage(JSON.stringify({ id: 99999, call: "deleteGameProfile", args: { id: "profiles/deep-dive.toml", files: true } }))`, nil)
		p.forward(time.Second)
		p.next("saveDeviceProfiles", object{"file": "save.changed"})
		p.next("deviceProfile", object{})
		p.next("deviceProfile", padWith("b2", aButton(1, "Siren", nil)))
		clicking(saveButton)(p)
		same(t, "the lines", p.say(".bnote"), "A game profile on the DisplayPad was removed or changed outside Commander in the meantime. Select Save to keep your version, or Discard to load the outside changes. / "+dragHint)
	})
	t.Run("Discard", func(t *testing.T) {
		p := movedToThePad(t)
		p.next("saveDeviceProfiles", object{"file": "save.changed"})
		p.next("deviceProfile", object{})
		p.next("deviceProfile", padWith("b2", aButton(5, "Siren", nil)))
		clicking(saveButton)(p)
		same(t, "the lines", p.say(".bnote"), padElsewhere+" Select Save to keep your version, or Discard to load the outside changes. / "+dragHint)
		clicking(saveDiscard)(p)
		same(t, "the lines after Discard", p.say(".bnote"), dragHint)
		same(t, "the buttons after Discard", p.titlesShown(), "Lights Horn Map - - - - - - - - -")
	})
}

func TestChangeInAnotherProfileDuringASaveOfThePopup(t *testing.T) {
	own := strings.NewReplacer("1:1 Horn, 1:2 Map", "1:2 Map, 1:8 HornX", "1:1 Horn, 1:2 Chart", "1:2 Chart, 1:8 HornX")
	cases := changedElsewhere()
	cases["at the same place, and this profile can't be read"] = elsewhere{
		[]object{{"error": "deviceProfile: something broke"}, padWith("b2", aButton(5, "Siren", nil))},
		[]string{"kb7 1 b1: 1:1 Horn, 1:2 Map and displaypad desktop b1: 1:0 Power, 1:5 Lights"},
		[]string{"kb7 1 b1: 1:1 Horn, 1:2 Map and displaypad desktop b2: 1:0 Boost, 1:5 Lights"}, "Could not read the game profile Space Trader. Something broke. " + padElsewhere,
	}
	each(t, cases, func(t *testing.T, c elsewhere) {
		p := movedToThePad(t)
		p.dragAndDrop(at(1), at(8), still)
		clicking(at(8), changeShows)(p)
		p.write(popupText, "X")
		p.next("saveDeviceProfiles", object{"file": "save.changed"})
		for _, read := range c.reads {
			p.next("deviceProfile", read)
		}
		p.fromNow()
		clicking(popupSave)(p)
		same(t, "the saves", strings.Join(p.saves(), " | "), own.Replace(strings.Join(c.saves, " | ")))
		p.popupOpen("after the save", c.next != nil)
		if c.next == nil {
			p.bar("after the save", "")
			return
		}
		same(t, "the line in the foot", p.footSays(), c.says)
		p.fromNow()
		clicking(popupSave)(p)
		same(t, "the next saves", strings.Join(p.saves(), " | "), own.Replace(strings.Join(c.next, " | ")))
		p.popupOpen("after the next save", false)
		p.bar("after the next save", "")
	})
}

func TestBackInAProfileThatWasChanged(t *testing.T) {
	each(t, map[string]struct {
		file              object
		says, shown, sent string
	}{
		"at another place": {outside(2, "Chart"), dragHint, "- Horn Chart - - - - - - - - -", "kb7 1 b2: 1:1 Horn, 1:2 Chart"},
		"at the same one":  {outside(0, "Lamps"), outsideLine + " / " + dragHint, "- Horn Map - - - - - - - - -", "kb7 1 b2: 1:1 Horn, 1:2 Map"},
	}, func(t *testing.T, c struct {
		file              object
		says, shown, sent string
	}) {
		p := movedToThePad(t)
		p.js("testStores.kb7.show(0)", nil)
		p.forward(time.Second)
		p.next("deviceProfile", c.file)
		p.js("testStores.kb7.show(1)", nil)
		p.forward(time.Second)
		same(t, "the buttons", p.titlesShown(), c.shown)
		same(t, "the lines", p.say(".bnote"), c.says)
		p.fromNow()
		clicking(saveButton)(p)
		if saves := p.saves(); len(saves) != 1 || !strings.Contains(saves[0], c.sent) {
			t.Errorf("the saves are %q, without %q", saves, c.sent)
		}
	})
}

func (p *page) refreshedAllTheTime() {
	p.t.Helper()
	for range 12 {
		p.js(`window.dispatchEvent(new Event("focus")), 0`, nil)
		p.forward(500 * time.Millisecond)
	}
}

func TestSaveEndsWhileThePageIsReadAgain(t *testing.T) {
	slow := func(p *page, plan object) {
		for range 20 {
			p.next("deviceProfile", with(plan, "after", 900))
		}
	}
	alongside(t)
	t.Run("in the popup", func(t *testing.T) {
		p := threeButtons(t)
		p.lightsX()
		p.next("saveDeviceProfile", object{"file": "save.changed"})
		slow(p, outside(2, "Chart"))
		p.fromNow()
		p.click(popupSave)
		p.refreshedAllTheTime()
		p.popupOpen("while the page is read all the time", false)
		same(t, "the last save", p.saves()[len(p.saves())-1], "kb7 1 b2: 1:0 LightsX, 1:1 Horn, 1:2 Chart")
	})
	t.Run("in the bar", func(t *testing.T) {
		p := threeButtons(t)
		p.deleteAt(1)
		p.next("saveDeviceProfile", object{"file": "save.changed"})
		slow(p, outside(2, "Chart"))
		p.click(saveButton)
		p.refreshedAllTheTime()
		p.bar("while the page is read all the time", "")
	})
	t.Run("with a change that has to be shown", func(t *testing.T) {
		p := threeButtons(t)
		p.lightsX()
		p.next("saveDeviceProfile", object{"file": "save.changed"})
		slow(p, outside(0, "Lamps"))
		p.click(popupSave)
		p.refreshedAllTheTime()
		same(t, "the foot", p.foot()+" "+p.footSays(), "Cancel, Save blue "+outsideInPopup)
	})
}

func TestProfileThatGoesDuringASave(t *testing.T) {
	each(t, map[string]struct {
		plan   object
		errors []string
		bar    string
	}{
		"and it is saved":         {object{}, []string{}, ""},
		"and it is refused":       {object{"file": "save.failed"}, []string{diskFull}, kb7Waits},
		"and the call breaks":     {object{"error": "saveDeviceProfile: something broke"}, []string{"Could not save. Something broke."}, kb7Waits},
		"and it had been changed": {object{"file": "save.changed"}, []string{}, ""},
	}, func(t *testing.T, c struct {
		plan   object
		errors []string
		bar    string
	}) {
		p := open(t, screen{before: keepStores})
		p.deleteAt(1)
		p.next("saveDeviceProfile", with(c.plan, "wait", true))
		p.js("void testStores.kb7.save().then(function (ok) { window.savedAll = ok; }), testStores.kb7.show(2)", nil)
		p.forward(time.Second)
		p.release("saveDeviceProfile", 1)
		p.forward(time.Second)
		var ok bool
		p.js("window.savedAll === true", &ok)
		same(t, "the save worked", ok, len(c.errors) == 0)
		same(t, "the errors", p.seen().Errors, c.errors)
		p.bar("after the answer", c.bar)
	})
}

func TestBackInAProfileDuringItsSave(t *testing.T) {
	each(t, map[string]bool{"and it is read before the save ends": false, "and it is read after the save ends": true}, func(t *testing.T, late bool) {
		p := open(t, screen{before: keepStores})
		p.put("move", 0, "kb7", 0)
		p.js("testStores.kb7.show(1)", nil)
		p.forward(time.Second)
		p.fromNow()
		p.next("saveDeviceProfiles", object{"wait": true})
		p.js("void testStores.kb7.save()", nil)
		p.next("deviceProfile", object{"wait": late, "early": true})
		p.js("testStores.kb7.show(0)", nil)
		p.forward(time.Second)
		if !late {
			p.js("testStores.kb7.move({ page: 1, position: 7 }, { page: 1, position: 8 })", nil)
		}
		p.release("saveDeviceProfiles", 1)
		p.forward(time.Second)
		if late {
			p.release("deviceProfile", 1)
			p.forward(time.Second)
			p.js("testStores.kb7.move({ page: 1, position: 7 }, { page: 1, position: 8 })", nil)
		}
		same(t, "the buttons", p.titlesShown(), "Lights Horn Map Radio Camera Reset Chat - Lights - - -")
		p.fromNow()
		p.next("saveDeviceProfile", object{"file": "save.changed"})
		p.js("void testStores.kb7.save()", nil)
		p.forward(time.Second)
		same(t, "the buttons after a save that was refused once", p.titlesShown(), "Lights Horn Map Radio Camera Reset Chat - Lights - - -")
		same(t, "the number of saves", len(p.saves()), 2)
		p.bar("in the end", "")
	})
}

func TestLayoutOfAChangeInAnotherProfile(t *testing.T) {
	alongside(t)
	for _, theme := range themes {
		for _, size := range []struct{ width, height int }{{1150, 950}, {900, 600}} {
			t.Run(fmt.Sprint(theme, " ", size.width), func(t *testing.T) {
				t.Parallel()
				p := open(t, screen{theme: theme, width: size.width, height: size.height, named: true})
				p.sendsToThePad(moveButton, 5, nil)
				p.dragAndDrop(at(1), at(8), still)
				clicking(at(8), changeShows)(p)
				p.write(popupText, "X")
				p.next("saveDeviceProfiles", object{"file": "save.changed"})
				p.next("deviceProfile", aProfile("b3", aButton(1, "Siren", nil)))
				p.next("deviceProfile", padWith("b2", aButton(5, "Siren", nil)))
				clicking(popupSave)(p)
				if said := p.footSays(); !strings.HasPrefix(said, outsideInPopup+" ") || !strings.HasSuffix(said, " was changed outside Commander in the meantime.") {
					t.Errorf("the foot says %q", said)
				}
				p.pointAway()
				p.layout(t, fmt.Sprintf("changed elsewhere popup %s %d", theme, size.width))
				clicking(popupCancel)(p)
				p.pointAway()
				p.layout(t, fmt.Sprintf("changed elsewhere page %s %d", theme, size.width))
			})
		}
	}
}
