// SPDX-License-Identifier: GPL-2.0-or-later

package winsvc

import (
	"errors"
	"reflect"
	"syscall"
	"testing"
	"time"
)

// fakeOpened is a service for the switch, without Windows: what status
// answers comes from states, one per look (the last one repeats), and
// every call is recorded.
type fakeOpened struct {
	states   []uint32
	looks    int
	kind     uint32 // the start type
	calls    []string
	stopErr  error
	startErr error
	setErr   error
}

func (f *fakeOpened) status() (uint32, error) {
	f.calls = append(f.calls, "status")
	i := min(f.looks, len(f.states)-1)
	f.looks++
	return f.states[i], nil
}

func (f *fakeOpened) startType() (uint32, error) {
	f.calls = append(f.calls, "startType")
	return f.kind, nil
}

func (f *fakeOpened) setStart(v uint32) error {
	f.calls = append(f.calls, "setStart "+map[uint32]string{startTypeAuto: "auto", startTypeManual: "manual", 4: "disabled"}[v])
	if f.setErr != nil {
		return f.setErr
	}
	f.kind = v
	return nil
}

func (f *fakeOpened) stop() error {
	f.calls = append(f.calls, "stop")
	return f.stopErr
}

func (f *fakeOpened) start() error {
	f.calls = append(f.calls, "start")
	return f.startErr
}

// fakeClock moves only when the switch sleeps: no test waits.
func fakeClock() (clock, *time.Duration) {
	t0 := time.Date(2026, 12, 9, 22, 0, 0, 0, time.UTC)
	var slept time.Duration
	return clock{
		now:   func() time.Time { return t0.Add(slept) },
		sleep: func(d time.Duration) { slept += d },
	}, &slept
}

// seq is n looks of the same state.
func seq(s uint32, n int) []uint32 {
	out := make([]uint32, n)
	for i := range out {
		out[i] = s
	}
	return out
}

func switchErr(t *testing.T, err error) *SwitchError {
	t.Helper()
	var se *SwitchError
	if !errors.As(err, &se) {
		t.Fatalf("%v is not a *SwitchError", err)
	}
	return se
}

// TestOnWaitsUntilItRuns: On returns only once the service reports that
// it runs, polling as Off does for a stop.
func TestOnWaitsUntilItRuns(t *testing.T) {
	f := &fakeOpened{states: append([]uint32{stateStopped}, append(seq(stateStartPending, 8), stateRunning)...), kind: startTypeManual}
	c, slept := fakeClock()
	if err := switchOn(f, c); err != nil {
		t.Fatal(err)
	}
	want := []string{"status", "startType", "setStart auto", "start"}
	for i := 0; i < 9; i++ {
		want = append(want, "status")
	}
	if !reflect.DeepEqual(f.calls, want) {
		t.Fatalf("calls %v, want %v", f.calls, want)
	}
	if *slept != 8*pollEvery {
		t.Errorf("slept %v, want %v", *slept, 8*pollEvery)
	}
}

// TestOnFailsByStep: each way On fails names its step, and gives the
// start back when the service did not start.
func TestOnFailsByStep(t *testing.T) {
	denied := syscall.Errno(5)
	for _, c := range []struct {
		name     string
		f        *fakeOpened
		step     Step
		errno    uint32
		timeout  bool
		pending  bool
		notResp  bool
		lastCall string
	}{
		{"starting already", &fakeOpened{states: []uint32{stateStartPending}, kind: startTypeManual}, StepStatus, 0, false, true, false, "status"},
		{"stopping", &fakeOpened{states: []uint32{stateStopPending}, kind: startTypeManual}, StepStatus, 0, false, true, false, "status"},
		{"start type refused", &fakeOpened{states: []uint32{stateStopped}, kind: startTypeManual, setErr: denied}, StepSetStart, 5, false, false, false, "setStart auto"},
		{"start refused", &fakeOpened{states: []uint32{stateStopped}, kind: startTypeManual, startErr: syscall.Errno(1058)}, StepStart, 1058, false, false, false, "setStart manual"},
		{"start timed out", &fakeOpened{states: []uint32{stateStopped}, kind: startTypeManual, startErr: syscall.Errno(1053)}, StepStart, 1053, false, false, true, "setStart manual"},
		{"stopped again", &fakeOpened{states: []uint32{stateStopped, stateStartPending, stateStopped}, kind: startTypeManual}, StepStartWait, 0, false, false, false, "setStart manual"},
		{"never runs", &fakeOpened{states: append([]uint32{stateStopped}, seq(stateStartPending, 1000)...), kind: startTypeManual}, StepStartWait, 0, true, false, true, "status"},
	} {
		t.Run(c.name, func(t *testing.T) {
			clk, slept := fakeClock()
			se := switchErr(t, switchOn(c.f, clk))
			if se.Step != c.step || se.Errno != c.errno || se.Timeout != c.timeout || se.Pending != c.pending || se.NotResponding() != c.notResp {
				t.Fatalf("%+v (%v), want step %v errno %d timeout %v pending %v", se, se, c.step, c.errno, c.timeout, c.pending)
			}
			if last := c.f.calls[len(c.f.calls)-1]; last != c.lastCall {
				t.Errorf("last call %q, want %q (%v)", last, c.lastCall, c.f.calls)
			}
			for _, call := range c.f.calls {
				if call == "stop" {
					t.Errorf("On sent a stop: %v", c.f.calls)
				}
			}
			if c.pending && len(c.f.calls) != 1 {
				t.Errorf("a pending service got %v", c.f.calls)
			}
			if c.timeout && (*slept < startWait || *slept > startWait+2*pollEvery) {
				t.Errorf("waited %v, want about %v", *slept, startWait)
			}
		})
	}
}

