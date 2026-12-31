// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"errors"
	"fmt"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/appdata"
	"github.com/Bananenbaas/commander/screen/internal/winsvc"
)

const lampService = "logi_lamparray_service"

const padService = "BaseCampService"

const fusionApp = "RGBFusion.exe"

type fakeServices struct {
	calls []string
	fail  error
}

func (f *fakeServices) State(name string) (winsvc.State, error) {
	f.calls = append(f.calls, "state "+name)
	return winsvc.State{}, nil
}

func (f *fakeServices) Off(name string) error {
	f.calls = append(f.calls, "off "+name)
	return f.fail
}

func (f *fakeServices) On(name string, mode winsvc.Start) error {
	f.calls = append(f.calls, "on "+name)
	return f.fail
}

func TestParseService(t *testing.T) {
	for _, c := range []struct {
		args []string
		want serviceArgs
	}{
		{[]string{"--service", "off", lampService}, serviceArgs{name: lampService}},
		{[]string{"--service", "on", lampService}, serviceArgs{on: true, name: lampService}},
		{[]string{"--service", "off", padService}, serviceArgs{name: padService}},
		{[]string{"--service", "on", padService}, serviceArgs{on: true, name: padService}},
		{[]string{"--service", "off", fusionApp}, serviceArgs{name: fusionApp}},
	} {
		got, err := parseService(c.args)
		if err != nil || got != c.want {
			t.Errorf("%q: %+v, %v, want %+v", c.args, got, err, c.want)
		}
		if back := serviceCommand(c.want); !reflect.DeepEqual(back, c.args) {
			t.Errorf("serviceCommand(%+v) = %q, want %q", c.want, back, c.args)
		}
	}
}

func TestServiceRunRefusesEverythingElse(t *testing.T) {
	for _, args := range [][]string{
		{"--service"},
		{"--service", "off"},
		{"--service", lampService},
		{"--service", "off", lampService, "extra"},
		{"--service", "off", lampService, "--window"},
		{"--service", "stop", lampService},
		{"--service", "OFF", lampService},
		{"--service", "restart", lampService},
		{"--service", "delete", lampService},
		{"--service", "", lampService},
		{"--service", "off", ""},
		{"--service", "off", "Spooler"},
		{"--service", "on", "WinDefend"},
		{"--service", "on", lampService, "disabled"},
		{"--service", "on", lampService, ""},
		{"--service", "on", lampService, "MANUAL"},
		{"--service", "off", padService, "manual"},
		{"--service", "on", fusionApp, "manual"},
		{"--service", "off", "LOGI_LAMPARRAY_SERVICE"},
		{"--service", "off", lampService + " "},
		{"--service", "off", "Logitech LampArray Service"},
		{"--service", lampService, "off"},
		{"off", "--service", lampService},
		{"off", lampService, "--service"},
		{`C:\config`, "--service", "off", lampService},
		{"--service", "off", lampService, `C:\config`},
		{"--setup", "--service", "off"},
		{"--service", "off", padService, "extra"},
		{"--service", "stop", padService},
		{"--service", "delete", padService},
		{"--service", padService, "on"},
		{"--service", "off", "basecampservice"},
		{"--service", "off", "BASECAMPSERVICE"},
		{"--service", "off", padService + " "},
		{"--service", "off", "BaseCamp.Service.exe"},
		{"--service", "off", "Base Camp service"},
		{"--service", "off", "displaypad"},
		{"--service", "on", "g703"},
		{"--service", "on", fusionApp},
		{"--service", "off", fusionApp, "27016"},
		{"--service", "off", fusionApp, `Software\Microsoft\Windows\CurrentVersion\RunOnce`},
		{"--service", "off", "rgbfusion.exe"},
		{"--service", "off", `C:\Temp\RGBFusion.exe`},
		{"--service", "off", "SelLed.exe"},
		{"--service", "off", "motherboard"},
	} {
		if !hasService(args) {
			t.Errorf("%q is not taken as the service run", args)
		}
		if _, err := parseService(args); !errors.Is(err, errBadService) {
			t.Errorf("parseService(%q): %v, want errBadService", args, err)
		}
		f := &fakeServices{}
		if code := runService(args, winsvc.Control{Backend: f}); code != serviceBadArgs {
			t.Errorf("runService(%q) = %d, want %d", args, code, serviceBadArgs)
		}
		if len(f.calls) != 0 {
			t.Errorf("%q reached Windows: %v", args, f.calls)
		}
	}
	for _, args := range [][]string{nil, {`C:\config`}, {"--window"}, {"--updated-from", "v0.1.0"}, {"--services"}, {"service"}} {
		if hasService(args) {
			t.Errorf("%q is taken as the service run", args)
		}
	}
}

