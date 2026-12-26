// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/hidpp"
	"github.com/Bananenbaas/commander/screen/internal/winsvc"
)

const lampService = "logi_lamparray_service"

type fakeServices struct {
	state    winsvc.State
	stateErr error
	fail     error
	reads    []string
	switches []string
}

func (f *fakeServices) read(name string) (winsvc.State, error) {
	f.reads = append(f.reads, name)
	return f.state, f.stateErr
}

func (f *fakeServices) change(name string, on bool) error {
	word := "off "
	if on {
		word = "on "
	}
	f.switches = append(f.switches, word+name)
	if f.fail != nil {
		return f.fail
	}
	if on {
		f.state = winsvc.State{Installed: true, Running: true, Start: winsvc.StartAuto}
	} else {
		f.state = winsvc.State{Installed: true, Start: winsvc.StartManual}
	}
	return nil
}

func serviceService(t *testing.T, f *fakeServices) (*Service, *hidpp.FakeMouse) {
	t.Helper()
	s, fm, _ := mouseService(t)
	fm.LampControl, fm.LampPower = hidpp.LampControlService, hidpp.LampPowerOff
	s.d.ServiceState = f.read
	s.d.SwitchService = f.change
	at := time.Date(2026, 12, 9, 22, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return at }
	return s, fm
}

func advance(s *Service, d time.Duration) {
	at := s.now().Add(d)
	s.now = func() time.Time { return at }
}

func lampSets(fm *hidpp.FakeMouse) int {
	n := 0
	for _, r := range fm.Requests() {
		if r.Feature == hidpp.FeatureRGBEffects && (r.Function == 5 || r.Function == 8) && r.Params[0] == 0x01 {
			n++
		}
	}
	return n
}

func TestServiceFailureKinds(t *testing.T) {
	for _, c := range []struct {
		err  error
		want string
	}{
		{winsvc.ErrRefused, "refused"},
		{&winsvc.SwitchError{Step: winsvc.StepStop, Errno: 1061}, "notResponding"},
		{&winsvc.SwitchError{Step: winsvc.StepStop, Errno: 1061, Also: &winsvc.SwitchError{Step: winsvc.StepSetStart, Errno: 5}}, "manualFailed"},
		{&winsvc.SwitchError{Step: winsvc.StepStart, Errno: 1053}, "notResponding"},
		{&winsvc.SwitchError{Step: winsvc.StepStopWait, Timeout: true}, "notResponding"},
		{&winsvc.SwitchError{Step: winsvc.StepStartWait, Timeout: true}, "notResponding"},
		{&winsvc.SwitchError{Step: winsvc.StepStop, Errno: 5}, "other"},
		{&winsvc.SwitchError{Step: winsvc.StepStatus, Pending: true}, "other"},
		{&winsvc.SwitchError{Step: winsvc.StepStartWait}, "other"},
		{errors.New("the run with administrator rights ended with code 1, without saying why"), "other"},
	} {
		f := &fakeServices{state: winsvc.State{Installed: true, Running: true, Start: winsvc.StartAuto}, fail: c.err}
		s, _ := serviceService(t, f)
		got := call(t, s, "switchService", `{"device":"displaypad","on":false}`)
		delete(got, "busy")
		delete(got, "busyMs")
		want := map[string]any{"ok": false, "failure": c.want, "state": "running"}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%v: %v, want %v", c.err, got, want)
		}
	}
}

