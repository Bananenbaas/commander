// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"encoding/json"
	"fmt"
	"strings"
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
		same(t, "the mark beside it", p.say(".lstrip .bcheck + .bhelp"), "?")
		help := first + " has a brightness of its own, which you change with Fn+Up and Fn+Down. With this checked, Commander leaves that brightness as it is. With it unchecked, you set the brightness here, for this profile."
		p.setFocus(".lstrip .bstep-q")
		same(t, "the help on the mark", p.say(".btip"), help)
		var heard string
		p.js(`document.getElementById(document.querySelector("`+brightnessBox+`").getAttribute("aria-describedby")).textContent`, &heard)
		same(t, "the help on the checkbox, for a screen reader", heard, help)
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
func (p *page) openLayers() {
	p.t.Helper()
	p.visitTab("kb7", "lighting")
	clicking(".lviewseg button:nth-child(2)")(p)
}

func layer(n int) string { return fmt.Sprintf(".llayer:nth-child(%d)", n) }

func (p *page) selectLayer(n int) {
	p.t.Helper()
	clicking(layer(n) + " .lpart-name")(p)
}

func (p *page) layersAre(when, want string) {
	p.t.Helper()
	var names []string
	p.js(`Array.from(document.querySelectorAll(".llayer .lpart-title")).map(function (n) { return n.textContent; })`, &names)
	same(p.t, "the layers "+when, strings.Join(names, ", "), want)
}

func (p *page) focusIsOn(when, want string) {
	p.t.Helper()
	var name string
	p.js(`document.activeElement.getAttribute("aria-label") || document.activeElement.textContent`, &name)
	same(p.t, "the focus "+when, name, want)
}

func TestLayersMovedWithTheKeyboard(t *testing.T) {
	p := open(t, screen{})
	p.openLayers()
	p.layersAre("at first", "Status light, Highlight keys, Ripple, Wave")
	p.selectLayer(4)
	p.press("Tab", withShift)
	p.focusIsOn("before the last layer's name", "Move Wave up")
	p.press("Enter", 0)
	p.layersAre("after one step up", "Status light, Highlight keys, Wave, Ripple")
	p.focusIsOn("after one step up", "Move Wave up")
	p.press("Enter", 0)
	p.press("Enter", 0)
	p.layersAre("with the layer on top", "Wave, Status light, Highlight keys, Ripple")
	p.focusIsOn("with the layer on top", "Move Wave up")
	var opacity string
	p.js("getComputedStyle(document.activeElement).opacity", &opacity)
	same(t, "the opacity of the focus around an arrow that can't be used", opacity, "1")
	p.fromNow()
	p.press("Enter", 0)
	p.layersAre("after Enter with the layer on top", "Wave, Status light, Highlight keys, Ripple")
	p.focusIsOn("after Enter with the layer on top", "Move Wave up")
	p.press("Tab", 0)
	p.focusIsOn("on the other arrow", "Move Wave down")
	p.press("Tab", withShift)
	var before bool
	p.js("document.activeElement.matches("+text(t, brightnessBox)+")", &before)
	same(t, "the focus before the arrow that can be used is on the checkbox above the list", before, true)
	p.press("Tab", 0)
	p.press("Enter", 0)
	p.layersAre("after one step down", "Status light, Wave, Highlight keys, Ripple")
	p.focusIsOn("after one step down", "Move Wave down")
	p.press("Tab", withShift)
	p.focusIsOn("on the arrow that can be used again", "Move Wave up")
	p.press("Tab", 0)
	p.press("Enter", 0)
	p.press("Enter", 0)
	p.press("Enter", 0)
	p.layersAre("with the layer at the bottom", "Status light, Highlight keys, Ripple, Wave")
	p.focusIsOn("with the layer at the bottom", "Move Wave down")
	p.press("Tab", withShift)
	p.focusIsOn("before the arrow at the bottom", "Move Wave up")
}

type rowSeen struct {
	Name, Up, Down, Grip     rect
	Height                   float64
	Arrows                   int
	UpDisabled, DownDisabled bool
}

type rect struct{ Left, Top, Right, Bottom float64 }

func (p *page) rows() []rowSeen {
	p.t.Helper()
	var out []rowSeen
	p.js(`Array.from(document.querySelectorAll(".llayer")).map(function (row) {
		function at(n) {
			var r = n.getBoundingClientRect(), o = row.getBoundingClientRect();
			return { left: r.left - o.left, top: r.top - o.top, right: r.right - o.left, bottom: r.bottom - o.top };
		}
		var arrows = row.querySelectorAll('[aria-label^="Move "]');
		return {
			name: at(row.querySelector(".lpart-title")), grip: at(row.querySelector(".lgrip")), up: at(arrows[0]), down: at(arrows[1]),
			height: row.getBoundingClientRect().height, arrows: Array.from(arrows).filter(testPage.shows).length,
			upDisabled: arrows[0].getAttribute("aria-disabled") === "true", downDisabled: arrows[1].getAttribute("aria-disabled") === "true"
		};
	})`, &out)
	return out
}