func TestServiceRunDoesOneChange(t *testing.T) {
	for _, c := range []struct {
		action string
		name   string
		fail   error
		code   int
	}{
		{"off", lampService, nil, serviceDone},
		{"on", lampService, nil, serviceDone},
		{"off", lampService, errors.New("access denied"), serviceFailed},
		{"on", lampService, errors.New("access denied"), serviceFailed},
		{"off", padService, nil, serviceDone},
		{"on", padService, nil, serviceDone},
		{"off", padService, errors.New("access denied"), serviceFailed},
		{"on", padService, errors.New("access denied"), serviceFailed},
		{"off", fusionApp, nil, serviceDone},
		{"off", fusionApp, errors.New("access denied"), serviceFailed},
	} {
		f := &fakeServices{fail: c.fail}
		code := runService([]string{"--service", c.action, c.name}, winsvc.Control{Backend: f})
		if code != c.code {
			t.Errorf("%s %s (%v): code %d, want %d", c.action, c.name, c.fail, code, c.code)
		}
		if want := []string{c.action + " " + c.name}; !reflect.DeepEqual(f.calls, want) {
			t.Errorf("%s %s: Windows got %v, want %v", c.action, c.name, f.calls, want)
		}
	}
	if serviceDone != 0 || serviceFailed == 0 || serviceBadArgs == 0 || serviceFailed == serviceBadArgs {
		t.Error("the exit codes do not tell success from failure")
	}

	f := &fakeServices{fail: &winsvc.SwitchError{Step: winsvc.StepStop, Errno: 1061, Err: errors.New("localized text")}}
	code := runService([]string{"--service", "off", padService}, winsvc.Control{Backend: f})
	if code != 0x10030425 {
		t.Fatalf("code 0x%08X, want 0x10030425", code)
	}
	err := exitError(uint32(code))
	if got, want := err.Error(), "stop: Windows error 1061 (ERROR_SERVICE_CANNOT_ACCEPT_CTRL)"; got != want {
		t.Errorf("Commander reads %q, want %q", got, want)
	}
}

