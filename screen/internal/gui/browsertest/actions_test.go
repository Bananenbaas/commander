// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"cmp"
	"encoding/json"
	"fmt"
	"iter"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

type seen struct {
	Page     string            `json:"page"`
	Tab      string            `json:"tab"`
	Focus    string            `json:"focus"`
	Status   string            `json:"status"`
	Foot     string            `json:"foot"`
	Dot      string            `json:"dot"`
	Marks    map[string]string `json:"marks"`
	Dialogs  []string          `json:"dialogs"`
	Notices  []string          `json:"notices"`
	Errors   []string          `json:"errors"`
	Problems []string          `json:"problems"`
	Bar      string            `json:"bar"`
	Saved    string            `json:"saved"`
	Tip      string            `json:"tip"`
	Busy     []string          `json:"busy"`
	Nav      []string          `json:"nav"`
	Side     int               `json:"side"`
}

func (p *page) seen() seen {
	p.t.Helper()
	var out seen
	p.js("testPage.seen()", &out)
	return out
}

func (s seen) dialog() string { return strings.Join(s.Dialogs, " + ") }

func same(t testing.TB, what string, got, want any) {
	t.Helper()
	if g, w := reflect.ValueOf(got), reflect.ValueOf(want); g.Kind() == reflect.Slice && g.Len() == 0 && w.Len() == 0 {
		return
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s:\n got %q\nwant %q", what, got, want)
	}
}

func (p *page) dialog(when, want string) {
	p.t.Helper()
	same(p.t, "the dialog "+when, p.seen().dialog(), want)
}

func (p *page) focus(when, want string) {
	p.t.Helper()
	same(p.t, "the focus "+when, p.seen().Focus, want)
}

func (p *page) say(selector string) string {
	p.t.Helper()
	var out string
	p.js("testPage.say(document.querySelector("+text(p.t, selector)+"))", &out)
	return out
}

func (p *page) become(state string) {
	p.t.Helper()
	p.js("standIn.become("+text(p.t, state)+")", nil)
	p.forward(0)
}

func (p *page) release(call string, want int) {
	p.t.Helper()
	var released int
	if p.js("standIn.release("+text(p.t, call)+")", &released); released != want {
		p.t.Errorf("%d calls of %s waited, want %d", released, call, want)
	}
	p.forward(0)
}

func (p *page) asked(names ...string) []string {
	p.t.Helper()
	out := []string{}
	for _, c := range p.calls()[p.from:] {
		if slices.Contains(names, c.Call) {
			out = append(out, strings.TrimSuffix(c.Call+" "+string(c.Args), " null"))
		}
	}
	return out
}

func (p *page) fromNow() {
	p.t.Helper()
	p.from = len(p.calls())
}

func (p *page) visitTab(page, tab string) {
	p.t.Helper()
	p.click(`#nav [data-key="nav:` + page + `"]`)
	p.forward(time.Second)
	if tab != "" {
		p.click(keyed("tab:" + tab))
		p.forward(time.Second)
	}
}

func keyed(key string) string { return `[data-key="` + key + `"]` }

const (
	dialogGo     = "dialog[open] button:nth-of-type(1)"
	dialogCancel = "dialog[open] button:nth-of-type(2)"
)

type point struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

func (p *page) middle(selector string) point {
	p.t.Helper()
	var at point
	p.js(`(function (n) {
		n.scrollIntoView({ block: "nearest", inline: "nearest", behavior: "instant" });
		var r = n.getBoundingClientRect();
		return { x: r.left + r.width / 2, y: r.top + r.height / 2 };
	}(document.querySelector(`+text(p.t, selector)+`)))`, &at)
	return at
}

func (p *page) mouse(kind string, at point, clicks int) {
	p.t.Helper()
	params := object{"type": "mouse" + kind, "x": at.X, "y": at.Y}
	if clicks > 0 {
		params["button"], params["buttons"], params["clickCount"] = "left", 1, clicks
	}
	p.do("Input.dispatchMouseEvent", params)
}

