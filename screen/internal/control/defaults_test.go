// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/defaults"
	"github.com/Bananenbaas/commander/screen/internal/run"
	"github.com/Bananenbaas/commander/screen/internal/supervisor"
)

// defaultsCalls are the six calls for the defaults; the last five hand a
// request to Commander.
var defaultsCalls = []string{"defaults", "restoreDefaults", "putProfilesBack", "keepAsIs", "saveDefaultsAgain", "factoryReset"}

// defaultsService is a Service whose fake has factory defaults saved on
// 29 November 2026, and counts the reloads and applies it is asked for.
func defaultsService(t *testing.T) (*Service, *fake, *counts) {
	t.Helper()
	f := &fake{
		info:   defaults.Info{Taken: time.Date(2026, 11, 29, 17, 11, 0, 0, time.Local), Kind: defaults.KindFactory},
		infoOK: true,
	}
	c := &counts{}
	d := f.deps(writeFolder(t))
	d.Reload = func() { c.reload++ }
	d.Apply = func() { c.apply++ }
	return newService(t, d), f, c
}

func TestDefaultsCall(t *testing.T) {
	s, _, _ := defaultsService(t)
	s.SetState(running)
	got := call(t, s, "defaults", `{"device":"kb7"}`)
	want := map[string]any{
		"device": "kb7", "exists": true, "taken": "2026-11-29", "kind": "factory",
		"rest": false, "restKind": "", "changed": false, "busy": false,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %v\nwant %v", got, want)
	}
}

func TestDefaultsCallWithoutASnapshot(t *testing.T) {
	s, f, _ := defaultsService(t)
	f.info, f.infoOK = defaults.Info{}, false
	got := call(t, s, "defaults", `{"device":"kb7"}`)
	if got["exists"] != false || got["taken"] != "" || got["kind"] != "" || got["device"] != "kb7" {
		t.Errorf("got %v, want no defaults", got)
	}
}

func TestDefaultsCallBuiltin(t *testing.T) {
	s, f, _ := defaultsService(t)
	f.info = defaults.Info{Kind: defaults.KindBuiltin}
	got := call(t, s, "defaults", `{"device":"kb7"}`)
	if got["exists"] != true || got["taken"] != "" || got["kind"] != "builtin" {
		t.Errorf("got %v, want the builtin defaults without a date", got)
	}
}

func TestDefaultsCallReportsAFailure(t *testing.T) {
	s, f, _ := defaultsService(t)
	f.infoErr = errors.New("defaults.toml: line 2: bad key")
	_, err := s.Handle(context.Background(), "defaults", nil)
	if err == nil || !strings.HasPrefix(err.Error(), "defaults: ") || !strings.Contains(err.Error(), "bad key") {
		t.Errorf("err = %v, want the failure of reading the defaults", err)
	}
}

func TestDefaultsCallCarriesRestAndChanged(t *testing.T) {
	s, _, _ := defaultsService(t)
	none := run.Status{Profile: -1}
	cases := []struct {
		st                  supervisor.State
		rest, changed, busy bool
	}{
		{running, false, false, false},
		{supervisor.State{Phase: supervisor.Resting, Run: none, Rest: true}, true, false, false},
		{supervisor.State{Phase: supervisor.Running, Run: none, Changed: true}, false, true, false},
		{supervisor.State{Phase: supervisor.Applying, Run: none}, false, false, true},
		{supervisor.State{Phase: supervisor.Applying, Run: none, Rest: true, Changed: true}, true, true, true},
	}
	for _, c := range cases {
		s.SetState(c.st)
		got := call(t, s, "defaults", "")
		if got["rest"] != c.rest || got["changed"] != c.changed || got["busy"] != c.busy {
			t.Errorf("%+v: got %v, want rest %v, changed %v, busy %v", c.st, got, c.rest, c.changed, c.busy)
		}
	}
}

func TestDefaultsRequests(t *testing.T) {
	want := map[string]requests{
		"restoreDefaults":   {restoreDefaults: 1},
		"putProfilesBack":   {putProfilesBack: 1},
		"keepAsIs":          {keepAsIs: 1},
		"saveDefaultsAgain": {saveAgain: 1},
		"factoryReset":      {factoryReset: 1},
	}
	for _, name := range defaultsCalls[1:] {
		s, f, c := defaultsService(t)
		got := call(t, s, name, withConfirmed(name, `{"device":"kb7"}`))
		if !reflect.DeepEqual(got, map[string]any{"ok": true}) {
			t.Errorf("%s: got %v, want ok", name, got)
		}
		if f.asked != want[name] {
			t.Errorf("%s: asked %+v, want %+v", name, f.asked, want[name])
		}
		if *c != (counts{}) {
			t.Errorf("%s: %+v, want no reload and no apply", name, *c)
		}
	}
}

