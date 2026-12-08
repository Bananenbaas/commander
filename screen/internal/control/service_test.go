// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/hidpp"
	"github.com/Bananenbaas/commander/screen/internal/winsvc"
)

// The service of the G703 in the table.
const lampService = "logi_lamparray_service"

// fakeServices stands in for Windows and for the elevated run: no test
// touches a real service.
type fakeServices struct {
	state    winsvc.State
	stateErr error
	fail     error    // what a switch returns
	reads    []string // the names read
	switches []string // "off name" or "on name"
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

// serviceService is a Service with the measured fake mouse, reading as it
// did while the Logitech LampArray Service ran, and the fake services.
func serviceService(t *testing.T, f *fakeServices) (*Service, *hidpp.FakeMouse) {
	t.Helper()
	s, fm, _ := mouseService(t)
	fm.LampControl, fm.LampPower = hidpp.LampControlService, hidpp.LampPowerOff
	s.d.ServiceState = f.read
	s.d.SwitchService = f.change
	return s, fm
}

// lampSets counts the sets of functions 5 and 8 the mouse got.
func lampSets(fm *hidpp.FakeMouse) int {
	n := 0
	for _, r := range fm.Requests() {
		if r.Feature == hidpp.FeatureRGBEffects && (r.Function == 5 || r.Function == 8) && r.Params[0] == 0x01 {
			n++
		}
	}
	return n
}

func TestServiceTexts(t *testing.T) {
	if serviceOffFailed != "The service could not be switched off. Nothing was changed." {
		t.Errorf("serviceOffFailed is %q", serviceOffFailed)
	}
	if serviceOnFailed != "The service could not be switched back on. Nothing was changed." {
		t.Errorf("serviceOnFailed is %q", serviceOnFailed)
	}
}

// TestServiceStates keeps what the window is told: running whatever the
// start, off only when not running and started on demand, nothing else.
func TestServiceStates(t *testing.T) {
	for _, c := range []struct {
		st   winsvc.State
		err  error
		want string
	}{
		{winsvc.State{Installed: true, Running: true, Start: winsvc.StartAuto}, nil, "running"},
		{winsvc.State{Installed: true, Running: true, Start: winsvc.StartManual}, nil, "running"},
		{winsvc.State{Installed: true, Start: winsvc.StartManual}, nil, "off"},
		{winsvc.State{Installed: true, Start: winsvc.StartAuto}, nil, "none"},
		{winsvc.State{Installed: true, Start: winsvc.StartDisabled}, nil, "none"},
		{winsvc.State{}, nil, "none"},
		{winsvc.State{Installed: true, Running: true}, errors.New("no access"), "none"},
	} {
		f := &fakeServices{state: c.st, stateErr: c.err}
		s, fm := serviceService(t, f)
		got := call(t, s, "service", `{"device":"g703"}`)
		want := map[string]any{"ok": true, "device": "g703", "service": "Logitech LampArray Service", "state": c.want}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%+v: %v, want %v", c.st, got, want)
		}
		if !reflect.DeepEqual(f.reads, []string{lampService}) {
			t.Errorf("read %v", f.reads)
		}
		// Reading the state switches nothing and sends the mouse nothing.
		if len(f.switches) != 0 || len(fm.Requests()) != 0 {
			t.Errorf("the service call switched %v and sent the mouse %d requests", f.switches, len(fm.Requests()))
		}
	}
}