func (p *page) hover(selector string) {
	p.t.Helper()
	p.mouse("Moved", p.middle(selector), 0)
	p.forward(0)
}

func (p *page) pointAway() {
	p.t.Helper()
	p.mouse("Moved", point{X: 700, Y: 4}, 0)
	p.forward(0)
}

func (p *page) drag(selector string, by float64, end func()) {
	p.t.Helper()
	at := p.middle(selector)
	p.mouse("Moved", at, 0)
	p.mouse("Pressed", at, 1)
	at.X += by / 2
	p.mouse("Moved", at, 1)
	at.X += by / 2
	p.mouse("Moved", at, 1)
	p.forward(0)
	end()
	p.mouse("Released", at, 1)
	p.forward(0)
}

var keyCodes = map[string]int{
	"Tab": 9, "Enter": 13, "Escape": 27, " ": 32, "End": 35, "Home": 36, "ArrowLeft": 37, "ArrowUp": 38, "ArrowRight": 39, "ArrowDown": 40, "s": 83,
	"Delete": 46, "c": 67, "v": 86, "z": 90, "ContextMenu": 93, "F10": 121,
}

const (
	withCtrl  = 2
	withShift = 8
)

func (p *page) press(key string, modifiers int) {
	p.t.Helper()
	p.keyDown(key, modifiers)
	p.keyUp(key, modifiers)
}

func (p *page) keyDown(key string, modifiers int) {
	p.t.Helper()
	params := object{"type": "rawKeyDown", "key": key, "code": key, "windowsVirtualKeyCode": keyCodes[key], "modifiers": modifiers}
	if key == "Enter" {
		params["type"], params["text"] = "keyDown", "\r"
	}
	p.do("Input.dispatchKeyEvent", params)
	p.forward(0)
}

func (p *page) keyUp(key string, modifiers int) {
	p.t.Helper()
	p.do("Input.dispatchKeyEvent", object{"type": "keyUp", "key": key, "code": key, "windowsVirtualKeyCode": keyCodes[key], "modifiers": modifiers})
	p.forward(0)
}

func (p *page) setFocus(selector string) {
	p.t.Helper()
	var has bool
	if p.js("(function (n) { n.focus(); return document.activeElement === n; }(document.querySelector("+text(p.t, selector)+")))", &has); !has {
		p.t.Fatalf("%s does not take the focus", selector)
	}
}

func changes(t testing.TB, names ...string) object {
	t.Helper()
	var all map[string]map[string]object
	if err := json.Unmarshal([]byte(read(t, "testdata/changes.json")), &all); err != nil {
		t.Fatal(err)
	}
	out := object{}
	for _, name := range names {
		if all[name] == nil {
			t.Fatalf("there is no change %q", name)
		}
		for answer, change := range byName(all[name]) {
			for key, v := range byName(change) {
				out[answer] = with(out[answer], key, v)
			}
		}
	}
	return out
}

func open(t testing.TB, s screen) *page {
	t.Helper()
	if s.width == 0 {
		s.width, s.height = 1440, 900
	}
	if s.theme == "" {
		s.theme = "dark"
	}
	return openPage(t, s)
}

func each[T any](t *testing.T, cases map[string]T, check func(*testing.T, T)) {
	t.Helper()
	alongside(t)
	for name, c := range byName(cases) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			check(t, c)
		})
	}
}

func byName[K cmp.Ordered, T any](all map[K]T) iter.Seq2[K, T] {
	return func(yield func(K, T) bool) {
		for _, name := range slices.Sorted(maps.Keys(all)) {
			if !yield(name, all[name]) {
				return
			}
		}
	}
}

func ms(n int) time.Duration { return time.Duration(n) * time.Millisecond }

func quoted(name string, args object) string {
	data, err := json.Marshal(args)
	if err != nil {
		panic(err)
	}
	return fmt.Sprintf("%s %s", name, data)
}