func TestDefaultsCallsRefuseAnotherDevice(t *testing.T) {
	for _, name := range defaultsCalls {
		s, f, _ := defaultsService(t)
		for _, args := range []string{`{"device":"displaypad"}`, `{"device":""}`, `{"device":7}`, `x`} {
			_, err := s.Handle(context.Background(), name, json.RawMessage(args))
			if err == nil || !strings.HasPrefix(err.Error(), name+": ") {
				t.Errorf("%s %s: err = %v, want an error naming the call", name, args, err)
			}
		}
		_, err := s.Handle(context.Background(), name, json.RawMessage(`{"device":"displaypad"}`))
		if want := name + `: unknown device "displaypad"`; err == nil || err.Error() != want {
			t.Errorf("%s: err = %v, want %s", name, err, want)
		}
		if f.asked != (requests{}) {
			t.Errorf("%s: asked %+v for another device", name, f.asked)
		}
		for _, args := range []string{"", `{}`, `null`, `{"device":"kb7"}`} {
			var raw json.RawMessage
			if args != "" {
				raw = json.RawMessage(args)
			}
			if name == "factoryReset" {
				raw = json.RawMessage(withConfirmed(name, args))
			}
			if _, err := s.Handle(context.Background(), name, raw); err != nil {
				t.Errorf("%s %q: %v", name, args, err)
			}
		}
	}
}

// withConfirmed is args with "confirmed": true for the factory reset, which
// the window's question sets; the other calls get args as they are.
func withConfirmed(name, args string) string {
	if name != "factoryReset" {
		return args
	}
	m := map[string]any{}
	if args != "" {
		json.Unmarshal([]byte(args), &m)
		if m == nil {
			m = map[string]any{}
		}
	}
	m["confirmed"] = true
	b, _ := json.Marshal(m)
	return string(b)
}

// The factory reset is asked only from the window's question: a call
// without confirmed, or with it false, is refused and asks nothing.
func TestFactoryResetNeedsTheQuestion(t *testing.T) {
	for _, args := range []string{"", `{}`, `null`, `{"device":"kb7"}`, `{"device":"kb7","confirmed":false}`, `{"confirmed":"yes"}`} {
		s, f, _ := defaultsService(t)
		var raw json.RawMessage
		if args != "" {
			raw = json.RawMessage(args)
		}
		_, err := s.Handle(context.Background(), "factoryReset", raw)
		if err == nil || !strings.HasPrefix(err.Error(), "factoryReset: ") {
			t.Errorf("%q: err = %v, want a refusal naming the call", args, err)
		}
		if f.asked.factoryReset != 0 {
			t.Errorf("%q: the factory reset was asked %d times", args, f.asked.factoryReset)
		}
	}
	s, _, _ := defaultsService(t)
	_, err := s.Handle(context.Background(), "factoryReset", json.RawMessage(`{"device":"kb7"}`))
	if want := "factoryReset: not confirmed in the window's question"; err == nil || err.Error() != want {
		t.Errorf("err = %v, want %s", err, want)
	}
	s, f, _ := defaultsService(t)
	if got := call(t, s, "factoryReset", `{"device":"kb7","confirmed":true}`); !reflect.DeepEqual(got, map[string]any{"ok": true}) || f.asked.factoryReset != 1 {
		t.Errorf("confirmed: got %v, asked %d, want ok and one request", got, f.asked.factoryReset)
	}
}

func TestDefaultsCallsWithoutCommander(t *testing.T) {
	d := (&fake{}).deps(writeFolder(t))
	d.DefaultsInfo, d.RestoreDefaults, d.PutProfilesBack, d.KeepAsIs, d.SaveDefaultsAgain = nil, nil, nil, nil, nil
	d.FactoryReset = nil
	s := newService(t, d)
	want := map[string]any{"ok": false, "error": "Not available."}
	for _, name := range defaultsCalls {
		if got := call(t, s, name, withConfirmed(name, `{"device":"kb7"}`)); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %v, want %v", name, got, want)
		}
	}
}
