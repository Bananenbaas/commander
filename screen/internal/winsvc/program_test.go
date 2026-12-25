// SPDX-License-Identifier: GPL-2.0-or-later

package winsvc

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

type fakeProgram struct {
	calls     []string
	list      []*fakeProcess
	openErr   error
	startup   []Start
	keyErr    error
	readErr   error
	removeErr error
	keys      int
}

func (p *fakeProgram) open() ([]process, error) {
	p.calls = append(p.calls, "open")
	var out []process
	for _, r := range p.list {
		r.in = p
		out = append(out, r)
	}
	return out, p.openErr
}

func (p *fakeProgram) openStartup() (startup, error) {
	if p.keyErr != nil {
		return nil, p.keyErr
	}
	p.keys++
	return p, nil
}

func (p *fakeProgram) close() { p.keys-- }

func (p *fakeProgram) read() (Start, error) {
	p.calls = append(p.calls, "read")
	st := p.startup[0]
	if len(p.startup) > 1 {
		p.startup = p.startup[1:]
	}
	return st, p.readErr
}

func (p *fakeProgram) remove() error {
	p.calls = append(p.calls, "remove")
	return p.removeErr
}

type fakeProcess struct {
	in        *fakeProgram
	other     bool
	checkErr  error
	window    bool
	opensAt   int
	windowErr error
	lastErr   error
	endErr    error
	asked     int
	looks     int
	closed    int
}

func (r *fakeProcess) expected() (bool, error) {
	r.in.calls = append(r.in.calls, "check")
	return !r.other, r.checkErr
}

func (r *fakeProcess) hasWindow() (bool, error) {
	r.in.calls = append(r.in.calls, "window")
	r.asked++
	if r.asked > 1 && r.lastErr != nil {
		return false, r.lastErr
	}
	return r.window || r.asked == r.opensAt, r.windowErr
}

func (r *fakeProcess) end() error {
	r.in.calls = append(r.in.calls, "end")
	return r.endErr
}

func (r *fakeProcess) ended() (bool, error) {
	r.looks--
	return r.looks < 0, nil
}

func (r *fakeProcess) close() { r.closed++ }

func programClock() clock {
	at := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	return clock{now: func() time.Time { return at }, sleep: func(d time.Duration) { at = at.Add(d) }}
}

func TestEndProgram(t *testing.T) {
	denied := syscall.Errno(5)
	for _, c := range []struct {
		name  string
		p     fakeProgram
		calls []string
		want  *SwitchError
	}{
		{"ends it and removes its startup entry", fakeProgram{list: []*fakeProcess{{looks: 3}}, startup: []Start{StartAuto, StartManual}},
			[]string{"open", "check", "window", "read", "remove", "window", "end", "read"}, nil},
		{"no startup entry counts as done", fakeProgram{list: []*fakeProcess{{}}, startup: []Start{StartManual}},
			[]string{"open", "check", "window", "read", "window", "end", "read"}, nil},
		{"a startup entry that comes back goes too", fakeProgram{list: []*fakeProcess{{}}, startup: []Start{StartAuto, StartAuto}},
			[]string{"open", "check", "window", "read", "remove", "window", "end", "read", "remove"}, nil},
		{"it has ended already", fakeProgram{startup: []Start{StartAuto, StartManual}},
			[]string{"open", "read", "remove", "read"}, nil},
		{"both of two", fakeProgram{list: []*fakeProcess{{}, {}}, startup: []Start{StartManual}},
			[]string{"open", "check", "check", "window", "window", "read", "window", "end", "window", "end", "read"}, nil},
		{"it ends by itself just before", fakeProgram{list: []*fakeProcess{{endErr: denied}}, startup: []Start{StartManual}},
			[]string{"open", "check", "window", "read", "window", "end", "read"}, nil},

		{"can't be opened", fakeProgram{openErr: denied, startup: []Start{StartAuto}},
			[]string{"open"}, &SwitchError{Step: StepFind, Errno: 5}},
		{"another program of that name", fakeProgram{list: []*fakeProcess{{}, {other: true}}, startup: []Start{StartAuto}},
			[]string{"open", "check", "check"}, &SwitchError{Step: StepCheck}},
		{"can't be checked", fakeProgram{list: []*fakeProcess{{checkErr: denied}}, startup: []Start{StartAuto}},
			[]string{"open", "check"}, &SwitchError{Step: StepCheck, Errno: 5}},
		{"its window is open", fakeProgram{list: []*fakeProcess{{window: true}}, startup: []Start{StartAuto}},
			[]string{"open", "check", "window"}, &SwitchError{Step: StepWindow}},
		{"no list of windows", fakeProgram{list: []*fakeProcess{{windowErr: denied}}, startup: []Start{StartAuto}},
			[]string{"open", "check", "window"}, &SwitchError{Step: StepWindow, Errno: 5}},
		{"its window opens during the switch", fakeProgram{list: []*fakeProcess{{opensAt: 2}}, startup: []Start{StartManual}},
			[]string{"open", "check", "window", "read", "window"}, &SwitchError{Step: StepWindow}},
		{"its window opens after the startup entry was removed", fakeProgram{list: []*fakeProcess{{opensAt: 2}}, startup: []Start{StartAuto}},
			[]string{"open", "check", "window", "read", "remove", "window"}, &SwitchError{Step: StepWindow}},
		{"no second list of windows", fakeProgram{list: []*fakeProcess{{lastErr: denied}}, startup: []Start{StartManual}},
			[]string{"open", "check", "window", "read", "window"}, &SwitchError{Step: StepWindow, Errno: 5}},
		{"the key of the startup entry can't be opened", fakeProgram{list: []*fakeProcess{{}}, keyErr: denied},
			[]string{"open", "check", "window"}, &SwitchError{Step: StepReadStartup, Errno: 5}},
		{"the startup entry starts something else", fakeProgram{list: []*fakeProcess{{}}, startup: []Start{StartOther}},
			[]string{"open", "check", "window", "read"}, &SwitchError{Step: StepReadStartup}},
		{"the startup entry can't be read", fakeProgram{list: []*fakeProcess{{}}, startup: []Start{StartOther}, readErr: denied},
			[]string{"open", "check", "window", "read"}, &SwitchError{Step: StepReadStartup, Errno: 5}},
		{"the startup entry can't be removed", fakeProgram{list: []*fakeProcess{{}}, startup: []Start{StartAuto}, removeErr: denied},
			[]string{"open", "check", "window", "read", "remove"}, &SwitchError{Step: StepRemoveStartup, Errno: 5}},
		{"can't be ended", fakeProgram{list: []*fakeProcess{{endErr: denied, looks: 1}}, startup: []Start{StartManual}},
			[]string{"open", "check", "window", "read", "window", "end"}, &SwitchError{Step: StepEnd, Errno: 5}},
		{"doesn't end", fakeProgram{list: []*fakeProcess{{looks: 1000}}, startup: []Start{StartManual}},
			[]string{"open", "check", "window", "read", "window", "end"}, &SwitchError{Step: StepEndWait, Timeout: true}},
	} {
		t.Run(c.name, func(t *testing.T) {
			clk := programClock()
			from := clk.now()
			err := endProgram(&c.p, clk)
			var got *SwitchError
			if errors.As(err, &got) {
				got = &SwitchError{Step: got.Step, Errno: got.Errno, Timeout: got.Timeout, Pending: got.Pending}
			} else if err != nil {
				t.Fatalf("%v is no *SwitchError", err)
			}
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("%+v, want %+v", got, c.want)
			}
			if !slices.Equal(c.p.calls, c.calls) {
				t.Errorf("asked %q, want %q", c.p.calls, c.calls)
			}
			if err != nil && slices.Contains(c.p.calls, "remove") && strings.Contains(err.Error(), "nothing was changed") {
				t.Errorf("%q after the startup entry was removed", err)
			}
			if waited := clk.now().Sub(from); waited > endWait+pollEvery {
				t.Errorf("waited %v", waited)
			}
			if c.p.keys != 0 {
				t.Errorf("%d keys left open", c.p.keys)
			}
			for i, r := range c.p.list {
				if r.closed != 1 {
					t.Errorf("process %d closed %d times", i, r.closed)
				}
			}
		})
	}
	if endWait != 10*time.Second || endWait > LongestSwitch {
		t.Errorf("endWait is %v", endWait)
	}
}

