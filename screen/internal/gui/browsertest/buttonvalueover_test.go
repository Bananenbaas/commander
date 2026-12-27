// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"testing"
	"time"
)

func init() {
	comparedTests = append(comparedTests, TestStepsFollowTheValueOnAPicture, TestValueOnThePictureOfAnAction, TestNameFollowsTheValueOnAPicture, TestValueOnAPictureStaysCurrent, TestResetOfAValueOnAPicture)
}

func (p *page) valueOver(group, id string) {
	p.t.Helper()
	clicking(valueOver)(p)
	if !p.visible(menuSearch) {
		clicking(valueField)(p)
	}
	if p.visible(menuAll) {
		clicking(menuAll)(p)
	}
	clicking(scGroup(group), scLine(id))(p)
}

func TestStepsFollowTheValueOnAPicture(t *testing.T) {
	own := []object{{"keys": []string{"A"}}}
	each(t, map[string]struct {
		steps      []object
		group, id  string
		on, behind string
	}{
		"a value with an action": {[]object{}, "Ship", "doors", `["",""]`, `["","sc","doors","media/symbols/sc-doors.png","doors_toggle_all",0]`},
		"a value alone":          {[]object{}, "Health", "heart_rate", `["",""]`, `["","sc","heart_rate","","",0]`},
		"steps of the user":      {own, "Ship", "doors", `["","{\"keys\":[\"A\"]}"]`, `["","sc","doors","media/symbols/sc-doors.png","{\"keys\":[\"A\"]}",0]`},
	}, func(t *testing.T, c struct {
		steps      []object
		group, id  string
		on, behind string
	}) {
		p := fleet(t, aPicture(object{"steps": c.steps}))
		clicking(at(0), changeShows, kindPlugin, scGroup("Ship"), scLine("landing_gear"), kindPicture)(p)
		p.valueOver(c.group, c.id)
		same(t, "the picture with the other value", p.inWork(`[b.symbol, b.steps.map(function (s) { return s.action || JSON.stringify(s); }).join("+")]`), c.on)
		clicking(kindPlugin)(p)
		same(t, "the plugin's button", p.inWork(whole), c.behind)
		p.fromNow()
		clicking(popupSave)(p)
		p.savedButton(0, object{"pluginValue": c.id})
	})
}

func TestValueOnThePictureOfAnAction(t *testing.T) {
	wave := []object{{"plugin": "sc", "action": "wave"}}
	p := fleet(t, object{"title": "Wave", "steps": wave})
	clicking(at(0), changeShows)(p)
	p.picks("evening.png")
	clicking(kindPicture)(p)
	p.valueOver("Health", "heart_rate")
	clicking(kindPlugin)(p)
	same(t, "the field", p.field(valueField), "Heart rate")
	p.fromNow()
	clicking(popupSave)(p)
	p.savedButton(0, object{"picture": "", "plugin": "sc", "pluginValue": "heart_rate", "pluginText": "Heart rate\n{value}", "steps": wave})
}

func TestNameFollowsTheValueOnAPicture(t *testing.T) {
	each(t, map[string]struct{ was, want string }{
		"its own name":     {"Heart rate\n{value}", "Hull name\n{value}"},
		"a name of a user": {"Pulse\n{value}", "Pulse\n{value}"},
	}, func(t *testing.T, c struct{ was, want string }) {
		p := fleet(t, textOnAPicture("", object{"plugin": "sc", "pluginValue": "heart_rate", "pluginText": c.was}))
		clicking(at(0), changeShows)(p)
		p.valueOver("Ship", "hull_name")
		p.fromNow()
		clicking(popupSave)(p)
		p.savedButton(0, object{"picture": "media/pictures/evening.png", "pictureText": true, "pluginValue": "hull_name", "pluginText": c.want})
	})
}

func TestValueOnAPictureStaysCurrent(t *testing.T) {
	p := onThePad(t, screen{}, textOnAPicture("", object{"plugin": "sc", "pluginValue": "speed", "pluginText": "Speed\n{value}"}))
	clicking(at(0), changeShows)(p)
	becomes := func(where, value string, drawn int) {
		t.Helper()
		p.js(`testAnswers["plugins.values"].values.speed.text = `+text(t, value), nil)
		p.fromNow()
		p.forward(2*time.Second + ms(10))
		same(t, "the preview "+where, p.drawnLarge(), drawn)
	}
	becomes("in step 1", "9 m/s", 1)
	clicking(lookStep)(p)
	same(t, "Reset position", p.visible(moveBack), false)
	becomes("in step 2", "8 m/s", 1)
	clicking(keyed("pop:text-color:any"))(p)
	becomes("while a color is chosen", "7 m/s", 0)
	clicking(popupBack)(p)
	becomes("after that", "6 m/s", 1)
}

func TestResetOfAValueOnAPicture(t *testing.T) {
	p := fleet(t, aPicture(object{"steps": []object{}}))
	clicking(at(0), changeShows, kindPlugin, scGroup("Ship"), scLine("landing_gear"), kindPicture, valueOver, lookStep)(p)
	p.setFocus(stage)
	p.press("ArrowUp", withShift)
	clicking(moveBack)(p)
	same(t, "the text on the picture", p.inWork(textAt), `[null,null]`)
	clicking(ink("green"))(p)
	same(t, "the text after another change", p.inWork(textAt), `[null,null]`)
}