// TestOnLeavesARunningServiceRunning: a service that runs gets its start
// set and no start.
func TestOnLeavesARunningServiceRunning(t *testing.T) {
	f := &fakeOpened{states: []uint32{stateRunning}, kind: startTypeManual}
	clk, _ := fakeClock()
	if err := switchOn(f, clk); err != nil {
		t.Fatal(err)
	}
	if want := []string{"status", "startType", "setStart auto"}; !reflect.DeepEqual(f.calls, want) {
		t.Fatalf("calls %v, want %v", f.calls, want)
	}
}

// TestOffWaitsAndFailsByStep: Off waits for the stop, sets the start only
// after it, sends nothing to a service that is starting or stopping, and
// names its step when it fails.
func TestOffWaitsAndFailsByStep(t *testing.T) {
	f := &fakeOpened{states: append([]uint32{stateRunning}, append(seq(stateStopPending, 3), stateStopped)...), kind: startTypeAuto}
	clk, _ := fakeClock()
	if err := switchOff(f, clk); err != nil {
		t.Fatal(err)
	}
	if want := []string{"status", "stop", "status", "status", "status", "status", "setStart manual"}; !reflect.DeepEqual(f.calls, want) {
		t.Fatalf("calls %v, want %v", f.calls, want)
	}

	for _, c := range []struct {
		name    string
		f       *fakeOpened
		step    Step
		errno   uint32
		timeout bool
		pending bool
		notResp bool
		calls   []string
	}{
		{"starting", &fakeOpened{states: []uint32{stateStartPending}}, StepStatus, 0, false, true, false, []string{"status"}},
		{"stopping", &fakeOpened{states: []uint32{stateStopPending}}, StepStatus, 0, false, true, false, []string{"status"}},
		{"control refused", &fakeOpened{states: []uint32{stateRunning}, stopErr: syscall.Errno(1061)}, StepStop, 1061, false, false, true, []string{"status", "stop"}},
		{"access denied", &fakeOpened{states: []uint32{stateRunning}, stopErr: syscall.Errno(5)}, StepStop, 5, false, false, false, []string{"status", "stop"}},
		{"start type refused", &fakeOpened{states: []uint32{stateStopped}, setErr: syscall.Errno(5)}, StepSetStart, 5, false, false, false, []string{"status", "setStart manual"}},
		{"start type refused after the stop", &fakeOpened{states: []uint32{stateRunning, stateStopped}, setErr: syscall.Errno(5)}, StepSetStart, 5, false, false, false, []string{"status", "stop", "status", "setStart manual", "start"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			clk, _ := fakeClock()
			se := switchErr(t, switchOff(c.f, clk))
			if se.Step != c.step || se.Errno != c.errno || se.Timeout != c.timeout || se.Pending != c.pending || se.NotResponding() != c.notResp {
				t.Fatalf("%+v (%v)", se, se)
			}
			if !reflect.DeepEqual(c.f.calls, c.calls) {
				t.Errorf("calls %v, want %v", c.f.calls, c.calls)
			}
		})
	}

	// A stop that never ends: the wait gives up after stopWait and leaves
	// the start as it was.
	f = &fakeOpened{states: append([]uint32{stateRunning}, seq(stateStopPending, 1000)...), kind: startTypeAuto}
	clk, slept := fakeClock()
	se := switchErr(t, switchOff(f, clk))
	if se.Step != StepStopWait || !se.Timeout || !se.NotResponding() {
		t.Fatalf("%+v", se)
	}
	if *slept < stopWait || *slept > stopWait+2*pollEvery {
		t.Errorf("waited %v", *slept)
	}
	if f.kind != startTypeAuto {
		t.Errorf("the start was changed after a stop that did not end")
	}
}

// TestSwitchErrorText keeps the log's words: the step, then the Windows
// error by number and symbolic name.
func TestSwitchErrorText(t *testing.T) {
	for _, c := range []struct {
		err  *SwitchError
		want string
	}{
		{&SwitchError{Step: StepStop, Errno: 1061}, "stop: Windows error 1061 (ERROR_SERVICE_CANNOT_ACCEPT_CTRL)"},
		{&SwitchError{Step: StepStart, Errno: 1053}, "start: Windows error 1053 (ERROR_SERVICE_REQUEST_TIMEOUT)"},
		{&SwitchError{Step: StepOpen, Errno: 5}, "open: Windows error 5 (ERROR_ACCESS_DENIED)"},
		{&SwitchError{Step: StepSetStart, Errno: 4321}, "set start: Windows error 4321"},
		{&SwitchError{Step: StepStopWait, Timeout: true}, "wait for stop: the service did not report it in time"},
		{&SwitchError{Step: StepStartWait, Err: errStoppedAgain}, "wait for start: the service stopped again before it ran"},
		{&SwitchError{Step: StepStatus, Pending: true}, "status: the service was starting or stopping, so nothing was sent to it"},
		{&SwitchError{Step: Step(99)}, "step 99: failed"},
	} {
		if got := c.err.Error(); got != c.want {
			t.Errorf("%+v: %q, want %q", c.err, got, c.want)
		}
	}
	// The step numbers travel in an exit code: they never change.
	for s, want := range map[Step]uint8{StepOpen: 1, StepStatus: 2, StepStop: 3, StepStopWait: 4, StepSetStart: 5, StepStart: 6, StepStartWait: 7,
		StepFind: 8, StepCheck: 9, StepWindow: 10, StepReadStartup: 11, StepRemoveStartup: 12, StepEnd: 13, StepEndWait: 14} {
		if uint8(s) != want || !s.Known() {
			t.Errorf("%v is %d, want %d", s, uint8(s), want)
		}
	}
	if StepNone.Known() || Step(15).Known() {
		t.Error("an unknown step counts as known")
	}
}
