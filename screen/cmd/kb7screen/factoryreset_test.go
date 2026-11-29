// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"bytes"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/apply"
	"github.com/Bananenbaas/commander/screen/internal/defaults"
)

const (
	resetNeedsYes = "this erases everything stored on the KB7 and cannot be undone; add --yes to do it"
	resetDone     = "The KB7 is reset to factory settings.\n" +
		"Commander and kb7screen run leave it alone until kb7screen apply <config> --full.\n"
)

func TestParseFactoryReset(t *testing.T) {
	ok := []struct {
		args []string
		want command
	}{
		{[]string{"factory-reset", "cfg"}, command{name: "factory-reset", config: "cfg"}},
		{[]string{"factory-reset", "cfg", "--yes"}, command{name: "factory-reset", config: "cfg", yes: true}},
		{[]string{"factory-reset", "--yes", "cfg"}, command{name: "factory-reset", config: "cfg", yes: true}},
	}
	for _, c := range ok {
		got, err := parseArgs(c.args)
		if err != nil || got != c.want {
			t.Errorf("%v: got %+v, %v; want %+v", c.args, got, err, c.want)
		}
	}
	bad := [][]string{
		{"factory-reset"},
		{"factory-reset", "--yes"},
		{"factory-reset", "a", "b", "--yes"},
		{"factory-reset", "cfg", "--full"},
		{"factory-reset", "cfg", "--profile", "1"},
		// No other command takes --yes.
		{"defaults", "cfg", "--yes"},
		{"apply", "cfg", "--yes"},
		{"restore", "cfg", "--profile", "1", "--yes"},
		{"check", "--yes"},
	}
	for _, args := range bad {
		if c, err := parseArgs(args); err == nil {
			t.Errorf("%v: accepted as %+v", args, c)
		}
	}
	if _, err := parseArgs([]string{"defaults", "cfg", "--yes"}); err == nil || !strings.Contains(err.Error(), "defaults does not take --yes") {
		t.Errorf("defaults --yes: %v, want it to say that defaults does not take --yes", err)
	}
}

func TestUsageListsFactoryReset(t *testing.T) {
	for _, want := range []string{
		"  factory-reset <config> --yes   ",
		"cannot be undone",
		"check, read, apply, restore, defaults, factory-reset, background and",
	} {
		if !strings.Contains(usageText, want) {
			t.Errorf("the usage text lacks %q", want)
		}
	}
	for i, line := range strings.Split(usageText, "\n") {
		if len(line) > 80 {
			t.Errorf("line %d of the usage text is %d columns wide: %q", i+1, len(line), line)
		}
	}
}

// Without --yes nothing is done: the command says what it would do and that
// --yes is needed, before anything looks for Swarm II, the run lock or the
// keyboard.
func TestFactoryResetNeedsYes(t *testing.T) {
	dir := t.TempDir()
	var out, errOut bytes.Buffer
	if code := realMain([]string{"factory-reset", dir}, &out, &errOut); code != 1 {
		t.Fatalf("exit code %d", code)
	}
	if got, want := errOut.String(), "kb7screen: "+resetNeedsYes+"\n"; got != want {
		t.Fatalf("stderr: %q, want %q", got, want)
	}
	for _, want := range []string{"factory reset", "erases", "pictures and backgrounds", "apply <config> --full"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("stdout %q lacks %q", out.String(), want)
		}
	}
	if rest, changed := markers(t, dir); rest != "" || changed != "" {
		t.Errorf("rest %q, changed %q, want neither: nothing was done", rest, changed)
	}
}

func TestFactoryResetNeedsAFolder(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	for _, args := range [][]string{{"factory-reset", missing}, {"factory-reset", missing, "--yes"}} {
		var out, errOut bytes.Buffer
		if code := realMain(args, &out, &errOut); code != 1 {
			t.Fatalf("%v: exit code %d", args, code)
		}
		if !strings.Contains(errOut.String(), "is not a folder") {
			t.Fatalf("%v: stderr: %q", args, errOut.String())
		}
		if out.Len() != 0 {
			t.Fatalf("%v: stdout: %q", args, out.String())
		}
	}
}

