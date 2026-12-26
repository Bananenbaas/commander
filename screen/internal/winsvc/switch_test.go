// SPDX-License-Identifier: GPL-2.0-or-later

package winsvc

import (
	"errors"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"
)

type fakeOpened struct {
	states   []uint32
	looks    int
	kind     Start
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

func (f *fakeOpened) startType() (Start, error) {
	f.calls = append(f.calls, "startType")
	return f.kind, nil
}

func (f *fakeOpened) setStart(v Start) error {
	f.calls = append(f.calls, "setStart "+map[Start]string{StartAuto: "auto", StartManual: "manual", StartDisabled: "disabled"}[v])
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

func fakeClock() (clock, *time.Duration) {
	t0 := time.Date(2026, 12, 9, 22, 0, 0, 0, time.UTC)
	var slept time.Duration
	return clock{
		now:   func() time.Time { return t0.Add(slept) },
		sleep: func(d time.Duration) { slept += d },
	}, &slept
}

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

func TestOnWaitsUntilItRuns(t *testing.T) {
	f := &fakeOpened{states: append([]uint32{stateStopped}, append(seq(stateStartPending, 8), stateRunning)...), kind: StartManual}
	c, slept := fakeClock()
	if err := switchOn(f, c, StartAuto); err != nil {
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
		{"starting already", &fakeOpened{states: []uint32{stateStartPending}, kind: StartManual}, StepStatus, 0, false, true, false, "status"},
		{"stopping", &fakeOpened{states: []uint32{stateStopPending}, kind: StartManual}, StepStatus, 0, false, true, false, "status"},
		{"start type refused", &fakeOpened{states: []uint32{stateStopped}, kind: StartManual, setErr: denied}, StepSetStart, 5, false, false, false, "setStart auto"},
		{"start refused", &fakeOpened{states: []uint32{stateStopped}, kind: StartManual, startErr: syscall.Errno(1058)}, StepStart, 1058, false, false, false, "setStart manual"},
		{"start timed out", &fakeOpened{states: []uint32{stateStopped}, kind: StartManual, startErr: syscall.Errno(1053)}, StepStart, 1053, false, false, true, "setStart manual"},
		{"stopped again", &fakeOpened{states: []uint32{stateStopped, stateStartPending, stateStopped}, kind: StartManual}, StepStartWait, 0, false, false, false, "setStart manual"},
		{"never runs", &fakeOpened{states: append([]uint32{stateStopped}, seq(stateStartPending, 1000)...), kind: StartManual}, StepStartWait, 0, true, false, true, "status"},
	} {
		t.Run(c.name, func(t *testing.T) {
			clk, slept := fakeClock()
			se := switchErr(t, switchOn(c.f, clk, StartAuto))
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

func TestOnLeavesARunningServiceRunning(t *testing.T) {
	f := &fakeOpened{states: []uint32{stateRunning}, kind: StartManual}
	clk, _ := fakeClock()
	if err := switchOn(f, clk, StartAuto); err != nil {
		t.Fatal(err)
	}
	if want := []string{"status", "startType", "setStart auto"}; !reflect.DeepEqual(f.calls, want) {
		t.Fatalf("calls %v, want %v", f.calls, want)
	}
}

func TestOffWaitsAndFailsByStep(t *testing.T) {
	f := &fakeOpened{states: append([]uint32{stateRunning}, append(seq(stateStopPending, 3), stateStopped)...), kind: StartAuto}
	clk, _ := fakeClock()
	if err := switchOff(f, clk); err != nil {
		t.Fatal(err)
	}
	if want := []string{"status", "startType", "stop", "status", "status", "status", "status", "setStart manual"}; !reflect.DeepEqual(f.calls, want) {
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
		{"control refused", &fakeOpened{states: []uint32{stateRunning}, kind: StartAuto, stopErr: syscall.Errno(1061)}, StepStop, 1061, false, false, true, []string{"status", "startType", "stop", "setStart manual"}},
		{"access denied", &fakeOpened{states: []uint32{stateRunning}, kind: StartAuto, stopErr: syscall.Errno(5)}, StepStop, 5, false, false, false, []string{"status", "startType", "stop"}},
		{"start type refused", &fakeOpened{states: []uint32{stateStopped}, kind: StartAuto, setErr: syscall.Errno(5)}, StepSetStart, 5, false, false, false, []string{"status", "startType", "setStart manual"}},
		{"start type refused after the stop", &fakeOpened{states: []uint32{stateRunning, stateStopped}, kind: StartAuto, setErr: syscall.Errno(5)}, StepSetStart, 5, false, false, false, []string{"status", "startType", "stop", "status", "setStart manual", "start"}},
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

	f = &fakeOpened{states: append([]uint32{stateRunning}, seq(stateStopPending, 1000)...), kind: StartAuto}
	clk, slept := fakeClock()
	se := switchErr(t, switchOff(f, clk))
	if se.Step != StepStopWait || !se.Timeout || !se.NotResponding() {
		t.Fatalf("%+v", se)
	}
	if *slept < stopWait || *slept > stopWait+2*pollEvery {
		t.Errorf("waited %v", *slept)
	}
	if f.kind != StartManual {
		t.Errorf("the start stayed Automatic after a stop that did not end")
	}
}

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

func TestLongestSwitchCoversEveryWait(t *testing.T) {
	const oneControl = 30 * time.Second
	for name, longest := range map[string]time.Duration{
		"off, with the start sent back": oneControl + stopWait + oneControl,
		"on":                            oneControl + startWait,
		"a program":                     endWait,
	} {
		if LongestSwitch <= longest {
			t.Errorf("%s can take %v, LongestSwitch is %v", name, longest, LongestSwitch)
		}
	}
}

func TestStuckStop(t *testing.T) {
	for _, n := range []syscall.Errno{1061, 1053, 0} {
		for _, setErr := range []error{nil, syscall.Errno(5)} {
			f := &fakeOpened{states: []uint32{stateRunning, stateStopPending}, kind: StartAuto, setErr: setErr}
			if n != 0 {
				f.stopErr = n
			}
			c, _ := fakeClock()
			se := switchErr(t, switchOff(f, c))
			if se.Manual != (setErr == nil) || se.Errno != uint32(n) || se.Timeout != (n == 0) || !se.NotResponding() {
				t.Errorf("stop %d: %v", n, se)
			}
			if f.calls[len(f.calls)-1] != "setStart manual" || (f.kind == StartManual) != (setErr == nil) {
				t.Errorf("stop %d, set %v: %v", n, setErr, f.calls)
			}
			if setErr != nil && !strings.Contains(se.Error(), "Windows error 5 ") {
				t.Errorf("lost second failure: %v", se)
			}
		}
	}
}

func TestRestartFailedAfterStop(t *testing.T) {
	f := &fakeOpened{states: []uint32{stateRunning, stateStopped}, kind: StartAuto, setErr: syscall.Errno(5), startErr: syscall.Errno(1053)}
	c, _ := fakeClock()
	se := switchErr(t, switchOff(f, c))
	if se.Step != StepSetStart || se.Errno != 5 || !strings.Contains(se.Error(), "1053") {
		t.Fatalf("%v", se)
	}
}

func TestDisabledAndUnknown(t *testing.T) {
	for _, mode := range []Start{StartDisabled, StartOther} {
		for _, on := range []bool{false, true} {
			f := &fakeOpened{states: []uint32{stateRunning}, kind: mode}
			c, _ := fakeClock()
			var err error
			if on {
				err = switchOn(f, c, StartAuto)
			} else {
				err = switchOff(f, c)
			}
			if err == nil || !reflect.DeepEqual(f.calls, []string{"status", "startType"}) {
				t.Fatal(mode, on, err, f.calls)
			}
		}
	}
}

func TestRestoreStart(t *testing.T) {
	for _, mode := range []Start{StartManual, StartAuto, StartDelayed} {
		f := &fakeOpened{states: []uint32{stateStopped, stateRunning}, kind: StartManual}
		c, _ := fakeClock()
		if err := switchOn(f, c, mode); err != nil || f.kind != mode {
			t.Fatal(mode, err, f.calls)
		}
	}
}