func TestServiceSettles(t *testing.T) {
	if serviceSettle != 10*time.Second {
		t.Fatalf("serviceSettle is %v", serviceSettle)
	}
	f := &fakeServices{state: winsvc.State{Installed: true, Start: winsvc.StartManual}}
	s, _ := serviceService(t, f)
	got := call(t, s, "switchService", `{"device":"displaypad","on":true}`)
	if want := map[string]any{"ok": true, "on": true, "state": "running", "busy": true, "busyMs": 10000.0}; !reflect.DeepEqual(got, want) {
		t.Fatalf("on: %v, want %v", got, want)
	}
	advance(s, 3*time.Second)
	got = call(t, s, "service", `{"device":"displaypad"}`)
	if got["busy"] != true || got["busyMs"] != 7000.0 {
		t.Fatalf("the service call 3 s after: %v", got)
	}
	got = call(t, s, "switchService", `{"device":"displaypad","on":false}`)
	if want := map[string]any{"ok": false, "state": "running", "busy": true, "busyMs": 7000.0}; !reflect.DeepEqual(got, want) {
		t.Fatalf("off 3 s after: %v, want %v", got, want)
	}
	if want := []string{"on " + baseCampService}; !reflect.DeepEqual(f.switches, want) {
		t.Fatalf("switched %v, want %v", f.switches, want)
	}
	f.state = winsvc.State{Installed: true, Running: true, Start: winsvc.StartAuto}
	if got := call(t, s, "switchService", `{"device":"g703","on":false}`); got["ok"] != true {
		t.Fatalf("the G703's service was held: %v", got)
	}
	advance(s, 7*time.Second)
	f.state = winsvc.State{Installed: true, Running: true, Start: winsvc.StartAuto}
	got = call(t, s, "service", `{"device":"displaypad"}`)
	if got["busy"] != false || got["busyMs"] != 0.0 {
		t.Fatalf("the service call after the settle time: %v", got)
	}
	if got := call(t, s, "switchService", `{"device":"displaypad","on":false}`); got["ok"] != true {
		t.Fatalf("off after the settle time: %v", got)
	}
	if want := []string{"on " + baseCampService, "off " + lampService, "off " + baseCampService}; !reflect.DeepEqual(f.switches, want) {
		t.Fatalf("switched %v, want %v", f.switches, want)
	}

	f2 := &fakeServices{state: winsvc.State{Installed: true, Running: true, Start: winsvc.StartAuto}, fail: winsvc.ErrRefused}
	s2, _ := serviceService(t, f2)
	call(t, s2, "switchService", `{"device":"displaypad","on":false}`)
	f2.fail = nil
	if got := call(t, s2, "switchService", `{"device":"displaypad","on":false}`); got["ok"] != true {
		t.Fatalf("a switch after one that failed: %v", got)
	}
	if len(f2.switches) != 2 {
		t.Fatalf("switched %v", f2.switches)
	}
}

