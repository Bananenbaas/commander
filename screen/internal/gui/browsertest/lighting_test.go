// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"encoding/json"
	"testing"
	"time"
)

const brightnessBox = ".lstrip .bcheck input"

func (p *page) attribute(selector, name string) string {
	p.t.Helper()
	var out string
	p.js("(function (n) { return n ? n.getAttribute("+text(p.t, name)+") || \"\" : \"nothing found\"; }(document.querySelector("+text(p.t, selector)+")))", &out)
	return out
}

func (p *page) isChecked(selector string) bool {
	p.t.Helper()
	var out bool
	p.js("document.querySelector("+text(p.t, selector)+").checked", &out)
	return out
}

func TestBrightnessSetOnTheDevice(t *testing.T) {
	each(t, map[string]bool{"with the product's name": false, "with a name of the user": true}, func(t *testing.T, named bool) {
		p := open(t, screen{named: named})
		p.visitTab("kb7", "lighting")
		name, first := "the KB7", "The KB7"
		if named {
			name = p.say("h1")
			first = name
		}
		same(t, "the text of the checkbox", p.say(".lstrip .bcheck"), "Use the brightness set on "+name)
		same(t, "the mark beside it", p.say(".lstrip .bcheck + .bstep-q"), "?")
		help := first + " has a brightness of its own, which you change with Fn+Up and Fn+Down. With this checked, Commander leaves that brightness as it is. With it unchecked, you set the brightness here, for this profile."
		same(t, "the help on the mark", p.attribute(".lstrip .bstep-q", "title"), help)
		same(t, "the help on the checkbox, for a screen reader", p.attribute(brightnessBox, "title"), help)
	})
}

func TestBrightnessCheckboxKeepsWhatItDoes(t *testing.T) {
	p := open(t, screen{})
	p.visitTab("kb7", "lighting")
	p.click(".lstrip .bstep-q")
	p.forward(time.Second)
	same(t, "checked after a click on the mark", p.isChecked(brightnessBox), false)
	same(t, "the brightness while unchecked", p.say(".lbright"), "60 %")
	p.click(brightnessBox)
	p.forward(time.Second)
	same(t, "the brightness while checked", p.say(".lbright"), "")
	p.fromNow()
	p.click(saveButton)
	p.forward(time.Second)
	var saved struct {
		Stored struct{ Brightness *int }
	}
	for _, c := range p.calls()[p.from:] {
		if c.Call == "saveDeviceLight" {
			if err := json.Unmarshal(c.Args, &saved); err != nil {
				t.Fatal(err)
			}
			if saved.Stored.Brightness != nil {
				t.Errorf("saved with a brightness of %d while the box is checked", *saved.Stored.Brightness)
			}
			return
		}
	}
	t.Error("the lighting was not saved")
}