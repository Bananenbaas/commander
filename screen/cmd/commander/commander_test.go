// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/Bananenbaas/commander/screen/internal/access"
	"github.com/Bananenbaas/commander/screen/internal/apply"
	"github.com/Bananenbaas/commander/screen/internal/defaults"
	"github.com/Bananenbaas/commander/screen/internal/ledger"
	"github.com/Bananenbaas/commander/screen/internal/run"
	"github.com/Bananenbaas/commander/screen/internal/runlock"
	"github.com/Bananenbaas/commander/screen/internal/supervisor"
)

var none = run.Status{Profile: -1}

func TestTipFor(t *testing.T) {
	cases := []struct {
		st   supervisor.State
		want string
	}{
		{supervisor.State{Phase: supervisor.Starting, Run: none}, "Commander: Starting"},
		{supervisor.State{Phase: supervisor.Running, Run: none}, "Commander: Starting"},
		{supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: 3}}, "Commander: Profile 4"},
		{supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: 0}}, "Commander: Profile 1"},
		{supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: 1, Name: "SC"}}, "Commander: SC"},
		{supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: -1, Waiting: "keyboard"}}, "Commander: KB7 not connected"},
		{supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: -1, Waiting: "Swarm II"}}, "Commander: Waiting for Swarm II to close"},
		{supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: -1, Waiting: "lunch"}}, "Commander: Waiting for lunch"},
		{supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: -1, Waiting: run.WaitReplug}}, "Commander: KB7 not responding"},
		// A reload that failed keeps the old configuration running; the
		// balloon says so, the tip keeps showing the loop.
		{supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: 2}, Err: "Could not reload the configuration"}, "Commander: Profile 3"},
		{supervisor.State{Phase: supervisor.Applying, Run: none}, "Commander: Saving to the KB7"},
		// Work for the defaults puts no buttons on the keyboard.
		{supervisor.State{Phase: supervisor.Applying, Run: none, Defaults: true}, "Commander: Working on the KB7"},
		// Once the work says how far it is, the tooltip shows the line of the
		// window's progress bar.
		{supervisor.State{Phase: supervisor.Applying, Run: none, Progress: apply.Progress{Stage: apply.StagePictures, Done: 6, Total: 13}},
			"Commander: Sending pictures to the KB7: 7 of 13"},
		{supervisor.State{Phase: supervisor.Applying, Run: none, Progress: apply.Progress{Stage: apply.StageButtons, Done: 1, Total: 3}},
			"Commander: Saving buttons: profile 2 of 3"},
		{supervisor.State{Phase: supervisor.Applying, Run: none, Progress: apply.Progress{Stage: apply.StageStored}},
			"Commander: Saving lighting and names"},
		{supervisor.State{Phase: supervisor.Applying, Run: none, Defaults: true, Progress: apply.Progress{Stage: apply.StageDefaults, Done: 1, Total: 5}},
			"Commander: Restoring default settings: profile 2 of 5"},
		{supervisor.State{Phase: supervisor.Applying, Run: none, Progress: apply.Progress{Stage: apply.StageFinishing}},
			"Commander: Finishing"},
		{supervisor.State{Phase: supervisor.Failed, Run: none, Err: "layout.toml: line 3: bad key"}, "Commander: KB7 error"},
		{supervisor.State{Phase: supervisor.Failed, Run: none}, "Commander: KB7 error"},
		{supervisor.State{Phase: supervisor.Stopped, Run: none}, "Commander: Stopped"},
		{supervisor.State{Phase: supervisor.Resting, Run: none, Rest: true}, "Commander: KB7 on default settings"},
		{supervisor.State{Phase: supervisor.Resting, Run: none, Rest: true, RestKind: defaults.RestDefaults}, "Commander: KB7 on default settings"},
		{supervisor.State{Phase: supervisor.Resting, Run: none, Rest: true, RestKind: defaults.RestAsIs}, "Commander: KB7 not in use by Commander"},
		{supervisor.State{Phase: supervisor.Resting, Run: none, Rest: true, RestKind: defaults.RestFactory}, "Commander: KB7 on factory settings"},
	}
	for _, c := range cases {
		if got := tipFor(c.st, kb7Product); got != c.want {
			t.Errorf("tipFor(%+v) = %q, want %q", c.st, got, c.want)
		}
	}
}

func units(s string) int { return len(utf16.Encode([]rune(s))) }

