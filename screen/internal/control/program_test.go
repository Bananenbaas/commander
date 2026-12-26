// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/gigabyte"
	"github.com/Bananenbaas/commander/screen/internal/winsvc"
)

const fusionOff = `{"device":"motherboard","on":false}`

var (
	fusionRuns = winsvc.State{Installed: true, Running: true, Start: winsvc.StartAuto}
	fusionGone = winsvc.State{Installed: true, Start: winsvc.StartManual}
	fusionLeft = winsvc.State{Installed: true, Start: winsvc.StartAuto}
)

func fusionService(t *testing.T, r *boardRig, f *fakeServices, off ...string) *Service {
	t.Helper()
	s, _ := boardService(t, r, off...)
	s.d.ServiceState, s.d.SwitchService = f.read, f.change
	at := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return at }
	return s
}

func TestSwitchRGBFusionOff(t *testing.T) {
	r, f := &boardRig{hidden: true}, &fakeServices{state: fusionRuns}
	s := fusionService(t, r, f)
	waitBoard(t, s, connected)
	call(t, s, "saveMotherboard", savePCIe)
	if got := call(t, s, "service", `{"device":"motherboard"}`); got["state"] != "running" || got["service"] != "RGBFusion.exe" || got["busy"] != false {
		t.Errorf("service %v", got)
	}
	before := r.opened()
	got := call(t, s, "switchService", fusionOff)
	if want := map[string]any{"ok": true, "on": false, "state": "off", "busy": false, "busyMs": 0.0}; !reflect.DeepEqual(got, want) {
		t.Errorf("answer %v, want %v", got, want)
	}
	if !slices.Equal(f.switches, []string{"off RGBFusion.exe"}) {
		t.Errorf("switched %q", f.switches)
	}
	if r.opened() != before+1 {
		t.Errorf("the saved lighting was sent %d times", r.opened()-before)
	}
}

func TestSwitchRGBFusionOffWithNothingSaved(t *testing.T) {
	r, f := &boardRig{hidden: true}, &fakeServices{state: fusionRuns}
	s := fusionService(t, r, f)
	waitBoard(t, s, connected)
	if got := call(t, s, "switchService", fusionOff); got["ok"] != true || r.opened() != 0 {
		t.Errorf("answer %v, opened %d times", got, r.opened())
	}
}

func TestSwitchRGBFusionOffThatFails(t *testing.T) {
	for _, c := range []struct {
		name    string
		err     error
		after   winsvc.State
		failure any
		state   string
		sent    int
	}{
		{"refused", winsvc.ErrRefused, fusionRuns, "refused", "running", 0},
		{"another program", &winsvc.SwitchError{Step: winsvc.StepCheck}, fusionRuns, "other", "running", 0},
		{"doesn't end", &winsvc.SwitchError{Step: winsvc.StepEndWait, Timeout: true}, fusionRuns, "notResponding", "running", 0},
		{"its window has opened", &winsvc.SwitchError{Step: winsvc.StepWindow}, fusionRuns, nil, "running", 0},
		{"still there after all", nil, fusionRuns, "other", "running", 0},
		{"the startup entry is still there", nil, fusionLeft, "other", "starts", 1},
		{"ended, the startup entry can't be removed", &winsvc.SwitchError{Step: winsvc.StepRemoveStartup, Errno: 5}, fusionLeft, "other", "starts", 1},
		{"ended by itself, refused", winsvc.ErrRefused, fusionLeft, "refused", "starts", 0},
		{"ended, the startup entry starts something else", &winsvc.SwitchError{Step: winsvc.StepReadStartup}, winsvc.State{Installed: true}, "other", "none", 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			r, f := &boardRig{hidden: true}, &fakeServices{state: fusionRuns}
			s := fusionService(t, r, f)
			waitBoard(t, s, connected)
			call(t, s, "saveMotherboard", savePCIe)
			before := r.opened()
			s.d.SwitchService = func(string, bool) error { f.state = c.after; return c.err }
			got := call(t, s, "switchService", fusionOff)
			if got["ok"] != false || got["failure"] != c.failure || got["state"] != c.state || got["busy"] != false {
				t.Errorf("answer %v", got)
			}
			if n := r.opened() - before; n != c.sent {
				t.Errorf("the saved lighting was sent %d times, want %d", n, c.sent)
			}
		})
	}
}