func TestServiceSettlesAfterAFailure(t *testing.T) {
	if serviceHoldUnended != winsvc.LongestSwitch+serviceSettle || winsvc.LongestSwitch < 60*time.Second {
		t.Fatalf("serviceHoldUnended is %v, LongestSwitch %v", serviceHoldUnended, winsvc.LongestSwitch)
	}
	for _, c := range []struct {
		name string
		on   bool
		fail error
		hold time.Duration
	}{
		{"off, set start", false, &winsvc.SwitchError{Step: winsvc.StepSetStart, Errno: 5}, serviceSettle},
		{"on, wait for start", true, &winsvc.SwitchError{Step: winsvc.StepStartWait, Timeout: true}, serviceSettle},
		{"off, stop refused by the service", false, &winsvc.SwitchError{Step: winsvc.StepStop, Errno: 1061}, serviceSettle},
		{"on, start", true, &winsvc.SwitchError{Step: winsvc.StepStart, Errno: 1053}, serviceSettle},
		{"off, code 1", false, errors.New("the run with administrator rights ended with code 1, without saying why"), serviceSettle},
		{"off, run not ended", false, fmt.Errorf("%w: waited 1m0s", winsvc.ErrRunNotEnded), serviceHoldUnended},
		{"on, run not ended", true, fmt.Errorf("%w: waited 1m0s", winsvc.ErrRunNotEnded), serviceHoldUnended},
		{"off, refused", false, winsvc.ErrRefused, 0},
		{"on, refused", true, winsvc.ErrRefused, 0},
		{"off, pending", false, &winsvc.SwitchError{Step: winsvc.StepStatus, Pending: true}, 0},
		{"on, not opened", true, &winsvc.SwitchError{Step: winsvc.StepOpen, Errno: 5}, 0},
		{"on, start type not read", true, &winsvc.SwitchError{Step: winsvc.StepStatus, Errno: 5}, 0},
	} {
		st := winsvc.State{Installed: true, Running: true, Start: winsvc.StartAuto}
		if c.on {
			st = winsvc.State{Installed: true, Start: winsvc.StartManual}
		}
		f := &fakeServices{state: st, fail: c.fail}
		s, _ := serviceService(t, f)
		args := fmt.Sprintf(`{"device":"displaypad","on":%v}`, c.on)
		got := call(t, s, "switchService", args)
		if got["ok"] != false || got["busy"] != (c.hold > 0) || got["busyMs"] != float64(c.hold.Milliseconds()) {
			t.Errorf("%s: %v, want busy for %v", c.name, got, c.hold)
			continue
		}
		f.fail = nil
		if c.hold > 0 {
			advance(s, c.hold-time.Second)
			if got := call(t, s, "switchService", args); got["ok"] != false || got["busy"] != true || got["busyMs"] != 1000.0 {
				t.Errorf("%s: a switch 1 s before the time is over: %v", c.name, got)
			}
			if len(f.switches) != 1 {
				t.Errorf("%s: switched %v, want one switch", c.name, f.switches)
			}
			advance(s, time.Second)
		}
		if got := call(t, s, "switchService", args); got["ok"] != true {
			t.Errorf("%s: the switch after the time: %v", c.name, got)
		}
		if len(f.switches) != 2 {
			t.Errorf("%s: switched %v, want two switches", c.name, f.switches)
		}
	}
}

func TestServiceNotSwitchedWhilePending(t *testing.T) {
	for _, st := range []winsvc.State{
		{Installed: true, Running: true, Pending: true, Start: winsvc.StartAuto},
		{Installed: true, Running: true, Pending: true, Start: winsvc.StartManual},
	} {
		f := &fakeServices{state: st}
		s, _ := serviceService(t, f)
		got := call(t, s, "service", `{"device":"displaypad"}`)
		want := map[string]any{"ok": true, "device": "displaypad", "service": "BaseCampService", "state": "running", "busy": true, "busyMs": 0.0}
		if st.Start == winsvc.StartManual {
			want["manual"] = true
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%+v: %v, want %v", st, got, want)
		}
		for _, on := range []string{"true", "false"} {
			got := call(t, s, "switchService", `{"device":"displaypad","on":`+on+`}`)
			delete(want, "device")
			delete(want, "service")
			want["ok"] = false
			if !reflect.DeepEqual(got, want) {
				t.Errorf("%+v on %s: %v, want %v", st, on, got, want)
			}
		}
		if len(f.switches) != 0 {
			t.Errorf("%+v: switched %v", st, f.switches)
		}
	}
}

func TestServiceBusyWhileASwitchRuns(t *testing.T) {
	f := &fakeServices{state: winsvc.State{Installed: true, Running: true, Start: winsvc.StartAuto}}
	s, _ := serviceService(t, f)
	inside := make(chan struct{})
	release := make(chan struct{})
	var second, during map[string]any
	s.d.SwitchService = func(name string, on bool) error {
		close(inside)
		<-release
		return f.change(name, on)
	}
	done := make(chan map[string]any)
	go func() {
		v, _ := s.Handle(context.Background(), "switchService", json.RawMessage(`{"device":"displaypad","on":false}`))
		b, _ := json.Marshal(v)
		var m map[string]any
		json.Unmarshal(b, &m)
		done <- m
	}()
	<-inside
	during = call(t, s, "service", `{"device":"displaypad"}`)
	second = call(t, s, "switchService", `{"device":"displaypad","on":false}`)
	close(release)
	first := <-done
	if during["busy"] != true || during["busyMs"] != 0.0 {
		t.Errorf("the service call during the switch: %v", during)
	}
	if second["ok"] != false || second["busy"] != true {
		t.Errorf("a second switch during the first: %v", second)
	}
	if first["ok"] != true {
		t.Errorf("the first switch: %v", first)
	}
	if len(f.switches) != 1 {
		t.Errorf("switched %v", f.switches)
	}
}