func TestTipForLongStatus(t *testing.T) {
	long := strings.Repeat("the configuration cannot be loaded ", 10)
	got := tipFor(supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: 1, Name: long}}, kb7Product)
	if n := units(got); n != 127 {
		t.Errorf("tip of %d UTF-16 units, want 127: %q", n, got)
	}
	if !strings.HasPrefix(got, "Commander: the configuration cannot be loaded") || !strings.HasSuffix(got, "…") {
		t.Errorf("tip %q not the start of the error with an ellipsis", got)
	}

	// A character outside the BMP takes two units and is never split.
	emoji := strings.Repeat("\U0001F600", 80)
	got = tipFor(supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: 1, Name: emoji}}, kb7Product)
	if n := units(got); n > 127 {
		t.Errorf("tip of %d UTF-16 units, want at most 127", n)
	}
	if strings.ContainsRune(got, '\uFFFD') || !strings.HasSuffix(got, "\U0001F600…") {
		t.Errorf("tip split a character: %q", got)
	}

	// Exactly 127 units is kept whole.
	prefix := "Commander: "
	exact := strings.Repeat("x", 127-units(prefix))
	if got := tipFor(supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: 1, Name: exact}}, kb7Product); got != prefix+exact {
		t.Errorf("a tip of exactly 127 units was cut: %q", got)
	}
}

// TestFailedText: the balloon of a failed KB7 reads the message as a
// sentence, then the advice.
func TestFailedText(t *testing.T) {
	const advice = " Fix the configuration, then choose Reload configuration."
	cases := []struct{ name, msg, want string }{
		{"empty", "", advice[1:]},
		{"full stop", "bad layout.", "Bad layout." + advice},
		{"exclamation mark", "bad layout!", "Bad layout!" + advice},
		{"question mark", "bad layout?", "Bad layout?" + advice},
		{"colon", "bad layout:", "Bad layout." + advice},
		{"path first", `C:\x\layout.toml: line 3`, `C:\x\layout.toml: line 3.` + advice},
		{"kb7screen first", "kb7screen run is running", "kb7screen run is running." + advice},
		{"camelCase first", "saveSettings failed", "saveSettings failed." + advice},
		{"quoted name first", `"Elite" is taken`, `"Elite" is taken.` + advice},
		{"number first", "3 buttons are bad", "3 buttons are bad." + advice},
		{"lowercase word first", "bad layout", "Bad layout." + advice},
	}
	for _, c := range cases {
		if got := failedText(c.msg); got != c.want {
			t.Errorf("%s: failedText(%q) = %q, want %q", c.name, c.msg, got, c.want)
		}
	}
}