func TestArrowsOfTheSelectedLayer(t *testing.T) {
	alongside(t)
	for _, size := range []struct{ width, height int }{{1150, 950}, {900, 600}} {
		t.Run(fmt.Sprint(size.width), func(t *testing.T) {
			p := open(t, screen{width: size.width, height: size.height, setup: object{"settings": object{"sideWidth": 480}}})
			p.openLayers()
			clicking(".lfoot .bsmall")(p)
			none := p.rows()
			for i, r := range none {
				if r.Arrows != 0 {
					t.Errorf("layer %d shows %d arrows while no layer is selected", i+1, r.Arrows)
				}
			}
			for n := 1; n <= len(none); n++ {
				p.selectLayer(n)
				for i, r := range p.rows() {
					want := 0
					if i == n-1 {
						want = 2
					}
					same(t, fmt.Sprintf("with layer %d selected, the arrows of layer %d", n, i+1), r.Arrows, want)
					if r.Name != none[i].Name || r.Height != none[i].Height {
						t.Errorf("with layer %d selected, layer %d moved from %v to %v", n, i+1, none[i], r)
					}
					if r.Up.Left < r.Grip.Right || r.Up.Right > r.Name.Left || r.Up.Bottom > r.Down.Top || r.Up.Left != r.Down.Left {
						t.Errorf("the arrows don't stand above each other between the grip and the name: %+v", r)
					}
					if r.Up.Right-r.Up.Left < 24 || r.Down.Top-r.Up.Top < 24 {
						t.Errorf("the arrows are too small or too close: %+v", r)
					}
					same(t, fmt.Sprintf("up of layer %d can't be used", i+1), r.UpDisabled, i == 0)
					same(t, fmt.Sprintf("down of layer %d can't be used", i+1), r.DownDisabled, i == len(none)-1)
				}
			}
		})
	}
}

func (p *page) selectedLayers() []string {
	p.t.Helper()
	var out []string
	p.js(`Array.from(document.querySelectorAll('.llayer .lpart-name[aria-pressed="true"] .lpart-title')).map(function (n) { return n.textContent; })`, &out)
	return out
}

func (p *page) lookOfLayer(n int) string {
	p.t.Helper()
	var out string
	p.js(`(function (s) { return s.backgroundColor + " " + s.borderTopColor; }(getComputedStyle(document.querySelector(`+text(p.t, layer(n))+`))))`, &out)
	return out
}

func TestRoomOfTheArrowsBelongsToTheName(t *testing.T) {
	alongside(t)
	names := []string{"Status light", "Highlight keys", "Ripple", "Wave"}
	for _, size := range []struct{ width, height int }{{1150, 950}, {900, 600}} {
		t.Run(fmt.Sprint(size.width), func(t *testing.T) {
			p := open(t, screen{width: size.width, height: size.height})
			p.openLayers()
			for _, n := range []int{3, 1, 4, 2} {
				p.pointAway()
				rest := p.lookOfLayer(n)
				p.hover(layer(n) + " .lpart-name")
				onName := p.lookOfLayer(n)
				for _, arrow := range []string{"up", "down"} {
					at := p.middle(layer(n) + ` [aria-label$=" ` + arrow + `"]`)
					p.pointAway()
					p.mouse("Moved", at, 0)
					p.forward(0)
					if onRoom := p.lookOfLayer(n); onRoom != onName || onRoom == rest {
						t.Errorf("layer %d looks like %s with the pointer in the room of the arrow %s, %s on the name and %s at rest", n, onRoom, arrow, onName, rest)
					}
				}
				at := p.middle(layer(n) + ` [aria-label$=" up"]`)
				p.mouse("Pressed", at, 1)
				p.mouse("Released", at, 1)
				p.forward(time.Second)
				same(t, fmt.Sprintf("the selected layer after a click in the empty room of layer %d", n), p.selectedLayers(), []string{names[n-1]})
			}
			p.click(layer(4) + " .lswitch")
			p.forward(time.Second)
			same(t, "the switch of a layer that isn't selected", p.attribute(layer(4)+" .lswitch", "aria-checked"), "false")
			same(t, "the selected layer after a click on another one's switch", p.selectedLayers(), []string{names[1]})
			p.js("document.querySelector("+text(t, layer(4))+`).scrollIntoView({ block: "center", behavior: "instant" })`, nil)
			p.dragAndDrop(layer(4)+" .larrows", layer(3), func() {})
			p.layersAre("after a drag by the empty room", "Status light, Highlight keys, Wave, Ripple")
		})
	}
}

