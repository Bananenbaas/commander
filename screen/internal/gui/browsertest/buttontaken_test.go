// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func init() {
	comparedTests = append(comparedTests, TestAnotherGameProfileTookThePlace, TestAnotherGameProfileTookThePlaceOfAnOpenButton, TestAnotherGameProfileTookThePlaceOfTheLighting)
}

func threeInEach(t *testing.T) *page {
	t.Helper()
	first := outside(-1, "")
	first["change"].(object)["version"] = "b1"
	return open(t, screen{before: keepStores, setup: object{"deviceProfile.kb7": first["change"]}})
}

func (p *page) showsInTheStore(profile int) {
	p.t.Helper()
	p.js(fmt.Sprintf("void testStores.kb7.show(%d)", profile), nil)
	p.forward(time.Second)
}

const (
	placeTaken    = "Deep Dive took Space Trader's place on the KB7."
	placeAdvice   = " Select Save to put your changes in Deep Dive, or Discard to throw them away."
	adviceForAway = " Select Save to put your Space Trader changes in Deep Dive, or Discard to throw them away."
	someoneTook   = "Another game profile took Space Trader's place on the KB7."
	someonesPart  = " Select Save to put your changes in that game profile, or Discard to throw them away."
)

func inItsPlace() object {
	answer := outside(-1, "")
	answer["change"].(object)["file"] = "devices/kb7/profiles/copy.toml"
	answer["change"].(object)["name"] = "Deep Dive"
	return answer
}

func TestAnotherGameProfileTookThePlace(t *testing.T) {
	theirs := inItsPlace()
	each(t, map[string]struct {
		do    func(*page)
		saves []string
	}{
		"while the page stays open": {func(p *page) {
			p.next("deviceProfile", theirs)
			p.wake()
		}, []string{}},
		"seen by the save": {func(p *page) {
			p.next("saveDeviceProfile", object{"file": "save.changed"})
			p.next("deviceProfile", theirs)
			clicking(saveButton)(p)
		}, []string{"kb7 1 b1: 1:0 Lights, 1:2 Map"}},
		"while another profile is shown": {func(p *page) {
			p.showsInTheStore(0)
			p.next("deviceProfile", theirs)
			p.showsInTheStore(1)
		}, []string{}},
	}, func(t *testing.T, c struct {
		do    func(*page)
		saves []string
	}) {
		p := threeInEach(t)
		p.deleteAt(1)
		p.fromNow()
		c.do(p)
		same(t, "the saves", p.saves(), c.saves)
		same(t, "the lines", p.say(".bnote"), placeTaken+placeAdvice+" / "+dragHint)
	})
	t.Run("the same game profile in another file", func(t *testing.T) {
		p := threeInEach(t)
		p.deleteAt(1)
		moved := inItsPlace()
		moved["change"].(object)["name"] = "Space Trader"
		p.next("deviceProfile", moved)
		p.wake()
		same(t, "the lines", p.say(".bnote"), outsideLine+" / "+dragHint)
	})
	t.Run("without a name", func(t *testing.T) {
		p := threeInEach(t)
		p.deleteAt(1)
		nameless := inItsPlace()
		nameless["change"].(object)["name"] = ""
		p.next("deviceProfile", nameless)
		p.wake()
		same(t, "the lines", p.say(".bnote"), someoneTook+someonesPart+" / "+dragHint)
	})
	t.Run("changed again after that", func(t *testing.T) {
		p := threeInEach(t)
		p.deleteAt(1)
		p.next("deviceProfile", theirs)
		p.wake()
		clicking(saveDiscard)(p)
		again := inItsPlace()
		again["change"].(object)["version"] = "b3"
		again["change"].(object)["buttons"] = []object{aButton(0, "Lights", nil), aButton(1, "Siren", nil)}
		p.deleteAt(1)
		p.next("deviceProfile", again)
		p.wake()
		same(t, "the lines", p.say(".bnote"), outsideLine+" / "+dragHint)
	})
	t.Run("without changes of this page", func(t *testing.T) {
		p := threeInEach(t)
		p.next("deviceProfile", theirs)
		p.wake()
		p.deleteAt(1)
		same(t, "the lines", p.say(".bnote"), dragHint)
	})
	t.Run("seen by a save from another profile", func(t *testing.T) {
		p := threeInEach(t)
		p.deleteAt(1)
		p.showsInTheStore(0)
		p.next("saveDeviceProfiles", object{"file": "save.changed"})
		p.next("deviceProfile", object{})
		p.next("deviceProfile", theirs)
		p.fromNow()
		p.js("void testStores.kb7.save()", nil)
		p.forward(time.Second)
		same(t, "the saves", p.saves(), []string{"kb7 1 b1: 1:0 Lights, 1:2 Map"})
		same(t, "the lines", p.say(".bnote"), placeTaken+adviceForAway+" / "+dragHint)
	})
}