func TestRGBFusionStillStartsWithWindows(t *testing.T) {
	r, f := &boardRig{hidden: true}, &fakeServices{state: fusionLeft}
	s := fusionService(t, r, f)
	waitBoard(t, s, connected)
	call(t, s, "saveMotherboard", savePCIe)
	says := func(when, want string) {
		t.Helper()
		if got := call(t, s, "service", `{"device":"motherboard"}`); got["state"] != want || got["busy"] != false {
			t.Errorf("%s: %v, want %s", when, got, want)
		}
	}
	press := func(after winsvc.State, err error) map[string]any {
		t.Helper()
		s.d.SwitchService = func(string, bool) error { f.state = after; return err }
		return call(t, s, "switchService", fusionOff)
	}
	leave := func() {
		t.Helper()
		f.state = fusionRuns
		press(fusionLeft, nil)
		says("after a press", "starts")
	}
	says("before any press", "none")

	leave()
	says("read again", "starts")
	f.stateErr = errors.New("no list")
	says("while it can't be read", "none")
	f.stateErr = nil
	says("once it can be read", "starts")
	before := r.opened()
	if got := press(fusionLeft, winsvc.ErrRefused); got["ok"] != false || got["state"] != "starts" {
		t.Errorf("a second press, refused: %v", got)
	}
	if got := press(fusionLeft, &winsvc.SwitchError{Step: winsvc.StepRemoveStartup, Errno: 5}); got["ok"] != false || got["state"] != "starts" {
		t.Errorf("a second press that fails: %v", got)
	}
	if got := press(fusionGone, nil); got["ok"] != true || got["state"] != "off" {
		t.Errorf("a second press: %v", got)
	}
	if n := r.opened() - before; n != 0 {
		t.Errorf("removing only the startup entry sent the lighting %d times", n)
	}
	f.state = fusionLeft
	says("the entry is back without a press", "none")

	leave()
	f.state = fusionRuns
	says("it runs again", "running")
	f.state = fusionLeft
	says("it ended without a press", "none")

	leave()
	f.state = winsvc.State{Installed: true}
	says("the entry starts something else", "none")
	f.state = fusionLeft
	says("the entry is back", "none")

	leave()
	s.SetBoard(gigabyte.Status{Present: true, Connected: true})
	says("the motherboard is connected", "starts")
	s.SetBoard(gigabyte.Status{Present: true, Held: true})
	says("its window was open", "none")
}

func TestAStoppedAutomaticServiceIsShown(t *testing.T) {
	f := &fakeServices{state: fusionRuns}
	s, _ := serviceService(t, f)
	s.d.SwitchService = func(string, bool) error { f.state = fusionLeft; return errors.New("failed") }
	if got := call(t, s, "switchService", `{"device":"displaypad","on":false}`); got["state"] != "automatic" {
		t.Errorf("answer %v", got)
	}
}

func TestSwitchRGBFusionWhileItsWindowIsOpen(t *testing.T) {
	open := fusionRuns
	open.Pending = true
	f := &fakeServices{state: open}
	s := fusionService(t, &boardRig{fusion: true}, f)
	got := call(t, s, "switchService", fusionOff)
	if got["ok"] != false || got["failure"] != nil || got["busy"] != true || got["state"] != "running" || len(f.switches) != 0 {
		t.Errorf("answer %v, switched %q", got, f.switches)
	}
}

func TestSwitchRGBFusionRunNotEnded(t *testing.T) {
	f := &fakeServices{state: fusionRuns, fail: fmt.Errorf("%w: waited 1m0s", winsvc.ErrRunNotEnded)}
	s := fusionService(t, &boardRig{hidden: true}, f)
	if got := call(t, s, "switchService", fusionOff); got["busyMs"] != float64(serviceHoldUnended.Milliseconds()) || got["failure"] != "other" {
		t.Errorf("answer %v", got)
	}
	if call(t, s, "switchService", fusionOff); len(f.switches) != 1 {
		t.Errorf("switched %q while the first run may still go on", f.switches)
	}
}

func TestRGBFusionIsNeverSwitchedOn(t *testing.T) {
	f := &fakeServices{state: fusionGone}
	s := fusionService(t, &boardRig{}, f)
	if _, err := s.Handle(t.Context(), "switchService", []byte(`{"device":"motherboard","on":true}`)); err == nil || !strings.Contains(err.Error(), "RGBFusion.exe") {
		t.Errorf("on: %v", err)
	}
	if len(f.switches) != 0 || len(f.reads) != 0 {
		t.Errorf("switched %q, read %q", f.switches, f.reads)
	}
	s = fusionService(t, &boardRig{}, f, "motherboard")
	if got := call(t, s, "switchService", fusionOff); got["ok"] == true || len(f.switches) != 0 {
		t.Errorf("with the motherboard switched off: %v, %q", got, f.switches)
	}
}