// The end of a factory reset: a rest of the kind factory when it worked, the
// notice as unfinished when the reset was sent and the keyboard did not
// answer, and nothing when it never started.
func TestFactoryResetEnded(t *testing.T) {
	failed := errors.New("the keyboard did not answer after the reset: timeout")
	t.Run("worked", func(t *testing.T) {
		dir := t.TempDir()
		if err := defaults.SetChanged(dir, defaults.ChangedFound); err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		if err := factoryResetEnded(&out, dir, apply.Report{Began: true}, nil); err != nil {
			t.Fatal(err)
		}
		if rest, changed := markers(t, dir); rest != defaults.RestFactory || changed != "" {
			t.Errorf("rest %q, changed %q, want the rest on factory settings and no notice", rest, changed)
		}
		if got := out.String(); got != resetDone {
			t.Errorf("output %q, want %q", got, resetDone)
		}
	})
	t.Run("worked at rest", func(t *testing.T) {
		dir := t.TempDir()
		if err := defaults.SetRest(dir, defaults.RestDefaults); err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		if err := factoryResetEnded(&out, dir, apply.Report{Began: true}, nil); err != nil {
			t.Fatal(err)
		}
		if rest, _ := markers(t, dir); rest != defaults.RestFactory {
			t.Errorf("rest %q, want factory", rest)
		}
	})
	t.Run("no answer after the reset", func(t *testing.T) {
		dir := t.TempDir()
		var out bytes.Buffer
		if err := factoryResetEnded(&out, dir, apply.Report{Began: true}, failed); err != failed {
			t.Fatalf("factoryResetEnded = %v, want the failure", err)
		}
		if rest, changed := markers(t, dir); rest != "" || changed != defaults.ChangedUnfinished {
			t.Errorf("rest %q, changed %q, want no rest and unfinished", rest, changed)
		}
		if out.Len() != 0 {
			t.Errorf("output %q", out.String())
		}
	})
	t.Run("never started", func(t *testing.T) {
		dir := t.TempDir()
		if err := defaults.SetRest(dir, defaults.RestAsIs); err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		if err := factoryResetEnded(&out, dir, apply.Report{}, failed); err != failed {
			t.Fatalf("factoryResetEnded = %v, want the failure", err)
		}
		if rest, changed := markers(t, dir); rest != defaults.RestAsIs || changed != "" {
			t.Errorf("rest %q, changed %q, want everything as it was", rest, changed)
		}
	})
}

// A plain apply after a factory reset is refused with what is on the
// keyboard, and apply --full gets past it as past any rest.
func TestApplyAfterAFactoryResetIsRefused(t *testing.T) {
	dir := testConfig(t)
	if err := defaults.SetRest(dir, defaults.RestFactory); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	if code := realMain([]string{"apply", dir}, &out, &errOut); code != 1 {
		t.Fatalf("exit code %d", code)
	}
	want := "kb7screen: the KB7 is on factory settings and Commander is not using it; kb7screen apply <config> --full puts the Commander profiles on it again\n"
	if got := errOut.String(); got != want {
		t.Fatalf("stderr: %q, want %q", got, want)
	}
	if rest, err := refuseAtRest(dir, true); err != nil || !rest {
		t.Errorf("with --full: %v, %v, want the rest reported and no refusal", rest, err)
	}
	if rest, _ := markers(t, dir); rest != defaults.RestFactory {
		t.Errorf("rest %q afterwards, want it kept", rest)
	}
	// The rest ends once apply --full worked, as any other.
	if err := applied(&out, dir, true, nil); err != nil {
		t.Fatal(err)
	}
	if rest, _ := markers(t, dir); rest != "" {
		t.Errorf("rest %q after an apply --full that worked, want none", rest)
	}
}