func TestExitCodeCarriesTheFailure(t *testing.T) {
	for _, e := range []winsvc.SwitchError{
		{Step: winsvc.StepOpen, Errno: 5},
		{Step: winsvc.StepOpen, Errno: 1060},
		{Step: winsvc.StepStatus, Pending: true},
		{Step: winsvc.StepStop, Errno: 1061},
		{Step: winsvc.StepStopWait, Timeout: true},
		{Step: winsvc.StepSetStart, Errno: 5},
		{Step: winsvc.StepStart, Errno: 1053},
		{Step: winsvc.StepStart, Errno: 0xFFFF},
		{Step: winsvc.StepStartWait},
		{Step: winsvc.StepStartWait, Timeout: true},
		{Step: winsvc.StepFind, Errno: 5},
		{Step: winsvc.StepCheck},
		{Step: winsvc.StepWindow},
		{Step: winsvc.StepReadStartup},
		{Step: winsvc.StepRemoveStartup, Errno: 5},
		{Step: winsvc.StepEnd, Errno: 5},
		{Step: winsvc.StepEndWait, Timeout: true},
	} {
		code := encodeFailure(&e)
		if code == serviceDone || code == serviceFailed || code == serviceBadArgs || code&0x80000000 != 0 {
			t.Errorf("%+v: code 0x%08X is one of the other codes or a crash's", e, code)
		}
		var back *winsvc.SwitchError
		if err := exitError(code); !errors.As(err, &back) {
			t.Fatalf("%+v: 0x%08X reads as %v", e, code, err)
		}
		if *back != e {
			t.Errorf("%+v: 0x%08X reads as %+v", e, code, *back)
		}
		if back.NotResponding() != e.NotResponding() {
			t.Errorf("%+v: not responding %v after the code", e, back.NotResponding())
		}
		if back.WindowOpen() != e.WindowOpen() {
			t.Errorf("%+v: window open %v after the code", e, back.WindowOpen())
		}
	}
	for e, want := range map[winsvc.SwitchError]uint32{
		{Step: winsvc.StepStop, Errno: 1061}:       0x10030425,
		{Step: winsvc.StepStopWait, Timeout: true}: 0x11040000,
		{Step: winsvc.StepStatus, Pending: true}:   0x12020000,
		{Step: winsvc.StepWindow}:                  0x100A0000,
		{Step: winsvc.StepEndWait, Timeout: true}:  0x110E0000,
	} {
		if got := encodeFailure(&e); got != want {
			t.Errorf("%+v: 0x%08X, want 0x%08X", e, got, want)
		}
	}
	big := encodeFailure(&winsvc.SwitchError{Step: winsvc.StepStart, Errno: 0x80070005})
	if got := exitError(big).(*winsvc.SwitchError); got.Errno != 0 || got.Step != winsvc.StepStart {
		t.Errorf("a large Windows error reads as %+v", got)
	}

	if err := exitError(serviceDone); err != nil {
		t.Errorf("0 reads as %v", err)
	}
	if serviceBadArgs == 2 || serviceBadArgs&0xF0000000 != 0x10000000 {
		t.Errorf("bad arguments end with 0x%08X, a code a crash can give", serviceBadArgs)
	}
	if got, want := exitError(serviceBadArgs).Error(), "the run with administrator rights did not take its arguments"; got != want {
		t.Errorf("bad arguments read as %q, want %q", got, want)
	}
	if got, want := exitError(2).Error(), "the run with administrator rights ended with code 0x00000002"; got != want {
		t.Errorf("a plain 2 reads as %q, want %q", got, want)
	}
	for _, code := range []uint32{serviceFailed, serviceBadArgs, 2, 3, 259, 0xC0000005, 0x10000000, 0x100F0000, 0x20030425, 0x14030425, 0x90030425, 0x40010004, 0x40000015} {
		err := exitError(code)
		var se *winsvc.SwitchError
		if err == nil || errors.As(err, &se) {
			t.Errorf("0x%08X reads as %v", code, err)
		}
	}
}

func TestServiceRunComesFirst(t *testing.T) {
	b, err := os.ReadFile("main_windows.go")
	if err != nil {
		t.Fatal(err)
	}
	src := strings.ReplaceAll(string(b), "\r\n", "\n")
	fn := regexp.MustCompile(`(?s)\nfunc commander\(c \*commanderRun, args \[\]string\) int \{\n(.*?)\n\}\n`).FindStringSubmatch(src)
	if fn == nil {
		t.Fatal("main_windows.go has no func commander")
	}
	var code []string
	for _, line := range strings.Split(fn[1], "\n") {
		if l := strings.TrimSpace(line); l != "" && !strings.HasPrefix(l, "//") {
			code = append(code, l)
		}
	}
	want := []string{
		"if isTestVersion && hasService(args) {", "return 1", "}",
		"if hasService(args) {", "return runService(args, winsvc.Control{})", "}",
	}
	if len(code) < len(want) || !reflect.DeepEqual(code[:len(want)], want) {
		t.Fatalf("commander starts with %q, want %q", code[:min(len(code), len(want))], want)
	}
	s, err := os.ReadFile("service.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"appdata", "hidpp", "mouse.", "os.", "logf", "messageBox", "exec."} {
		if strings.Contains(string(s), bad) {
			t.Errorf("service.go uses %s", bad)
		}
	}
}

func TestOnlyTheWindowCallSwitches(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	use := regexp.MustCompile(`\b(switchService|runElevated)\(`)
	var found []string
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") || name == "service_windows.go" {
			continue
		}
		b, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range use.FindAllString(string(b), -1) {
			found = append(found, name+": "+m)
		}
	}
	if want := []string{"outside_windows.go: switchService("}; !reflect.DeepEqual(found, want) {
		t.Errorf("the switch is used in %q, want %q", found, want)
	}
}