func TestStarts(t *testing.T) {
	const folder = `C:\Program Files (x86)\GIGABYTE\RGBFusion`
	const path = folder + `\RunLed.exe`
	for command, want := range map[string]bool{
		path:                     true,
		` ` + path + ` `:         true,
		`"` + path + `"`:         true,
		`"` + path + `" -logon`:  true,
		path + ` -logon`:         true,
		`c:\program files (x86)\gigabyte\rgbfusion\RUNLED.EXE`: true,

		``:                        false,
		`"`:                       false,
		`RunLed.exe`:              false,
		`"` + path:                false,
		`"` + path + `"x`:         false,
		path + `.exe`:             false,
		path + `\x`:               false,
		folder + `\SelLed.exe`:    false,
		folder + `2\RunLed.exe`:   false,
		`C:\Users\me\RunLed.exe`:  false,
		`cmd /c "` + path + `"`:   false,
		`%ProgramFiles(x86)%\GIGABYTE\RGBFusion\RunLed.exe`: false,
	} {
		if got := starts(command, path); got != want {
			t.Errorf("starts(%q) = %v", command, got)
		}
	}
}

func TestProgramFailuresSayWhy(t *testing.T) {
	for want, e := range map[string]SwitchError{
		"find program: Windows error 5 (ERROR_ACCESS_DENIED)":                         {Step: StepFind, Errno: 5},
		"check program: it isn't the program Commander knows, so nothing was changed": {Step: StepCheck},
		"look for window: its window is open, so it was left running":                 {Step: StepWindow},
		"read startup entry: it starts something else, so it was left as it is":       {Step: StepReadStartup},
		"remove startup entry: Windows error 5 (ERROR_ACCESS_DENIED)":                 {Step: StepRemoveStartup, Errno: 5},
		"end program: Windows error 5 (ERROR_ACCESS_DENIED)":                          {Step: StepEnd, Errno: 5},
		"wait for program to end: it did not end in time":                             {Step: StepEndWait, Timeout: true},
	} {
		if got := e.Error(); got != want {
			t.Errorf("%q, want %q", got, want)
		}
		if e.NotResponding() != (e.Step == StepEndWait) {
			t.Errorf("%s: not responding %v", want, e.NotResponding())
		}
		if e.WindowOpen() != (e.Step == StepWindow) {
			t.Errorf("%s: window open %v", want, e.WindowOpen())
		}
	}
	if (&SwitchError{Step: StepWindow, Errno: 5}).WindowOpen() {
		t.Error("windows that can't be listed count as an open window")
	}
}

func TestAProgramIsOnlySwitchedOff(t *testing.T) {
	f := &fakeBackend{}
	c := Control{Backend: f}
	if err := c.On("RGBFusion.exe"); !errors.Is(err, ErrOnlyOff) {
		t.Errorf("On: %v", err)
	}
	if err := c.Off("RGBFusion.exe"); err != nil {
		t.Error(err)
	}
	if want := []string{"off RGBFusion.exe"}; !slices.Equal(f.calls, want) {
		t.Errorf("the backend got %q, want %q", f.calls, want)
	}
}