func TestServiceStates(t *testing.T) {
	for _, c := range []struct {
		st   winsvc.State
		err  error
		want string
	}{
		{winsvc.State{Installed: true, Running: true, Start: winsvc.StartAuto}, nil, "running"},
		{winsvc.State{Installed: true, Running: true, Start: winsvc.StartManual}, nil, "running"},
		{winsvc.State{Installed: true, Start: winsvc.StartManual}, nil, "off"},
		{winsvc.State{Installed: true, Start: winsvc.StartAuto}, nil, "automatic"},
		{winsvc.State{Installed: true, Start: winsvc.StartDisabled}, nil, "none"},
		{winsvc.State{}, nil, "none"},
		{winsvc.State{Installed: true, Running: true}, errors.New("no access"), "unreadable"},
	} {
		f := &fakeServices{state: c.st, stateErr: c.err}
		s, fm := serviceService(t, f)
		got := call(t, s, "service", `{"device":"g703"}`)
		want := map[string]any{"ok": true, "device": "g703", "service": "Logitech LampArray Service", "state": c.want, "busy": false, "busyMs": 0.0}
		if c.st.Running && c.st.Start == winsvc.StartManual {
			want["manual"] = true
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%+v: %v, want %v", c.st, got, want)
		}
		if !reflect.DeepEqual(f.reads, []string{lampService}) {
			t.Errorf("read %v", f.reads)
		}
		if len(f.switches) != 0 || len(fm.Requests()) != 0 {
			t.Errorf("the service call switched %v and sent the mouse %d requests", f.switches, len(fm.Requests()))
		}
	}
}

func TestServiceCallsKnowOnlyTheTable(t *testing.T) {
	f := &fakeServices{state: winsvc.State{Installed: true, Running: true, Start: winsvc.StartAuto}}
	s, _ := serviceService(t, f)
	for _, args := range []string{
		``, `{}`, `{"device":"kb7"}`, `{"device":"DisplayPad"}`, `{"device":""}`,
		`{"name":"Spooler"}`, `{"device":"Spooler"}`, `{"device":"logi_lamparray_service"}`,
		`{"device":"BaseCampService"}`, `{"name":"BaseCampService"}`,
		`{"device":"RGBFusion.exe"}`, `{"device":"RGB Fusion"}`,
		`{"device":"g703 "}`, `{"device":"displaypad "}`, `{bad`,
	} {
		for _, name := range []string{"service", "switchService"} {
			a := args
			if name == "switchService" && a != "" && a != "{bad" {
				a = a[:len(a)-1]
				if a != "{" {
					a += ","
				}
				a += `"on":false}`
			}
			if _, err := s.Handle(context.Background(), name, json.RawMessage(a)); err == nil {
				t.Errorf("%s %s was answered", name, a)
			}
		}
	}
	call(t, s, "switchService", `{"device":"g703","name":"Spooler","service":"Spooler","on":false}`)
	if !reflect.DeepEqual(f.switches, []string{"off " + lampService}) {
		t.Errorf("switched %v", f.switches)
	}
	for _, r := range f.reads {
		if r != lampService {
			t.Errorf("read %q", r)
		}
	}
	before := len(f.switches)
	if _, err := s.Handle(context.Background(), "switchService", json.RawMessage(`{"device":"g703"}`)); err == nil {
		t.Error("switchService without on was answered")
	}
	if len(f.switches) != before {
		t.Error("switchService without on switched the service")
	}
}

