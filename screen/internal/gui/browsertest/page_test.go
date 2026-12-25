// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/gui"
)

type object = map[string]any

type screen struct {
	width, height int
	theme         string
	setup         object
	state         string
	named         bool
	oldButtons    bool
	alone         bool
	before        string
	plans         map[string]object
}

type page struct {
	t       testing.TB
	pipe    *pipe
	session string
	loaded  chan struct{}
	from    int
	dragged chan json.RawMessage
	track   *track

	mu     sync.Mutex
	errors []string
}

var (
	pagesAtOnce = make(chan struct{}, max(pagesInABrowser, runtime.NumCPU()*3/4))
	withAPage   sync.Map
	besides     sync.Map
)

func alongside(t testing.TB) {
	test, ok := t.(*testing.T)
	if !ok || strings.Contains(t.Name(), "/") {
		return
	}
	if _, already := besides.LoadOrStore(test, true); !already {
		test.Parallel()
	}
}

func waitForRoom(t testing.TB) {
	for name := t.Name(); name != "."; name = path.Dir(name) {
		if _, has := withAPage.Load(name); has {
			return
		}
	}
	pagesAtOnce <- struct{}{}
	withAPage.Store(t.Name(), true)
	t.Cleanup(func() {
		withAPage.Delete(t.Name())
		<-pagesAtOnce
	})
}

func openPage(t testing.TB, s screen) *page {
	t.Helper()
	if !s.alone {
		alongside(t)
	}
	waitForRoom(t)
	b := browserWithRoom(t)
	p := &page{t: t, pipe: b.pipe, loaded: make(chan struct{}, 1), dragged: make(chan json.RawMessage, 1), track: trackOf(t)}
	var made struct {
		Context string `json:"browserContextId"`
		Target  string `json:"targetId"`
		Session string `json:"sessionId"`
	}
	onBrowser := func(method string, params any) {
		t.Helper()
		if err := b.call("", method, params, &made); err != nil {
			t.Fatal(err)
		}
	}
	onBrowser("Target.createBrowserContext", object{})
	t.Cleanup(func() { b.call("", "Target.disposeBrowserContext", object{"browserContextId": made.Context}, nil) })
	onBrowser("Target.createTarget", object{"url": "about:blank", "browserContextId": made.Context, "width": s.width, "height": s.height})
	onBrowser("Target.attachToTarget", object{"targetId": made.Target, "flatten": true})
	p.session = made.Session
	b.listen(p.session, p.heard)
	t.Cleanup(func() {
		p.forward(0)
		p.endTrack()
		p.noErrors(t)
		b.listen(p.session, nil)
	})

	for _, domain := range []string{"Page", "Runtime", "Log", "Inspector"} {
		p.do(domain+".enable", object{})
	}
	p.do("Fetch.enable", object{"patterns": []object{{"urlPattern": "*"}}})
	p.do("Emulation.setDeviceMetricsOverride", object{"width": s.width, "height": s.height, "deviceScaleFactor": 1, "mobile": false})
	p.do("Emulation.setFocusEmulationEnabled", object{"enabled": true})
	p.do("Emulation.setTimezoneOverride", object{"timezoneId": "UTC"})
	p.do("Emulation.setLocaleOverride", object{"locale": "en-US"})
	p.do("Emulation.setEmulatedMedia", object{"features": []object{{"name": "prefers-reduced-motion", "value": "reduce"}}})
	p.do("Page.addScriptToEvaluateOnNewDocument", object{"source": standIn(t, s)})
	if p.track != nil {
		p.do("Page.addScriptToEvaluateOnNewDocument", object{"source": read(t, filepath.Join("testdata", "look.js"))})
		p.watchReached()
	}
	p.do("Page.navigate", object{"url": gui.AppOrigin + "/"})
	select {
	case <-p.loaded:
	case <-b.ended:
		t.Fatal("the browser ended while the window loaded")
	case <-time.After(answerTime):
		t.Fatal("the window did not load")
	}
	p.forward(time.Second)
	return p
}