func TestServiceModeAcrossRuns(t *testing.T) {
	for _, mode := range []winsvc.Start{winsvc.StartAuto, winsvc.StartManual, winsvc.StartDelayed} {
		t.Run(fmt.Sprint(mode), func(t *testing.T) {
			appdata.SetPortable(t.TempDir())
			defer appdata.SetPortable("")
			st := winsvc.State{Installed: true, Running: true, Start: mode}
			read := func(string) (winsvc.State, error) { return st, nil }
			denied := true
			change := func(sa serviceArgs) error {
				if !sa.on {
					if got, err := appdata.ServiceStart(sa.name); err != nil || got == "" {
						t.Fatalf("before Off: %q, %v", got, err)
					}
					st.Start = winsvc.StartManual
					return nil
				}
				if sa.startMode() != mode {
					t.Fatalf("restoring %v, want %v", sa.startMode(), mode)
				}
				if denied {
					return winsvc.ErrRefused
				}
				return nil
			}
			for _, on := range []bool{false, false, true, true} {
				err := switchWithSettings(padService, on, read, change)
				if on && denied {
					if !errors.Is(err, winsvc.ErrRefused) {
						t.Fatal(err)
					}
					denied = false
				} else if err != nil {
					t.Fatal(err)
				}
			}
			if got, err := appdata.ServiceStart(padService); err != nil || got != "" {
				t.Fatalf("after On: %q, %v", got, err)
			}
		})
	}
}

func TestPartialExit(t *testing.T) {
	for _, e := range []winsvc.SwitchError{
		{Step: winsvc.StepStop, Errno: 1061, Manual: true},
		{Step: winsvc.StepStopWait, Timeout: true, Manual: true},
		{Step: winsvc.StepStopWait, Timeout: true, Also: &winsvc.SwitchError{Step: winsvc.StepSetStart, Errno: 5}},
		{Step: winsvc.StepStop, Errno: 1053, Also: &winsvc.SwitchError{Step: winsvc.StepSetStart, Errno: 5}},
		{Step: winsvc.StepSetStart, Errno: 5, Also: &winsvc.SwitchError{Step: winsvc.StepStart, Errno: 1053}},
	} {
		err := exitError(encodeFailure(&e))
		if !reflect.DeepEqual(err, &e) {
			t.Errorf("%v became %v", e, err)
		}
	}
}

func TestServiceModeArguments(t *testing.T) {
	for _, mode := range []string{"manual", "delayed"} {
		want := serviceArgs{name: lampService, on: true, mode: mode}
		if got, err := parseService(serviceCommand(want)); err != nil || got != want {
			t.Fatal(got, err)
		}
	}
}

func TestIndependentStartupTypes(t *testing.T) {
	appdata.SetPortable(t.TempDir())
	defer appdata.SetPortable("")
	read := func(name string) (winsvc.State, error) {
		mode := winsvc.StartManual
		if name == lampService {
			mode = winsvc.StartDisabled
		}
		return winsvc.State{Installed: true, Start: mode}, nil
	}
	if err := switchWithSettings(lampService, false, read, func(serviceArgs) error { t.Fatal("disabled"); return nil }); err == nil {
		t.Fatal("disabled accepted")
	}
	if err := appdata.SaveServiceStart(lampService, "manual"); err != nil {
		t.Fatal(err)
	}
	if err := switchWithSettings(padService, true, read, func(sa serviceArgs) error {
		if sa.startMode() != winsvc.StartAuto {
			t.Fatalf("default: %+v", sa)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if got, err := appdata.ServiceStart(lampService); err != nil || got != "manual" {
		t.Fatalf("other service: %q, %v", got, err)
	}
}

func TestServiceStartBeforePermission(t *testing.T) {
	appdata.SetPortable(t.TempDir())
	defer appdata.SetPortable("")
	read := func(string) (winsvc.State, error) {
		return winsvc.State{Installed: true, Running: true, Start: winsvc.StartDelayed}, nil
	}
	fail := winsvc.ErrRefused
	switchOff := func() error {
		return switchWithSettings(lampService, false, read, func(sa serviceArgs) error { return fail })
	}
	if err := switchOff(); !errors.Is(err, winsvc.ErrRefused) {
		t.Fatal(err)
	}
	if got, err := appdata.ServiceStart(lampService); err != nil || got != "" {
		t.Fatal(got, err)
	}
	fail = &winsvc.SwitchError{Step: winsvc.StepStop, Errno: 1053, Manual: true}
	if err := switchOff(); err != fail {
		t.Fatal(err)
	}
	if got, err := appdata.ServiceStart(lampService); err != nil || got != "delayed" {
		t.Fatal(got, err)
	}
}
