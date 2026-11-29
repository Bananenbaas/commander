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

	"github.com/Bananenbaas/commander/screen/internal/run"
	"github.com/Bananenbaas/commander/screen/internal/standard"
	"github.com/Bananenbaas/commander/screen/internal/supervisor"
)

// standardCalls are the five calls for the standard; the last four hand a
// request to Commander.
var standardCalls = []string{"standard", "toStandard", "backOn", "keepAsIs", "retakeStandard"}

// standardService is a Service whose fake has a factory standard taken on
// 29 November 2026, and counts the reloads and applies it is asked for.
func standardService(t *testing.T) (*Service, *fake, *counts) {
	t.Helper()
	f := &fake{
		info:   standard.Info{Taken: time.Date(2026, 11, 29, 17, 11, 0, 0, time.Local), Kind: standard.KindFactory},
		infoOK: true,
	}
	c := &counts{}
	d := f.deps(writeFolder(t))
	d.Reload = func() { c.reload++ }
	d.Apply = func() { c.apply++ }
	return newService(t, d), f, c
}

func TestStandardCall(t *testing.T) {
	s, _, _ := standardService(t)
	s.SetState(running)
	got := call(t, s, "standard", `{"device":"kb7"}`)
	want := map[string]any{
		"device": "kb7", "exists": true, "taken": "2026-11-29", "kind": "factory",
		"rest": false, "changed": false, "busy": false,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %v\nwant %v", got, want)
	}
}

func TestStandardCallWithoutASnapshot(t *testing.T) {
	s, f, _ := standardService(t)
	f.info, f.infoOK = standard.Info{}, false
	got := call(t, s, "standard", `{"device":"kb7"}`)
	if got["exists"] != false || got["taken"] != "" || got["kind"] != "" || got["device"] != "kb7" {
		t.Errorf("got %v, want no standard", got)
	}
}

func TestStandardCallBuiltin(t *testing.T) {
	s, f, _ := standardService(t)
	f.info = standard.Info{Kind: standard.KindBuiltin}
	got := call(t, s, "standard", `{"device":"kb7"}`)
	if got["exists"] != true || got["taken"] != "" || got["kind"] != "builtin" {
		t.Errorf("got %v, want the builtin standard without a date", got)
	}
}

func TestStandardCallReportsAFailure(t *testing.T) {
	s, f, _ := standardService(t)
	f.infoErr = errors.New("standard.toml: line 2: bad key")
	_, err := s.Handle(context.Background(), "standard", nil)
	if err == nil || !strings.HasPrefix(err.Error(), "standard: ") || !strings.Contains(err.Error(), "bad key") {
		t.Errorf("err = %v, want the failure of reading the standard", err)
	}
}

func TestStandardCallCarriesRestAndChanged(t *testing.T) {
	s, _, _ := standardService(t)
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
		got := call(t, s, "standard", "")
		if got["rest"] != c.rest || got["changed"] != c.changed || got["busy"] != c.busy {
			t.Errorf("%+v: got %v, want rest %v, changed %v, busy %v", c.st, got, c.rest, c.changed, c.busy)
		}
	}
}

func TestStandardRequests(t *testing.T) {
	want := map[string]requests{
		"toStandard":     {toStandard: 1},
		"backOn":         {backOn: 1},
		"keepAsIs":       {keepAsIs: 1},
		"retakeStandard": {retake: 1},
	}
	for _, name := range standardCalls[1:] {
		s, f, c := standardService(t)
		got := call(t, s, name, `{"device":"kb7"}`)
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

func TestStandardCallsRefuseAnotherDevice(t *testing.T) {
	for _, name := range standardCalls {
		s, f, _ := standardService(t)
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
			if _, err := s.Handle(context.Background(), name, raw); err != nil {
				t.Errorf("%s %q: %v", name, args, err)
			}
		}
	}
}

func TestStandardCallsWithoutCommander(t *testing.T) {
	d := (&fake{}).deps(writeFolder(t))
	d.StandardInfo, d.ToStandard, d.BackOn, d.KeepAsIs, d.RetakeStandard = nil, nil, nil, nil, nil
	s := newService(t, d)
	want := map[string]any{"ok": false, "error": "Not available."}
	for _, name := range standardCalls {
		if got := call(t, s, name, `{"device":"kb7"}`); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %v, want %v", name, got, want)
		}
	}
}