func TestSwitchServiceOff(t *testing.T) {
	f := &fakeServices{state: winsvc.State{Installed: true, Running: true, Start: winsvc.StartAuto}}
	s, fm := serviceService(t, f)
	got := call(t, s, "switchService", `{"device":"g703","on":false}`)
	want := map[string]any{"ok": true, "on": false, "state": "off", "busy": true, "busyMs": 10000.0}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%v, want %v", got, want)
	}
	if !reflect.DeepEqual(f.switches, []string{"off " + lampService}) {
		t.Errorf("switched %v", f.switches)
	}
	if fm.LampControl != hidpp.LampControlMouse || fm.LampPower != hidpp.LampPowerActive {
		t.Errorf("the mouse holds control %02x and power %02x", fm.LampControl, fm.LampPower)
	}
	if n := lampSets(fm); n != 2 {
		t.Errorf("%d sets to the lamps, want 2", n)
	}
}

func TestSwitchServiceOffFailed(t *testing.T) {
	f := &fakeServices{
		state: winsvc.State{Installed: true, Running: true, Start: winsvc.StartAuto},
		fail:  winsvc.ErrRefused,
	}
	s, fm := serviceService(t, f)
	got := call(t, s, "switchService", `{"device":"g703","on":false}`)
	want := map[string]any{"ok": false, "failure": "refused", "state": "running", "busy": false, "busyMs": 0.0}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%v, want %v", got, want)
	}
	if n := len(fm.Requests()); n != 0 {
		t.Errorf("the mouse got %d requests after a switch that failed", n)
	}
}

func TestSwitchServiceOn(t *testing.T) {
	f := &fakeServices{state: winsvc.State{Installed: true, Start: winsvc.StartManual}}
	s, fm := serviceService(t, f)
	got := call(t, s, "switchService", `{"device":"g703","on":true}`)
	want := map[string]any{"ok": true, "on": true, "state": "running", "busy": true, "busyMs": 10000.0}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%v, want %v", got, want)
	}
	if !reflect.DeepEqual(f.switches, []string{"on " + lampService}) {
		t.Errorf("switched %v", f.switches)
	}
	if n := len(fm.Requests()); n != 0 {
		t.Errorf("the mouse got %d requests after switching the service on", n)
	}

	advance(s, serviceSettle)
	f.fail = errors.New("no")
	f.state = winsvc.State{Installed: true, Start: winsvc.StartManual}
	got = call(t, s, "switchService", `{"device":"g703","on":true}`)
	want = map[string]any{"ok": false, "failure": "other", "state": "off", "busy": true, "busyMs": 10000.0}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%v, want %v", got, want)
	}
}

func TestSwitchServiceOffLeavesTheLampsWhenItMust(t *testing.T) {
	off := `{"device":"g703","on":false}`
	want := map[string]any{"ok": true, "on": false, "state": "off", "busy": true, "busyMs": 10000.0}
	running := winsvc.State{Installed: true, Running: true, Start: winsvc.StartAuto}

	t.Run("host mode", func(t *testing.T) {
		f := &fakeServices{state: running}
		s, fm := serviceService(t, f)
		fm.Mode = hidpp.ModeHost
		if got := call(t, s, "switchService", off); !reflect.DeepEqual(got, want) {
			t.Fatalf("%v, want %v", got, want)
		}
		for _, r := range fm.Requests() {
			if r.Feature == hidpp.FeatureRGBEffects {
				t.Fatalf("a request to the lamps in host mode: function %d", r.Function)
			}
		}
	})
	t.Run("G HUB runs", func(t *testing.T) {
		f := &fakeServices{state: running}
		s, fm := serviceService(t, f)
		s.d.Mouse.Running = func(names []string) (map[string]bool, error) {
			return map[string]bool{"lghub_agent.exe": true}, nil
		}
		if got := call(t, s, "switchService", off); !reflect.DeepEqual(got, want) {
			t.Fatalf("%v, want %v", got, want)
		}
		if n := len(fm.Requests()); n != 0 {
			t.Fatalf("the mouse got %d requests while G HUB runs", n)
		}
	})
	t.Run("already right", func(t *testing.T) {
		f := &fakeServices{state: running}
		s, fm := serviceService(t, f)
		fm.LampControl, fm.LampPower = hidpp.LampControlMouse, hidpp.LampPowerActive
		if got := call(t, s, "switchService", off); !reflect.DeepEqual(got, want) {
			t.Fatalf("%v, want %v", got, want)
		}
		if n := lampSets(fm); n != 0 {
			t.Fatalf("%d sets to lamps that were right", n)
		}
	})
	t.Run("the mouse is not there", func(t *testing.T) {
		f := &fakeServices{state: running}
		s, fm := serviceService(t, f)
		fm.Off = true
		if got := call(t, s, "switchService", off); !reflect.DeepEqual(got, want) {
			t.Fatalf("%v, want %v", got, want)
		}
	})
}

