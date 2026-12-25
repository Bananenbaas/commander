// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"fmt"
	"testing"
	"time"
)

func init() {
	comparedTests = append(comparedTests, TestAnotherGameProfileTookThePlace, TestAnotherGameProfileTookThePlaceOfAnOpenButton)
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

func inItsPlace() object {
	answer := outside(-1, "")
	answer["change"].(object)["file"] = "devices/kb7/profiles/copy.toml"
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
		same(t, "the lines", p.say(".bnote"), "Space Trader on the KB7 was changed outside Commander in the meantime. Select Save to keep your version, or Discard to load the outside changes. / "+dragHint)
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
		same(t, "the line in the foot", p.footSays(), outsideInPopup)
		p.fromNow()
		clicking(popupSave)(p)
		same(t, "the next saves", p.saves(), []string{"kb7 1 b2: 1:0 LightsX, 1:1 Horn, 1:2 Map"})
		p.popupOpen("after the next save", false)
	})
}