func TestBalloonsFor(t *testing.T) {
	running := supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: 1}}
	failed := supervisor.State{Phase: supervisor.Failed, Run: none, Err: "bad layout"}
	notAnswering := supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: -1, Waiting: run.WaitReplug}}
	upload := "Could not save to the KB7. Apply: keyboard: the picture upload was interrupted and the keyboard may be left in upload mode; unplug the keyboard and plug it back in (frame 7 of 1065: timeout)."
	changed := supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: 1}, Changed: true, ChangedBy: defaults.ChangedFound}
	unfinished := supervisor.State{Phase: supervisor.Running, Run: none, Changed: true, ChangedBy: defaults.ChangedUnfinished, Err: "Could not save to the KB7: x"}
	const (
		foundText      = "The KB7 no longer has your Commander settings. Other software changed it, or it was reset. Open Commander to choose what to do."
		unfinishedText = "The KB7 no longer has your Commander settings. Commander's last change to it did not finish. Open Commander to choose what to do."
	)
	cases := []struct {
		name       string
		prev, next supervisor.State
		want       []balloon
	}{
		{"start", supervisor.State{Phase: supervisor.Starting, Run: none}, running, nil},
		{"profile change", running, supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: 2}}, nil},
		{"fails at start", supervisor.State{Phase: supervisor.Starting, Run: none}, failed,
			[]balloon{{failedTitle(kb7Product), "Bad layout. " + failedAdvice}}},
		{"reload fails again", failed, failed, []balloon{{failedTitle(kb7Product), "Bad layout. " + failedAdvice}}},
		{"loop ends", running, supervisor.State{Phase: supervisor.Failed, Run: none, Err: "Commander stopped using the KB7 unexpectedly."},
			[]balloon{{failedTitle(kb7Product), "Commander stopped using the KB7 unexpectedly. " + failedAdvice}}},
		{"start without a status yet", supervisor.State{Phase: supervisor.Starting, Run: none},
			supervisor.State{Phase: supervisor.Running, Run: none}, nil},
		{"reload fixed", failed, supervisor.State{Phase: supervisor.Running, Run: none},
			[]balloon{{appTitle, "Configuration reloaded"}}},
		{"reloaded", running, supervisor.State{Phase: supervisor.Running, Run: none},
			[]balloon{{appTitle, "Configuration reloaded"}}},
		{"reloaded before the loop reported", supervisor.State{Phase: supervisor.Running, Run: none},
			supervisor.State{Phase: supervisor.Running, Run: none},
			[]balloon{{appTitle, "Configuration reloaded"}}},
		{"reloaded after a refused reload",
			supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: 1}, Err: "not reloaded: x"},
			supervisor.State{Phase: supervisor.Running, Run: none},
			[]balloon{{appTitle, "Configuration reloaded"}}},
		{"waiting for the keyboard after a reload", supervisor.State{Phase: supervisor.Running, Run: none},
			supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: -1, Waiting: "keyboard"}}, nil},
		{"reload refused while running", running,
			supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: 1}, Err: "Could not reload the configuration. The previous one stays: x"},
			[]balloon{{"Commander", "Could not reload the configuration. The previous one stays: x"}}},
		{"status while the reload error stands",
			supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: 1}, Err: "not reloaded: x"},
			supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: 2}, Err: "not reloaded: x"}, nil},
		{"same reload error again",
			supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: 1}, Err: "not reloaded: x"},
			supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: 1}, Err: "not reloaded: x"},
			[]balloon{{"Commander", "not reloaded: x"}}},
		{"applying", running, supervisor.State{Phase: supervisor.Applying, Run: none},
			[]balloon{{"Saving to the KB7", "Keep the keyboard plugged in. It does not type while pictures are sent."}}},
		{"still applying", supervisor.State{Phase: supervisor.Applying, Run: none}, supervisor.State{Phase: supervisor.Applying, Run: none}, nil},
		// Work for the defaults applies no buttons and no lighting: no balloon
		// says so when it starts, and its outcome is Commander's, also while
		// the loop runs again.
		{"work for the defaults starts", running,
			supervisor.State{Phase: supervisor.Applying, Run: none, Defaults: true}, nil},
		{"work for the defaults starts at rest", supervisor.State{Phase: supervisor.Resting, Run: none, Rest: true},
			supervisor.State{Phase: supervisor.Applying, Run: none, Rest: true, Defaults: true}, nil},
		{"defaults saved again while running", supervisor.State{Phase: supervisor.Applying, Run: none, Defaults: true},
			supervisor.State{Phase: supervisor.Running, Run: none, Note: "Default settings saved (the KB7 as Commander found it)", Defaults: true},
			[]balloon{{"Commander", "Default settings saved (the KB7 as Commander found it)"}}},
		{"the same note from an Apply", supervisor.State{Phase: supervisor.Applying, Run: none},
			supervisor.State{Phase: supervisor.Running, Run: none, Note: "Default settings saved (the KB7 as Commander found it)"},
			[]balloon{{"Saved to the KB7", "Default settings saved (the KB7 as Commander found it)"}}},
		// A factory reset is work for the defaults: its note and its
		// failures are Commander's, and one that got no answer raises the
		// notice too.
		{"factory reset done", supervisor.State{Phase: supervisor.Applying, Run: none, Defaults: true},
			supervisor.State{Phase: supervisor.Resting, Run: none, Rest: true, RestKind: defaults.RestFactory, Note: "The KB7 is on factory settings.", Defaults: true},
			[]balloon{{"Commander", "The KB7 is on factory settings."}}},
		{"factory reset did not start", supervisor.State{Phase: supervisor.Applying, Run: none, Defaults: true},
			supervisor.State{Phase: supervisor.Running, Run: none, Err: "Could not factory reset the KB7: x", Defaults: true},
			[]balloon{{"Commander", "Could not factory reset the KB7: x"}}},
		{"factory reset without an answer", supervisor.State{Phase: supervisor.Applying, Run: none, Defaults: true},
			supervisor.State{Phase: supervisor.Running, Run: none, Err: "The factory reset was sent, but the KB7 isn't responding.", Defaults: true, Changed: true, ChangedBy: defaults.ChangedUnfinished},
			[]balloon{{"Commander", "The factory reset was sent, but the KB7 isn't responding."}, {changedTitle(kb7Product), unfinishedText}}},
		{"restoring the defaults failed", supervisor.State{Phase: supervisor.Applying, Run: none, Defaults: true},
			supervisor.State{Phase: supervisor.Running, Run: none, Err: "Could not restore the default settings: x", Defaults: true},
			[]balloon{{"Commander", "Could not restore the default settings: x"}}},
		{"applied", supervisor.State{Phase: supervisor.Applying, Run: none},
			supervisor.State{Phase: supervisor.Running, Run: none, Note: "3 pictures sent, 9 unchanged."},
			[]balloon{{"Saved to the KB7", "3 pictures sent, 9 unchanged."}}},
		{"apply refused", supervisor.State{Phase: supervisor.Applying, Run: none},
			supervisor.State{Phase: supervisor.Running, Run: none, Err: "Could not save to the KB7: Swarm II is running"},
			[]balloon{{"Commander", "Could not save to the KB7: Swarm II is running"}}},
		{"apply failed half way", supervisor.State{Phase: supervisor.Applying, Run: none},
			supervisor.State{Phase: supervisor.Running, Run: none, Err: "Could not save to the KB7: x", Note: "1 picture sent, 0 unchanged."},
			[]balloon{{"Commander", "Could not save to the KB7: x (1 picture sent, 0 unchanged)"}}},
		{"upload left open", supervisor.State{Phase: supervisor.Applying, Run: none},
			supervisor.State{Phase: supervisor.Running, Run: none, Err: upload, ErrUnplug: true},
			[]balloon{{"Unplug the KB7 and plug it back in.", upload}}},
		{"stopped after apply", supervisor.State{Phase: supervisor.Applying, Run: none},
			supervisor.State{Phase: supervisor.Stopped, Run: none, Note: "done"}, nil},
		{"keyboard stops responding", running, notAnswering,
			[]balloon{{"KB7 not responding", "Close the menu on the KB7's screen. If that doesn't help, unplug the KB7 and plug it back in."}}},
		{"stops responding while waiting for it", supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: -1, Waiting: "keyboard"}}, notAnswering,
			[]balloon{{"KB7 not responding", "Close the menu on the KB7's screen. If that doesn't help, unplug the KB7 and plug it back in."}}},
		{"still not responding", notAnswering,
			supervisor.State{Phase: supervisor.Running, Run: notAnswering.Run, Err: "Could not reload the configuration. The previous one stays: x"},
			[]balloon{{"Commander", "Could not reload the configuration. The previous one stays: x"}}},
		{"responds again", notAnswering, running, nil},
		{"unplugged while not responding", notAnswering,
			supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: -1, Waiting: "keyboard"}}, nil},

		// The keyboard no longer holds the layout: said once, and not again
		// while the notice stays up.
		{"keyboard found changed", running, changed, []balloon{{changedTitle(kb7Product), foundText}}},
		{"the texts of the notice", running, changed,
			[]balloon{{"KB7 changed", "The KB7 no longer has your Commander settings. Other software changed it, or it was reset. Open Commander to choose what to do."}}},
		{"changed without a reason", running,
			supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: 1}, Changed: true},
			[]balloon{{changedTitle(kb7Product), "The KB7 no longer has your Commander settings. Open Commander to choose what to do."}}},
		{"still changed, another profile", changed,
			supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: 2}, Changed: true}, nil},
		{"still changed, reload refused", changed,
			supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: 1}, Changed: true, Err: "not reloaded: x"},
			[]balloon{{"Commander", "not reloaded: x"}}},
		{"changed again after a choice", running, changed, []balloon{{changedTitle(kb7Product), foundText}}},
		{"putting the profiles back failed", supervisor.State{Phase: supervisor.Applying, Run: none}, unfinished,
			[]balloon{{"Commander", "Could not save to the KB7: x"}, {changedTitle(kb7Product), unfinishedText}}},
		// The reason alone changing is the same notice: it is not said again.
		{"putting the layout back failed", supervisor.State{Phase: supervisor.Applying, Run: none, Changed: true, ChangedBy: defaults.ChangedFound}, unfinished,
			[]balloon{{"Commander", "Could not save to the KB7: x"}}},
		{"changed while Commander ends", running,
			supervisor.State{Phase: supervisor.Stopped, Run: none, Changed: true}, nil},
		// At rest the window offers no choice, so nothing sends the user there.
		{"restoring the defaults failed at rest", supervisor.State{Phase: supervisor.Applying, Run: none, Rest: true},
			supervisor.State{Phase: supervisor.Resting, Run: none, Rest: true, Changed: true, Err: "Could not restore the default settings: x"},
			[]balloon{{"Commander", "Could not restore the default settings: x"}}},

		// At rest every outcome is Commander's, not that of an apply.
		{"apply asked at rest", supervisor.State{Phase: supervisor.Resting, Run: none, Rest: true},
			supervisor.State{Phase: supervisor.Resting, Run: none, Rest: true, Note: supervisor.RestNote},
			[]balloon{{"Commander", "Commander is not using the KB7. Nothing goes to it until you restore your Commander settings."}}},
		{"restoring the defaults", supervisor.State{Phase: supervisor.Applying, Run: none},
			supervisor.State{Phase: supervisor.Resting, Run: none, Rest: true, Note: "Default settings restored on the KB7"},
			[]balloon{{"Commander", "Default settings restored on the KB7"}}},
		{"kept as it is", supervisor.State{Phase: supervisor.Applying, Run: none, Changed: true},
			supervisor.State{Phase: supervisor.Resting, Run: none, Rest: true, Note: "The KB7 stays as it is."},
			[]balloon{{"Commander", "The KB7 stays as it is."}}},
		{"defaults saved again at rest", supervisor.State{Phase: supervisor.Applying, Run: none, Rest: true},
			supervisor.State{Phase: supervisor.Resting, Run: none, Rest: true, Note: "Default settings saved (factory settings)"},
			[]balloon{{"Commander", "Default settings saved (factory settings)"}}},
		{"at rest from the start", supervisor.State{Phase: supervisor.Starting, Run: none, Rest: true},
			supervisor.State{Phase: supervisor.Resting, Run: none, Rest: true}, nil},
		{"reload at rest", supervisor.State{Phase: supervisor.Resting, Run: none, Rest: true},
			supervisor.State{Phase: supervisor.Resting, Run: none, Rest: true}, nil},

		// Progress of the work on the keyboard is for the tooltip and the
		// window: it shows no balloon, and the outcome is told as before.
		{"the first progress of an apply", supervisor.State{Phase: supervisor.Applying, Run: none},
			supervisor.State{Phase: supervisor.Applying, Run: none, Progress: apply.Progress{Stage: apply.StagePictures, Total: 13}}, nil},
		{"the next picture", supervisor.State{Phase: supervisor.Applying, Run: none, Progress: apply.Progress{Stage: apply.StagePictures, Total: 13}},
			supervisor.State{Phase: supervisor.Applying, Run: none, Progress: apply.Progress{Stage: apply.StagePictures, Done: 1, Total: 13}}, nil},
		{"another stage", supervisor.State{Phase: supervisor.Applying, Run: none, Progress: apply.Progress{Stage: apply.StagePictures, Done: 12, Total: 13}},
			supervisor.State{Phase: supervisor.Applying, Run: none, Progress: apply.Progress{Stage: apply.StageFinishing}}, nil},
		{"progress of the defaults", supervisor.State{Phase: supervisor.Applying, Run: none, Defaults: true},
			supervisor.State{Phase: supervisor.Applying, Run: none, Defaults: true, Progress: apply.Progress{Stage: apply.StageDefaults, Total: 5}}, nil},
		{"progress while the notice is up", supervisor.State{Phase: supervisor.Applying, Run: none, Changed: true, Progress: apply.Progress{Stage: apply.StagePictures, Total: 2}},
			supervisor.State{Phase: supervisor.Applying, Run: none, Changed: true, Progress: apply.Progress{Stage: apply.StagePictures, Done: 1, Total: 2}}, nil},
		{"applied after progress", supervisor.State{Phase: supervisor.Applying, Run: none, Progress: apply.Progress{Stage: apply.StageFinishing}},
			supervisor.State{Phase: supervisor.Running, Run: none, Note: "13 pictures sent, 0 unchanged."},
			[]balloon{{"Saved to the KB7", "13 pictures sent, 0 unchanged."}}},
	}
	for _, c := range cases {
		if got := balloonsFor(kb7Product, c.prev, c.next); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: balloonsFor = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestParseStart(t *testing.T) {
	saved := func(dir string, err error) func() (string, error) {
		return func() (string, error) { return dir, err }
	}
	broken := errors.New("broken settings")
	cases := []struct {
		args []string
		load func() (string, error)
		want startArgs
		err  error
	}{
		{[]string{`D:\cfg`}, saved(`E:\old`, nil), startArgs{dir: `D:\cfg`, fromArg: true}, nil},
		{[]string{`D:\cfg`}, saved("", broken), startArgs{dir: `D:\cfg`, fromArg: true}, nil},
		{nil, saved(`E:\old`, nil), startArgs{dir: `E:\old`}, nil},
		{nil, saved("", nil), startArgs{}, errNoFolder},
		{nil, saved("", broken), startArgs{}, broken},
		{[]string{`D:\My`, "config"}, saved(`E:\old`, nil), startArgs{}, errBadArgs},
		{[]string{""}, saved(`E:\old`, nil), startArgs{}, errNoFolder},
		{[]string{`D:\cfg`, "--updated-from", "v0.1.0-beta.1"}, saved("", broken), startArgs{dir: `D:\cfg`, fromArg: true, updatedFrom: "v0.1.0-beta.1"}, nil},
		{[]string{"--updated-from", "v0.1.0-beta.1", `D:\cfg`}, saved("", broken), startArgs{dir: `D:\cfg`, fromArg: true, updatedFrom: "v0.1.0-beta.1"}, nil},
		{[]string{"--updated-from", "v0.1.0"}, saved(`E:\old`, nil), startArgs{dir: `E:\old`, updatedFrom: "v0.1.0"}, nil},
		{[]string{"--updated-from"}, saved(`E:\old`, nil), startArgs{}, errBadArgs},
		{[]string{`D:\cfg`, "--updated-from"}, saved(`E:\old`, nil), startArgs{}, errBadArgs},
		{[]string{"--nope", "a"}, saved(`E:\old`, nil), startArgs{}, errBadArgs},
		{[]string{"--updated-from", "v1.0.0", "--updated-from", "v2.0.0"}, saved(`E:\old`, nil), startArgs{}, errBadArgs},
		// The window process needs no folder and never reads the settings.
		{[]string{"--window"}, saved("", broken), startArgs{window: true}, nil},
		{[]string{"--window", `D:\cfg`}, saved(`E:\old`, nil), startArgs{}, errBadArgs},
		{[]string{`D:\cfg`, "--window"}, saved(`E:\old`, nil), startArgs{}, errBadArgs},
		{[]string{"--window", "--updated-from", "v1.0.0"}, saved(`E:\old`, nil), startArgs{}, errBadArgs},
		{[]string{"--updated-from", "v1.0.0", "--window"}, saved(`E:\old`, nil), startArgs{}, errBadArgs},
		{[]string{"--window", "--window"}, saved(`E:\old`, nil), startArgs{}, errBadArgs},
	}
	for _, c := range cases {
		got, err := parseStart(c.args, "", c.load)
		if got != c.want || !errors.Is(err, c.err) {
			t.Errorf("parseStart(%q) = %+v, %v; want %+v, %v", c.args, got, err, c.want, c.err)
		}
	}
}

func TestHeldMessage(t *testing.T) {
	for _, err := range []error{
		fmt.Errorf("already running for this folder: %w", runlock.ErrHeld),
		fmt.Errorf("already running for another folder: %w", runlock.ErrUserHeld),
	} {
		msg, ok := heldMessage(err)
		if !ok || !strings.HasPrefix(msg, "Commander is already running for ") || strings.Contains(msg, "\n") {
			t.Errorf("heldMessage(%v) = %q, %v", err, msg, ok)
		}
	}
	if msg, _ := heldMessage(runlock.ErrUserHeld); msg != "Commander is already running for another configuration folder. Only one Commander can run at a time." {
		t.Errorf("heldMessage(ErrUserHeld) = %q", msg)
	}
	if _, ok := heldMessage(errors.New(`D:\cfg is not a folder`)); ok {
		t.Error("heldMessage took an unrelated error")
	}
}

func TestTooManyArgsText(t *testing.T) {
	if !strings.HasPrefix(tooManyArgsText, usageText) || !strings.Contains(tooManyArgsText, "in quotes") {
		t.Errorf("tooManyArgsText = %q", tooManyArgsText)
	}
}

func TestDefaultsOf(t *testing.T) {
	// A folder Commander never applied anything from has no defaults yet.
	dir := t.TempDir()
	if info, ok, err := defaultsOf(dir); err != nil || ok || info != (defaults.Info{}) {
		t.Fatalf("new folder: %+v, %v, %v; want no defaults", info, ok, err)
	}

	// A ledger with positions and no snapshot: the builtin factory layout,
	// which has no date.
	l, save, err := access.LoadLedger(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := l.Assign(ledger.Owner{Profile: 0, Page: 1, Position: 3}, "hash"); err != nil {
		t.Fatal(err)
	}
	if err := save(); err != nil {
		t.Fatal(err)
	}
	info, ok, err := defaultsOf(dir)
	if err != nil || !ok || info.Kind != defaults.KindBuiltin || !info.Taken.IsZero() {
		t.Fatalf("managed folder: %+v, %v, %v; want the builtin defaults", info, ok, err)
	}

	// The position given back, its picture still known: Commander wrote to
	// this keyboard, so the defaults are still the builtin ones.
	l.Release(ledger.Owner{Profile: 0, Page: 1, Position: 3})
	if err := save(); err != nil {
		t.Fatal(err)
	}
	info, ok, err = defaultsOf(dir)
	if err != nil || !ok || info.Kind != defaults.KindBuiltin {
		t.Fatalf("no position left, a picture known: %+v, %v, %v; want the builtin defaults", info, ok, err)
	}

	// A snapshot in the folder is the defaults, whatever the ledger holds.
	taken := time.Date(2026, 11, 29, 17, 11, 0, 0, time.Local)
	if err := defaults.Save(dir, defaults.Factory(), defaults.Info{Taken: taken, Version: "test", Kind: defaults.KindFactory}); err != nil {
		t.Fatal(err)
	}
	info, ok, err = defaultsOf(dir)
	if err != nil || !ok || info.Kind != defaults.KindFactory || !info.Taken.Equal(taken) {
		t.Fatalf("with a snapshot: %+v, %v, %v; want the factory snapshot of %v", info, ok, err, taken)
	}

	// A ledger that cannot be read is an error, not "no defaults".
	if err := os.WriteFile(filepath.Join(dir, access.LedgerName), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := defaultsOf(dir); err == nil || ok {
		t.Fatalf("damaged ledger: ok %v, err %v; want an error", ok, err)
	}
}

// The antenna blinks only while the loop runs and waits for a replug.
func TestNotAnswering(t *testing.T) {
	replug := run.Status{Profile: -1, Waiting: run.WaitReplug}
	cases := []struct {
		st   supervisor.State
		want bool
	}{
		{supervisor.State{Phase: supervisor.Running, Run: replug}, true},
		{supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: 0}}, false},
		{supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: -1, Waiting: "keyboard"}}, false},
		{supervisor.State{Phase: supervisor.Applying, Run: replug}, false},
		{supervisor.State{Phase: supervisor.Failed, Run: replug}, false},
	}
	for _, c := range cases {
		if got := notAnswering(c.st); got != c.want {
			t.Errorf("notAnswering(%+v) = %v, want %v", c.st, got, c.want)
		}
	}
}

// TestWithoutSaved: with the window open the balloons of a save or a reload
// that worked are left out, and those about something wrong stay.
func TestWithoutSaved(t *testing.T) {
	in := []balloon{
		{applyingTitle(kb7Product), applyingText},
		{savedTitle(kb7Product), "3 pictures sent, 9 unchanged."},
		{appTitle, reloadedText},
		{failedTitle(kb7Product), "Bad layout. " + failedAdvice},
		{appTitle, "not reloaded: x"},
		{replugTitle(kb7Product), replugText(kb7Product)},
	}
	want := []balloon{
		{failedTitle(kb7Product), "Bad layout. " + failedAdvice},
		{appTitle, "not reloaded: x"},
		{replugTitle(kb7Product), replugText(kb7Product)},
	}
	if got := withoutSaved(kb7Product, in); !reflect.DeepEqual(got, want) {
		t.Fatalf("withoutSaved = %v, want %v", got, want)
	}
	if got := withoutSaved(kb7Product, nil); len(got) != 0 {
		t.Fatalf("withoutSaved(kb7Product, nil) = %v", got)
	}
}
