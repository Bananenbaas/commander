// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestErrorsInTheConsoleAreSeen(t *testing.T) {
	p := openPage(t, screen{width: 900, height: 760})
	for name, c := range byName(map[string]struct{ script, want string }{
		"thrown in a timer": {`setTimeout(function () { throw new Error("late trouble"); }, 5), 0`, "late trouble"},
		"thrown on a click": {`document.body.addEventListener("click", function () { throw new Error("click trouble"); }, { once: true }), document.body.click()`, "click trouble"},
		"a lost promise":    {`Promise.reject(new Error("lost trouble")), 0`, "lost trouble"},
		"said":              {`console.error("said trouble")`, "said trouble"},
		"refused script":    {`document.head.appendChild(Object.assign(document.createElement("script"), { textContent: "1" })), 0`, "Content Security Policy"},
		"missing file":      {`document.body.appendChild(Object.assign(new Image(), { src: "missing.png" })), 0`, "404"},
		"elsewhere":         {`document.body.appendChild(Object.assign(new Image(), { src: "https://example.invalid/a.png" })), 0`, "Content Security Policy"},
		"unknown call":      {`chrome.webview.postMessage(JSON.stringify({ id: 9999, call: "noSuchCall" }))`, "noSuchCall"},
	}) {
		t.Run(name, func(t *testing.T) {
			p.js(c.script, nil)
			var seen []string
			for end := time.Now().Add(5 * time.Second); time.Now().Before(end) && !strings.Contains(strings.Join(seen, "\n"), c.want); {
				p.forward(10 * time.Millisecond)
				seen = append(seen, p.takeErrors()...)
			}
			if !strings.Contains(strings.Join(seen, "\n"), c.want) {
				t.Errorf("seen: %q", seen)
			}
		})
	}
}

func TestEverySaveIsNoted(t *testing.T) {
	p := openPage(t, screen{width: 1440, height: 900})
	before := len(p.calls())
	p.editShortName("ST")
	p.click(saveButton)
	p.forward(time.Second)
	var names []string
	for _, c := range p.calls()[before:] {
		if strings.HasPrefix(c.Call, "__") {
			continue
		}
		names = append(names, c.Call)
		if c.Call != "saveGameProfile" {
			continue
		}
		var args struct{ ID, ShortName, Program string }
		if err := json.Unmarshal(c.Args, &args); err != nil {
			t.Fatal(err)
		}
		if args.ID != "profiles/space-trader.toml" || args.ShortName != "ST" || args.Program != "SpaceTrader.exe" {
			t.Errorf("the save has %s", c.Args)
		}
	}
	if got := strings.Join(names, " "); !strings.HasSuffix(got, " saveBegin saveGameProfile gameProfile saveEnd") {
		t.Errorf("the calls are %s", got)
	}
	if first := p.calls()[0]; first.Call != "__theme" || string(first.Args) != `"dark"` && string(first.Args) != `"light"` {
		t.Errorf("the first call is %s %s", first.Call, first.Args)
	}
	if !p.saved() {
		t.Error("the change is still unsaved")
	}
}

func TestASaveSucceedsFailsWaitsOrIsLate(t *testing.T) {
	alongside(t)
	const call = "saveGameProfile"
	for name, c := range byName(map[string]struct {
		plan object
		then func(*testing.T, *page)
	}{
		"refused": {object{"file": "save.failed"}, func(t *testing.T, p *page) {
			p.forward(time.Second)
			if got := p.shown().Errors; p.saved() || len(got) != 1 || !strings.Contains(got[0], "The drive is full.") {
				t.Errorf("saved %v, errors %q", p.saved(), got)
			}
		}},
		"error": {object{"error": "saveGameProfile: something broke"}, func(t *testing.T, p *page) {
			p.forward(time.Second)
			if got := p.shown().Errors; p.saved() || len(got) != 1 || !strings.Contains(got[0], "Something broke.") {
				t.Errorf("saved %v, errors %q", p.saved(), got)
			}
		}},
		"waits": {object{"wait": true}, func(t *testing.T, p *page) {
			p.forward(time.Minute)
			if p.saved() {
				t.Error("saved without an answer")
			}
			var released int
			if p.js(`standIn.release("`+call+`")`, &released); released != 1 {
				t.Errorf("%d calls waited", released)
			}
			p.forward(time.Second)
			if !p.saved() {
				t.Error("the answer did not end the save")
			}
		}},
		"late": {object{"after": 5000}, func(t *testing.T, p *page) {
			p.forward(4900 * time.Millisecond)
			if p.saved() {
				t.Error("saved before the answer")
			}
			p.forward(200 * time.Millisecond)
			if !p.saved() {
				t.Error("the late answer did not end the save")
			}
		}},
	}) {
		t.Run(name, func(t *testing.T) {
			p := openPage(t, screen{width: 1440, height: 900})
			p.next(call, c.plan)
			p.editShortName("ST")
			p.click(saveButton)
			c.then(t, p)
		})
	}
}

func TestTheClockIsTheTestsOwn(t *testing.T) {
	p := openPage(t, screen{width: 900, height: 760})
	var times []int64
	began := time.Now()
	p.js(`(function () {
		window.ticks = [Date.now()];
		setTimeout(function (more) { ticks.push(Date.now() + more); }, 20000, 1);
		var every = setInterval(function () {
			ticks.push(new Date().getTime());
			if (ticks.length > 4) { clearInterval(every); }
		}, 9000);
		clearTimeout(setTimeout(function () { ticks.push(0); }, 1));
	}())`, nil)
	p.forward(time.Hour)
	p.js("ticks", &times)
	for i := len(times) - 1; i >= 0; i-- {
		times[i] -= times[0]
	}
	if got := text(t, times); got != "[0,9000,18000,20001,27000]" {
		t.Errorf("the timers ran at %s", got)
	}
	if took := time.Since(began); took > 30*time.Second {
		t.Errorf("an hour took %v", took)
	}
}

const saveButton = `[data-key="save:all"]`

func (p *page) editShortName(name string) {
	p.t.Helper()
	p.click(`#nav [data-key="nav:game:profiles/space-trader.toml"]`)
	p.forward(time.Second)
	p.write("#gp-short", name)
	p.forward(time.Second)
	if p.saved() {
		p.t.Fatal("the change does not show as unsaved")
	}
}

func (p *page) saved() bool {
	p.t.Helper()
	var hidden bool
	p.js(`(function (b) { return !b || b.getClientRects().length === 0; }(document.querySelector('`+saveButton+`')))`, &hidden)
	return hidden
}