func TestServiceCallsNotAvailable(t *testing.T) {
	s, _, _ := mouseService(t)
	for _, device := range []string{"g703", "displaypad"} {
		for name, args := range map[string]string{
			"service":       `{"device":"` + device + `"}`,
			"switchService": `{"device":"` + device + `","on":false}`,
		} {
			got := call(t, s, name, args)
			if got["ok"] != false || got["error"] != notAvailableText {
				t.Errorf("%s %s: %v", name, device, got)
			}
		}
	}
}

const baseCampService = "BaseCampService"

func TestPadServiceStates(t *testing.T) {
	for _, c := range []struct {
		st   winsvc.State
		err  error
		want string
	}{
		{winsvc.State{Installed: true, Running: true, Start: winsvc.StartAuto}, nil, "running"},
		{winsvc.State{Installed: true, Running: true, Start: winsvc.StartManual}, nil, "running"},
		{winsvc.State{Installed: true, Start: winsvc.StartManual}, nil, "off"},
		{winsvc.State{Installed: true, Start: winsvc.StartAuto}, nil, "automatic"},
		{winsvc.State{Installed: true, Start: winsvc.StartDisabled}, nil, "none"},
		{winsvc.State{}, nil, "none"},
		{winsvc.State{Installed: true, Running: true}, errors.New("no access"), "unreadable"},
	} {
		f := &fakeServices{state: c.st, stateErr: c.err}
		s, fm := serviceService(t, f)
		got := call(t, s, "service", `{"device":"displaypad"}`)
		want := map[string]any{"ok": true, "device": "displaypad", "service": "BaseCampService", "state": c.want, "busy": false, "busyMs": 0.0}
		if c.st.Running && c.st.Start == winsvc.StartManual {
			want["manual"] = true
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%+v: %v, want %v", c.st, got, want)
		}
		if !reflect.DeepEqual(f.reads, []string{baseCampService}) {
			t.Errorf("read %v", f.reads)
		}
		if len(f.switches) != 0 || len(fm.Requests()) != 0 {
			t.Errorf("the service call switched %v and sent the mouse %d requests", f.switches, len(fm.Requests()))
		}
	}
}