func standIn(t testing.TB, s screen) string {
	t.Helper()
	answers := map[string]json.RawMessage{}
	names, err := filepath.Glob(filepath.Join("testdata", "answers", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		answers[strings.TrimSuffix(filepath.Base(name), ".json")] = json.RawMessage(read(t, name))
	}
	setup := object{}
	for name, change := range s.setup {
		setup[name] = change
	}
	if s.theme != "" {
		setup["settings"] = with(setup["settings"], "theme", s.theme)
	}
	plans := map[string][]object{}
	for call, plan := range s.plans {
		plans[call] = []object{plan}
	}
	state := s.state
	if state == "" {
		state = calm
	}
	return strings.Join([]string{
		"window.testAnswers = " + text(t, answers) + ";",
		"window.testSetup = " + text(t, setup) + ";",
		"window.testStates = " + text(t, states(t, s.named)) + ";",
		"window.testPlans = " + text(t, plans) + ";",
		"window.testState = " + text(t, state) + ";",
		"window.CommanderOldButtons = " + text(t, s.oldButtons) + ";",
		read(t, filepath.Join("testdata", "clock.js")),
		read(t, filepath.Join("testdata", "icons.js")),
		read(t, filepath.Join("testdata", "standin.js")),
		read(t, filepath.Join("testdata", "seen.js")),
		read(t, filepath.Join("testdata", "layout.js")),
		read(t, filepath.Join("testdata", "contrast.js")),
		read(t, filepath.Join("testdata", "spacing.js")),
		s.before,
	}, "\n")
}

const calm = "running"

func states(t testing.TB, named bool) map[string]json.RawMessage {
	t.Helper()
	var all map[string]struct{ Product, Named json.RawMessage }
	if err := json.Unmarshal([]byte(read(t, filepath.Join("testdata", "states.json"))), &all); err != nil {
		t.Fatal(err)
	}
	out := map[string]json.RawMessage{}
	for name, s := range all {
		if out[name] = s.Product; named {
			out[name] = s.Named
		}
	}
	return out
}

func with(change any, key string, value any) object {
	out := object{}
	if old, ok := change.(object); ok {
		for k, v := range old {
			out[k] = v
		}
	}
	out[key] = value
	return out
}

func read(t testing.TB, name string) string {
	t.Helper()
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func text(t testing.TB, v any) string {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func (p *page) do(method string, params any) {
	p.t.Helper()
	if err := p.pipe.call(p.session, method, params, nil); err != nil {
		p.t.Fatal(err)
	}
}

func (p *page) heard(m message) {
	var e struct {
		RequestID string `json:"requestId"`
		Request   struct {
			URL string `json:"url"`
		} `json:"request"`
		Exception exception `json:"exceptionDetails"`
		Type      string    `json:"type"`
		Args      []struct {
			Value       any    `json:"value"`
			Description string `json:"description"`
		} `json:"args"`
		Entry struct {
			Level string `json:"level"`
			Text  string `json:"text"`
			URL   string `json:"url"`
		} `json:"entry"`
		Message string          `json:"message"`
		Data    json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(m.Params, &e); err != nil {
		p.note("reading %s: %v", m.Method, err)
		return
	}
	switch m.Method {
	case "Fetch.requestPaused":
		go p.serve(e.RequestID, e.Request.URL)
	case "Input.dragIntercepted":
		p.dragged <- e.Data
	case "Page.loadEventFired":
		select {
		case p.loaded <- struct{}{}:
		default:
		}
	case "Page.javascriptDialogOpening":
		p.note("a dialog of the browser: %s", e.Message)
		go p.pipe.call(p.session, "Page.handleJavaScriptDialog", object{"accept": false}, nil)
	case "Runtime.exceptionThrown":
		p.note("%s", e.Exception)
	case "Runtime.consoleAPICalled":
		if e.Type != "error" && e.Type != "assert" {
			return
		}
		var said []string
		for _, a := range e.Args {
			if a.Description != "" {
				said = append(said, a.Description)
			} else {
				said = append(said, fmt.Sprint(a.Value))
			}
		}
		p.note("console.%s: %s", e.Type, strings.Join(said, " "))
	case "Log.entryAdded":
		if e.Entry.Level == "error" {
			p.note("%s %s", e.Entry.Text, e.Entry.URL)
		}
	case "Inspector.targetCrashed":
		p.note("the page crashed")
	}
}

func (p *page) note(format string, args ...any) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.errors = append(p.errors, fmt.Sprintf(format, args...))
}

func (p *page) takeErrors() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := p.errors
	p.errors = nil
	return out
}

func (p *page) noErrors(t testing.TB) {
	t.Helper()
	for _, e := range p.takeErrors() {
		t.Errorf("an error in the console: %s", e)
	}
}

func (p *page) serve(request, address string) {
	status, kind, body := p.track.web().resource(address)
	if u, err := url.Parse(address); status == 404 && err == nil {
		switch u.Path {
		case "/start.css":
			status, kind, body = 200, "text/css; charset=utf-8", gui.StartCSS(0)
		case "/favicon.ico":
			status, body = 204, nil
		}
	}
	p.pipe.call(p.session, "Fetch.fulfillRequest", object{
		"requestId": request, "responseCode": status, "body": body,
		"responseHeaders": []object{
			{"name": "Content-Type", "value": kind},
			{"name": "Cache-Control", "value": "no-store"},
			{"name": "X-Content-Type-Options", "value": "nosniff"},
		},
	}, nil)
}

type exception struct {
	Text      string `json:"text"`
	URL       string `json:"url"`
	Line      int    `json:"lineNumber"`
	Exception struct {
		Description string `json:"description"`
		Value       any    `json:"value"`
	} `json:"exception"`
}

func (e exception) String() string {
	what := e.Exception.Description
	if what == "" {
		what = fmt.Sprint(e.Exception.Value)
	}
	return fmt.Sprintf("%s %s (%s:%d)", e.Text, what, e.URL, e.Line+1)
}

func (p *page) js(script string, out any) {
	p.t.Helper()
	var answer struct {
		Result struct {
			Value json.RawMessage `json:"value"`
		} `json:"result"`
		Exception *exception `json:"exceptionDetails"`
	}
	params := object{"expression": script, "awaitPromise": true, "returnByValue": true}
	if err := p.pipe.call(p.session, "Runtime.evaluate", params, &answer); err != nil {
		p.t.Fatal(err)
	}
	if answer.Exception != nil {
		p.t.Fatalf("%s: %s", script, answer.Exception)
	}
	if out == nil {
		return
	}
	if err := json.Unmarshal(answer.Result.Value, out); err != nil {
		p.t.Fatalf("%s: %v", script, err)
	}
}

func (p *page) forward(d time.Duration) {
	p.t.Helper()
	p.js(fmt.Sprintf("testClock.forward(%d)", d.Milliseconds()), nil)
	p.look()
}

func (p *page) click(selector string) {
	p.t.Helper()
	var at struct {
		Found bool    `json:"found"`
		Over  string  `json:"over"`
		X     float64 `json:"x"`
		Y     float64 `json:"y"`
	}
	p.js(`(function (n) {
		if (!n) { return { found: false }; }
		n.scrollIntoView({ block: "nearest", inline: "nearest", behavior: "instant" });
		var r = n.getBoundingClientRect();
		var x = r.left + r.width / 2, y = r.top + r.height / 2;
		var hit = document.elementFromPoint(x, y);
		return { found: true, x: x, y: y, over: hit && n.contains(hit) ? "" : hit ? hit.outerHTML.slice(0, 200) : "nothing" };
	}(document.querySelector(`+text(p.t, selector)+`)))`, &at)
	if !at.Found {
		p.t.Fatalf("there is no %s", selector)
	}
	if at.Over != "" {
		p.t.Fatalf("%s can't be clicked: at its middle is %s", selector, at.Over)
	}
	for _, kind := range []string{"mouseMoved", "mousePressed", "mouseReleased"} {
		params := object{"type": kind, "x": at.X, "y": at.Y}
		if kind != "mouseMoved" {
			params["button"], params["clickCount"] = "left", 1
		}
		p.do("Input.dispatchMouseEvent", params)
	}
}

func (p *page) write(selector, words string) {
	p.t.Helper()
	p.click(selector)
	p.do("Input.insertText", object{"text": words})
}

type made struct {
	Call string          `json:"call"`
	Args json.RawMessage `json:"args"`
}

func (p *page) calls() []made {
	p.t.Helper()
	var out []made
	p.js("standIn.calls", &out)
	return out
}

func (p *page) next(call string, plan object) {
	p.t.Helper()
	p.js(fmt.Sprintf("standIn.next(%s, %s)", text(p.t, call), text(p.t, plan)), nil)
}