func TestLayoutOfTheLayers(t *testing.T) {
	alongside(t)
	const longName = "Landing gear down and the cargo doors open"
	light := object{"fps": 0, "layers": []object{
		{"effect": "wave", "enabled": true, "keys": []string{}, "leds": []int{}, "settings": object{}},
		{"effect": "fixed", "enabled": true, "keys": []string{"W", "A", "S", "D"}, "leds": []int{30, 43, 44, 45}, "settings": object{"color": "#FF9A3D"}},
		{"effect": "state", "enabled": true, "keys": []string{}, "leds": []int{}, "settings": object{"name": longName, "color": "#3DDC84", "toggle": "LAlt+R"}},
	}}
	for _, theme := range themes {
		t.Run(theme, func(t *testing.T) {
			p := open(t, screen{theme: theme, setup: object{"settings": object{"sideWidth": 480}, "deviceLight": object{"light": light}}})
			p.openLayers()
			p.selectLayer(2)
			p.layoutInEverySize("layers " + theme)
			p.run("smallest", func(t *testing.T) {
				p.resize(900, 600)
				p.layout(t, "layers "+theme+" smallest")
				same(t, "the name of the status light on hover", p.attribute(layer(1)+" .lpart-text", "title"), longName)
			})
			p.run("no room", func(t *testing.T) {
				p.js(`document.querySelector(".llayers").style.width = "190px"`, nil)
				p.drawn()
				var name struct {
					High float64
					Cut  bool
					Ends string
				}
				p.js(`(function (n) {
					return { high: n.getBoundingClientRect().height, cut: n.scrollWidth > n.clientWidth, ends: getComputedStyle(n).textOverflow };
				}(document.querySelector(`+text(t, layer(2)+" .lpart-title")+`)))`, &name)
				if name.High > 24 || !name.Cut || name.Ends != "ellipsis" {
					t.Errorf("the name without room is %+v, want one line cut with an ellipsis", name)
				}
				same(t, "the whole name on hover", p.attribute(layer(2)+" .lpart-title", "title"), "Highlight keys")
			})
		})
	}
}
func (p *page) namesIn(selector string) []string {
	p.t.Helper()
	var out []string
	p.js(`Array.from(document.querySelectorAll(`+text(p.t, selector)+`)).filter(testPage.shows).map(function (n) { return n.getAttribute("aria-label") || n.textContent; })`, &out)
	return out
}

func TestLightingWhileCommanderRunsAndWhileItIsClosed(t *testing.T) {
	p := open(t, screen{})
	p.visitTab("kb7", "lighting")
	same(t, "the choice", p.namesIn(".ltools .seg:first-child button"), []string{"Commander running", "Commander closed"})
	same(t, "the names of the groups while it runs", p.namesIn(".ledit .lshows, .lshows .seg, .lshows .lcolor"), []string{})
	clicking(".ltools .seg:first-child button:nth-child(2)")(p)
	same(t, "the names of the choice and the color while it is closed", p.namesIn(".lshows .seg, .lshows .lcolor"), []string{"Lighting when Commander is closed", "Color when Commander is closed"})
	same(t, "the choices while it is closed", p.namesIn(".lshows .seg button"), []string{"This lighting without animation", "One color"})
}
func TestLightingWhileTheMouseIsInUseAndWhileItIsIdle(t *testing.T) {
	p := open(t, screen{})
	p.visitTab("g703", "g703:lighting")
	same(t, "the choice", p.namesIn(".ltools .seg:first-child button"), []string{"Mouse in use", "Mouse idle"})
	const note = "When the G703 is idle, it uses the lighting under Mouse idle. When you move it, the lighting under Mouse in use comes back. The G703 stores both times, so they work without Commander."
	same(t, "what the idle times do, while in use", p.say(".mpidle .note"), note)
	clicking(keyed("mp:sit:still"))(p)
	same(t, "what the idle times do, while idle", p.say(".mpidle .note"), note)
	same(t, "the name of the choices while idle", p.namesIn(`.ltools .seg:nth-child(2)`), []string{"Mouse idle"})
	same(t, "the choices while idle", p.namesIn(".ltools .seg:nth-child(2) button"), []string{"Dimmed", "Different lighting", "Off"})
}