func TestSwitchPadService(t *testing.T) {
	f := &fakeServices{state: winsvc.State{Installed: true, Running: true, Start: winsvc.StartAuto}}
	s, fm := serviceService(t, f)
	got := call(t, s, "switchService", `{"device":"displaypad","name":"Spooler","service":"logi_lamparray_service","on":false}`)
	if want := map[string]any{"ok": true, "on": false, "state": "off", "busy": true, "busyMs": 10000.0}; !reflect.DeepEqual(got, want) {
		t.Fatalf("off: %v, want %v", got, want)
	}
	advance(s, serviceSettle)
	got = call(t, s, "switchService", `{"device":"displaypad","on":true}`)
	if want := map[string]any{"ok": true, "on": true, "state": "running", "busy": true, "busyMs": 10000.0}; !reflect.DeepEqual(got, want) {
		t.Fatalf("on: %v, want %v", got, want)
	}
	if want := []string{"off " + baseCampService, "on " + baseCampService}; !reflect.DeepEqual(f.switches, want) {
		t.Errorf("switched %v, want %v", f.switches, want)
	}
	for _, r := range f.reads {
		if r != baseCampService {
			t.Errorf("read %q", r)
		}
	}
	if n := len(fm.Requests()); n != 0 {
		t.Errorf("the mouse got %d requests after a switch of the DisplayPad's service", n)
	}

	advance(s, serviceSettle)
	f.fail = winsvc.ErrRefused
	f.state = winsvc.State{Installed: true, Running: true, Start: winsvc.StartAuto}
	got = call(t, s, "switchService", `{"device":"displaypad","on":false}`)
	if want := map[string]any{"ok": false, "failure": "refused", "state": "running", "busy": false, "busyMs": 0.0}; !reflect.DeepEqual(got, want) {
		t.Fatalf("off failed: %v, want %v", got, want)
	}
	f.fail = &winsvc.SwitchError{Step: winsvc.StepStart, Errno: 1053}
	f.state = winsvc.State{Installed: true, Start: winsvc.StartManual}
	got = call(t, s, "switchService", `{"device":"displaypad","on":true}`)
	if want := map[string]any{"ok": false, "failure": "notResponding", "state": "off", "busy": true, "busyMs": 10000.0}; !reflect.DeepEqual(got, want) {
		t.Fatalf("on failed: %v, want %v", got, want)
	}
	if n := len(fm.Requests()); n != 0 {
		t.Errorf("the mouse got %d requests after switches that failed", n)
	}
}

func TestNothingElseSwitchesThePadService(t *testing.T) {
	f := &fakeServices{state: winsvc.State{Installed: true, Running: true, Start: winsvc.StartAuto}}
	s, _ := serviceService(t, f)
	call(t, s, "state", "")
	call(t, s, "service", `{"device":"displaypad"}`)
	call(t, s, "service", `{"device":"g703"}`)
	if len(f.switches) != 0 {
		t.Fatalf("switched %v without the switchService call", f.switches)
	}
}

func TestNothingElseSwitchesAService(t *testing.T) {
	f := &fakeServices{state: winsvc.State{Installed: true, Running: true, Start: winsvc.StartAuto}}
	s, _ := serviceService(t, f)
	call(t, s, "state", "")
	call(t, s, "mouse", `{"device":"g703"}`)
	call(t, s, "service", `{"device":"g703"}`)
	call(t, s, "restoreMouseDefaults", `{"device":"g703"}`)
	if len(f.switches) != 0 {
		t.Fatalf("switched %v without the switchService call", f.switches)
	}
}