// TestServiceCallsKnowOnlyTheTable keeps the calls on the table: the
// window names a device, never a service, and a device without a service
// is refused before anything is read or switched.
func TestServiceCallsKnowOnlyTheTable(t *testing.T) {
	f := &fakeServices{state: winsvc.State{Installed: true, Running: true, Start: winsvc.StartAuto}}
	s, _ := serviceService(t, f)
	for _, args := range []string{
		``, `{}`, `{"device":"kb7"}`, `{"device":"DisplayPad"}`, `{"device":""}`,
		`{"name":"Spooler"}`, `{"device":"Spooler"}`, `{"device":"logi_lamparray_service"}`,
		`{"device":"BaseCampService"}`, `{"name":"BaseCampService"}`,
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
	// A service name in the arguments changes nothing: the table decides.
	call(t, s, "switchService", `{"device":"g703","name":"Spooler","service":"Spooler","on":false}`)
	if !reflect.DeepEqual(f.switches, []string{"off " + lampService}) {
		t.Errorf("switched %v", f.switches)
	}
	for _, r := range f.reads {
		if r != lampService {
			t.Errorf("read %q", r)
		}
	}
	// Without on or off nothing is switched.
	before := len(f.switches)
	if _, err := s.Handle(context.Background(), "switchService", json.RawMessage(`{"device":"g703"}`)); err == nil {
		t.Error("switchService without on was answered")
	}
	if len(f.switches) != before {
		t.Error("switchService without on switched the service")
	}
}

// Switching off: the elevated run is asked once, then the mouse is put in
// control of its lamps and they are switched on, and the answer carries the
// state read anew.
func TestSwitchServiceOff(t *testing.T) {
	f := &fakeServices{state: winsvc.State{Installed: true, Running: true, Start: winsvc.StartAuto}}
	s, fm := serviceService(t, f)
	got := call(t, s, "switchService", `{"device":"g703","on":false}`)
	want := map[string]any{"ok": true, "on": false, "state": "off"}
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

// A switch that failed, or a prompt that was refused: the approved
// sentence, the state as it is, and nothing sent to the mouse.
func TestSwitchServiceOffFailed(t *testing.T) {
	f := &fakeServices{
		state: winsvc.State{Installed: true, Running: true, Start: winsvc.StartAuto},
		fail:  errors.New("the permission prompt was refused"),
	}
	s, fm := serviceService(t, f)
	got := call(t, s, "switchService", `{"device":"g703","on":false}`)
	want := map[string]any{"ok": false, "error": "The service could not be switched off. Nothing was changed.", "state": "running"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%v, want %v", got, want)
	}
	if n := len(fm.Requests()); n != 0 {
		t.Errorf("the mouse got %d requests after a switch that failed", n)
	}
}

// Switching back on sends the mouse nothing.
func TestSwitchServiceOn(t *testing.T) {
	f := &fakeServices{state: winsvc.State{Installed: true, Start: winsvc.StartManual}}
	s, fm := serviceService(t, f)
	got := call(t, s, "switchService", `{"device":"g703","on":true}`)
	want := map[string]any{"ok": true, "on": true, "state": "running"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%v, want %v", got, want)
	}
	if !reflect.DeepEqual(f.switches, []string{"on " + lampService}) {
		t.Errorf("switched %v", f.switches)
	}
	if n := len(fm.Requests()); n != 0 {
		t.Errorf("the mouse got %d requests after switching the service on", n)
	}

	f.fail = errors.New("no")
	f.state = winsvc.State{Installed: true, Start: winsvc.StartManual}
	got = call(t, s, "switchService", `{"device":"g703","on":true}`)
	want = map[string]any{"ok": false, "error": "The service could not be switched back on. Nothing was changed.", "state": "off"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%v, want %v", got, want)
	}
}

// After a switch off the lamps are left alone while the mouse is not in
// onboard mode, while G HUB runs and when its values are right already;
// the switch itself still succeeded.
func TestSwitchServiceOffLeavesTheLampsWhenItMust(t *testing.T) {
	off := `{"device":"g703","on":false}`
	want := map[string]any{"ok": true, "on": false, "state": "off"}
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

// Without the two functions the calls answer that they are not available,
// and nothing is switched.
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

// The service of the DisplayPad in the table.
const baseCampService = "BaseCampService"

// TestPadServiceStates: the DisplayPad's service is read through the same
// call and told to the window in the same three states; the window names
// the device, the table gives the service.
func TestPadServiceStates(t *testing.T) {
	for _, c := range []struct {
		st   winsvc.State
		err  error
		want string
	}{
		{winsvc.State{Installed: true, Running: true, Start: winsvc.StartAuto}, nil, "running"},
		{winsvc.State{Installed: true, Running: true, Start: winsvc.StartManual}, nil, "running"},
		{winsvc.State{Installed: true, Start: winsvc.StartManual}, nil, "off"},
		{winsvc.State{Installed: true, Start: winsvc.StartAuto}, nil, "none"},
		{winsvc.State{Installed: true, Start: winsvc.StartDisabled}, nil, "none"},
		{winsvc.State{}, nil, "none"},
		{winsvc.State{Installed: true, Running: true}, errors.New("no access"), "none"},
	} {
		f := &fakeServices{state: c.st, stateErr: c.err}
		s, fm := serviceService(t, f)
		got := call(t, s, "service", `{"device":"displaypad"}`)
		want := map[string]any{"ok": true, "device": "displaypad", "service": "BaseCampService", "state": c.want}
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

// TestSwitchPadService: the DisplayPad's service is switched off and back
// on through the same elevated run, with the answers of the G703's, and a
// switch of it sends the mouse nothing, also while the mouse reads as it
// did under its own service. A service name in the arguments changes
// nothing.
func TestSwitchPadService(t *testing.T) {
	f := &fakeServices{state: winsvc.State{Installed: true, Running: true, Start: winsvc.StartAuto}}
	s, fm := serviceService(t, f)
	got := call(t, s, "switchService", `{"device":"displaypad","name":"Spooler","service":"logi_lamparray_service","on":false}`)
	if want := map[string]any{"ok": true, "on": false, "state": "off"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("off: %v, want %v", got, want)
	}
	got = call(t, s, "switchService", `{"device":"displaypad","on":true}`)
	if want := map[string]any{"ok": true, "on": true, "state": "running"}; !reflect.DeepEqual(got, want) {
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

	// Failed or refused: the approved sentences and the state as it is.
	f.fail = errors.New("the permission prompt was refused")
	f.state = winsvc.State{Installed: true, Running: true, Start: winsvc.StartAuto}
	got = call(t, s, "switchService", `{"device":"displaypad","on":false}`)
	if want := map[string]any{"ok": false, "error": "The service could not be switched off. Nothing was changed.", "state": "running"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("off failed: %v, want %v", got, want)
	}
	f.state = winsvc.State{Installed: true, Start: winsvc.StartManual}
	got = call(t, s, "switchService", `{"device":"displaypad","on":true}`)
	if want := map[string]any{"ok": false, "error": "The service could not be switched back on. Nothing was changed.", "state": "off"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("on failed: %v, want %v", got, want)
	}
	if n := len(fm.Requests()); n != 0 {
		t.Errorf("the mouse got %d requests after switches that failed", n)
	}
}

// Nothing but the switchService call switches the DisplayPad's service.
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

// Nothing but the switchService call switches a service: every other call
// the mouse page makes leaves it alone.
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

// TestServiceHelp keeps the "?" button's call: it opens, through the one
// Deps.Open of openFolder and openLog, the address the table gives for the
// device's service, and nothing else. The window names the device only;
// an address or a service in the arguments changes nothing, and a call
// without a device of the table opens nothing.
func TestServiceHelp(t *testing.T) {
	f := &fakeServices{state: winsvc.State{Installed: true, Running: true, Start: winsvc.StartAuto}}
	s, fm := serviceService(t, f)
	var opened []string
	s.d.Open = func(p string) error { opened = append(opened, p); return nil }
	page := "https://github.com/Bananenbaas/commander/blob/main/docs/vendor-services.md"
	for _, c := range []struct{ args, want string }{
		{`{"device":"g703"}`, page + "#logitech-lamparray-service"},
		{`{"device":"displaypad"}`, page + "#base-camp-service"},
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
	// The help reads no service, switches none and sends no device anything.
	if len(f.reads) != 0 || len(f.switches) != 0 || len(fm.Requests()) != 0 {
		t.Errorf("read %v, switched %v, sent the mouse %d requests", f.reads, f.switches, len(fm.Requests()))
	}
	// A failure to open is the call's error.
	s.d.Open = func(string) error { return errors.New("no browser") }
	if _, err := s.Handle(context.Background(), "serviceHelp", json.RawMessage(`{"device":"g703"}`)); err == nil {
		t.Error("serviceHelp answered without an error when nothing opened")
	}
}