func TestAnotherGameProfileTookThePlaceOfTheLighting(t *testing.T) {
	const (
		outsideLight = "This profile's lighting was changed outside Commander since you opened it. Select Save to keep your version, or Discard to load the outside changes."
		allLight     = " Select Save to replace all lighting in Deep Dive with the lighting shown here, or Discard to throw your changes away."
		someonesAll  = " Select Save to replace all lighting in that game profile with the lighting shown here, or Discard to throw your changes away."
	)
	theirs := func(version, file, name string) object {
		return object{"change": object{
			"version": version, "file": "devices/kb7/profiles/" + file + ".toml", "name": name, "simple": object{"base": "static", "colors": []string{"#FF0000"}},
		}}
	}
	seen := func(p *page) { p.wake() }
	each(t, map[string]struct {
		answer object
		do     func(*page)
		says   string
	}{
		"while the page stays open": {theirs("l7", "copy", "Deep Dive"), seen, placeTaken + allLight},
		"seen by the save": {theirs("l7", "copy", "Deep Dive"), func(p *page) {
			p.next("saveDeviceLight", object{"file": "save.changed"})
			clicking(saveButton)(p)
		}, placeTaken + allLight},
		"without a name":           {theirs("l7", "copy", ""), seen, someoneTook + someonesAll},
		"the same game profile":    {theirs("l7", "profile-2", "Space Trader"), seen, outsideLight},
		"in another file, renamed": {theirs("l7", "copy", "Space Trader"), seen, outsideLight},
	}, func(t *testing.T, c struct {
		answer object
		do     func(*page)
		says   string
	}) {
		p := open(t, screen{})
		p.visitTab("kb7", "lighting")
		p.setFocus(brightness)
		p.press("Home", 0)
		p.forward(time.Second)
		p.next("deviceLight", c.answer)
		c.do(p)
		p.forward(time.Second)
		same(t, "the line", p.say(".bbar-text.warm"), c.says)
		p.fromNow()
		clicking(saveButton)(p)
		if sent := p.asked("saveDeviceLight"); len(sent) != 1 || !strings.Contains(sent[0], `"version":"l7"`) || !strings.Contains(sent[0], `"simple":{"base":`) {
			t.Errorf("Save sent %q, not all lighting over the newer one", sent)
		}
		same(t, "the line after Save", p.say(".bbar-text.warm"), "")
	})
	edited := func(t *testing.T) *page {
		p := open(t, screen{})
		p.visitTab("kb7", "lighting")
		p.setFocus(brightness)
		p.press("Home", 0)
		p.forward(time.Second)
		p.next("deviceLight", theirs("l7", "copy", "Deep Dive"))
		p.wake()
		same(t, "the line about the second", p.say(".bbar-text.warm"), placeTaken+allLight)
		return p
	}
	t.Run("and then a third one", func(t *testing.T) {
		p := edited(t)
		p.next("deviceLight", theirs("l8", "music", "Music"))
		p.wake()
		same(t, "the line", p.say(".bbar-text.warm"), strings.ReplaceAll(placeTaken+allLight, "Deep Dive", "Music"))
		p.fromNow()
		clicking(saveButton)(p)
		if sent := p.asked("saveDeviceLight"); len(sent) != 1 || !strings.Contains(sent[0], `"version":"l8"`) {
			t.Errorf("Save sent %q", sent)
		}
	})
	t.Run("and then the first one is back", func(t *testing.T) {
		p := edited(t)
		p.wake()
		same(t, "the line", p.say(".bbar-text.warm"), "")
		same(t, "the brightness", p.value(brightness), "0")
		p.bar("with the first one back", "You have unsaved changes in Lighting. / Save / Discard")
	})
}

func TestAnotherGameProfileTookThePlaceOfAnOpenButton(t *testing.T) {
	theirs := inItsPlace()
	each(t, map[string]struct {
		do    func(*page)
		saves []string
	}{
		"while it is open": {func(p *page) {
			p.next("deviceProfile", theirs)
			p.wake()
		}, []string{}},
		"seen by the save": {func(p *page) {
			p.next("saveDeviceProfile", object{"file": "save.changed"})
			p.next("deviceProfile", theirs)
		}, []string{"kb7 1 b1: 1:0 LightsX, 1:1 Horn, 1:2 Map"}},
	}, func(t *testing.T, c struct {
		do    func(*page)
		saves []string
	}) {
		p := threeInEach(t)
		p.lightsX()
		p.fromNow()
		c.do(p)
		clicking(popupSave)(p)
		same(t, "the saves", p.saves(), c.saves)
		p.popupOpen("after the save", true)
		same(t, "the line in the foot", p.footSays(), placeTaken)
		p.fromNow()
		clicking(popupSave)(p)
		same(t, "the next saves", p.saves(), []string{"kb7 1 b2: 1:0 LightsX, 1:1 Horn, 1:2 Map"})
		p.popupOpen("after the next save", false)
	})
}