func TestServiceHelp(t *testing.T) {
	f := &fakeServices{state: winsvc.State{Installed: true, Running: true, Start: winsvc.StartAuto}}
	s, fm := serviceService(t, f)
	var opened []string
	s.d.Open = func(p string) error { opened = append(opened, p); return nil }
	page := "https://github.com/Bananenbaas/commander/blob/main/docs/vendor-services.md"
	for _, c := range []struct{ args, want string }{
		{`{"device":"g703"}`, page + "#logitech-lamparray-service"},
		{`{"device":"displaypad"}`, page + "#base-camp-service"},
		{`{"device":"motherboard"}`, page + "#gigabyte-rgb-fusion"},
		{`{"device":"displaypad","url":"https://example.com","service":"Spooler","help":"x"}`, page + "#base-camp-service"},
	} {
		opened = nil
		v, err := s.Handle(context.Background(), "serviceHelp", json.RawMessage(c.args))
		if err != nil || v != nil {
			t.Errorf("%s: %v %v", c.args, v, err)
		}
		if !reflect.DeepEqual(opened, []string{c.want}) {
			t.Errorf("%s opened %v, want %s", c.args, opened, c.want)
		}
	}
	opened = nil
	for _, args := range []string{
		``, `{}`, `{"device":"kb7"}`, `{"device":"DisplayPad"}`, `{"device":""}`,
		`{"url":"https://example.com"}`, `{"device":"https://example.com"}`,
		`{"device":"BaseCampService"}`, `{"device":"g703 "}`, `{bad`,
	} {
		if _, err := s.Handle(context.Background(), "serviceHelp", json.RawMessage(args)); err == nil {
			t.Errorf("serviceHelp %s was answered", args)
		}
	}
	if len(opened) != 0 {
		t.Errorf("opened %v for calls that were refused", opened)
	}
	if len(f.reads) != 0 || len(f.switches) != 0 || len(fm.Requests()) != 0 {
		t.Errorf("read %v, switched %v, sent the mouse %d requests", f.reads, f.switches, len(fm.Requests()))
	}
	s.d.Open = func(string) error { return errors.New("no browser") }
	if _, err := s.Handle(context.Background(), "serviceHelp", json.RawMessage(`{"device":"g703"}`)); err == nil {
		t.Error("serviceHelp answered without an error when nothing opened")
	}
}

func TestTwoServicesAreSwitchedOneAfterTheOther(t *testing.T) {
	s, _ := serviceService(t, &fakeServices{})
	s.d.ServiceState = func(string) (winsvc.State, error) {
		return winsvc.State{Installed: true, Start: winsvc.StartManual}, nil
	}
	var running, most, switched atomic.Int32
	s.d.SwitchService = func(string, bool) error {
		most.Store(max(most.Load(), running.Add(1)))
		time.Sleep(50 * time.Millisecond)
		running.Add(-1)
		switched.Add(1)
		return nil
	}
	var both sync.WaitGroup
	for _, device := range []string{"displaypad", "g703"} {
		both.Go(func() {
			s.Handle(context.Background(), "switchService", json.RawMessage(`{"device":"`+device+`","on":true}`))
		})
	}
	both.Wait()
	if switched.Load() != 2 || most.Load() != 1 {
		t.Errorf("%d switches, %d at once, want 2 and 1", switched.Load(), most.Load())
	}
}

func TestPartialOffLeavesTheLampsAlone(t *testing.T) {
	f := &fakeServices{state: winsvc.State{Installed: true, Running: true, Start: winsvc.StartManual}, fail: &winsvc.SwitchError{Step: winsvc.StepStop, Errno: 1061, Manual: true}}
	s, fm := serviceService(t, f)
	got := call(t, s, "switchService", `{"device":"g703","on":false}`)
	if got["ok"] != false || got["manual"] != true || got["busy"] != true || len(fm.Requests()) != 0 {
		t.Fatal(got)
	}
	f.state.Running = false
	if got := call(t, s, "service", `{"device":"g703"}`); got["state"] != "off" {
		t.Fatal(got)
	}
}

func TestIncompleteOff(t *testing.T) {
	for _, test := range []struct {
		mode winsvc.Start
		fail error
	}{
		{winsvc.StartAuto, nil},
		{winsvc.StartAuto, &winsvc.SwitchError{Step: winsvc.StepStop, Errno: 1061, Also: &winsvc.SwitchError{Step: winsvc.StepSetStart, Errno: 5}}},
		{winsvc.StartManual, &winsvc.SwitchError{Step: winsvc.StepStopWait, Timeout: true, Manual: true}},
	} {
		f := &fakeServices{state: winsvc.State{Installed: true, Running: true, Start: test.mode}}
		s, fm := serviceService(t, f)
		s.d.SwitchService = func(string, bool) error { return test.fail }
		got := call(t, s, "switchService", `{"device":"g703","on":false}`)
		if got["ok"] != false || got["state"] != "running" || len(fm.Requests()) != 0 {
			t.Fatal(got)
		}
	}
}
