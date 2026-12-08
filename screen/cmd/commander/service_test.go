// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"errors"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/winsvc"
)

const lampService = "logi_lamparray_service"

// padService is the DisplayPad's service in the table.
const padService = "BaseCampService"

// fakeServices records what the elevated run asks of Windows. No test
// touches a real service.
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

func (f *fakeServices) On(name string) error {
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
	} {
		got, err := parseService(c.args)
		if err != nil || got != c.want {
			t.Errorf("%q: %+v, %v, want %+v", c.args, got, err, c.want)
		}
		// What Commander starts is what the run reads.
		if back := serviceCommand(c.want); !reflect.DeepEqual(back, c.args) {
			t.Errorf("serviceCommand(%+v) = %q, want %q", c.want, back, c.args)
		}
	}
}

// TestServiceRunRefusesEverythingElse keeps the elevated run to its one
// form: the flag, off or on, and a name of the table. Anything else ends
// with the code for bad arguments before anything is asked of Windows.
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

// TestServiceRunDoesOneChange keeps the run to one call and its exit code
// to what happened.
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
}

// TestServiceRunComesFirst keeps the elevated run in front of everything
// else Commander does at its start: its test is the first statement of
// commander, so no settings, log, device or window comes before it, and it
// returns straight away.
func TestServiceRunComesFirst(t *testing.T) {
	b, err := os.ReadFile("main_windows.go")
	if err != nil {
		t.Fatal(err)
	}
	src := strings.ReplaceAll(string(b), "\r\n", "\n")
	fn := regexp.MustCompile(`(?s)\nfunc commander\(args \[\]string\) int \{\n(.*?)\n\}\n`).FindStringSubmatch(src)
	if fn == nil {
		t.Fatal("main_windows.go has no func commander")
	}
	var code []string
	for _, line := range strings.Split(fn[1], "\n") {
		if l := strings.TrimSpace(line); l != "" && !strings.HasPrefix(l, "//") {
			code = append(code, l)
		}
	}
	want := []string{"if hasService(args) {", "return runService(args, winsvc.Control{})", "}"}
	if len(code) < len(want) || !reflect.DeepEqual(code[:len(want)], want) {
		t.Fatalf("commander starts with %q, want %q", code[:min(len(code), len(want))], want)
	}
	// The run itself is the three calls of runService and nothing more.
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

// TestOnlyTheWindowCallSwitches keeps the switch behind the button:
// switchService is named in one place outside its own file, the window
// call's dependency.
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
	if want := []string{"window_windows.go: switchService("}; !reflect.DeepEqual(found, want) {
		t.Errorf("the switch is used in %q, want %q", found, want)
	}
}
