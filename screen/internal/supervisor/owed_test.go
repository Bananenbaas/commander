// SPDX-License-Identifier: GPL-2.0-or-later

package supervisor

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/defaults"
	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/keyboard"
	"github.com/Bananenbaas/commander/screen/internal/module"
	"github.com/Bananenbaas/commander/screen/internal/run"
)

var errNoAnswer = fmt.Errorf("keyboard: waiting for the redraw request: %w", device.ErrTimeout)

type clock struct {
	mu  sync.Mutex
	now time.Time
}

func newClock() *clock { return &clock{now: time.Date(2026, 12, 8, 22, 58, 0, 0, time.UTC)} }

func (c *clock) get() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) pass(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

func owedOnDisk(t *testing.T, s *Supervisor) bool {
	t.Helper()
	owed, err := defaults.Owed(s.Dir())
	if err != nil {
		t.Fatal(err)
	}
	return owed
}

func failSave(t *testing.T, s *Supervisor, f *fake, h *handLoop, err error) {
	t.Helper()
	f.set(func() { f.applyErr = err })
	n, starts := f.nApplies(), h.nStarts()
	s.Apply()
	eventually(t, "the save done and the loop started again", func() bool {
		return f.nApplies() == n+1 && h.nStarts() == starts+1 && f.last().Phase == Running
	})
}

func backAfter(t *testing.T, f *fake, h *handLoop, starts int) {
	t.Helper()
	eventually(t, "the loop started again", func() bool { return h.nStarts() == starts && f.last().Phase == Running })
	h.report(inUse)
}

func TestFailedSaveIsOwed(t *testing.T) {
	f := newFake()
	h := newHandLoop()
	s := startInUse(t, f, h, nil)
	failSave(t, s, f, h, errNoAnswer)
	st := f.last()
	if !st.Owed || !st.NoAnswer || st.NotConnected || st.SaveFails != 1 || st.SaveErr != "The KB7 isn't responding." {
		t.Fatalf("state %+v, want the save owed, failed once because the KB7 did not answer", st)
	}
	if st.Err != "Could not save to the KB7. The KB7 isn't responding." {
		t.Errorf("Err = %q, want the error the tray shows in plain words", st.Err)
	}
	if f.logged("the KB7's error: keyboard: waiting for the redraw request: device: timed out") != 1 {
		t.Error("the raw error is not logged once")
	}
	if !owedOnDisk(t, s) {
		t.Error("the owed marker is not in the folder")
	}
	if f.logged("the KB7 does not have the last save yet") != 1 {
		t.Error("the owed save is not logged")
	}
	time.Sleep(4 * testPoll)
	if n := f.nApplies(); n != 1 {
		t.Fatalf("%d Applies before the KB7 answered, want 1", n)
	}
}

func TestAsSentences(t *testing.T) {
	cases := []struct{ name, lead, reason, want string }{
		{"empty reason", "Could not save", "", "Could not save."},
		{"lead with a full stop", "Could not save.", "the disk is full", "Could not save. The disk is full."},
		{"lead with a question mark", "Could not save?", "x y", "Could not save? X y."},
		{"reason with a full stop", "Could not save", "the disk is full.", "Could not save. The disk is full."},
		{"reason with an exclamation mark", "Could not save", "no way!", "Could not save. No way!"},
		{"reason with a question mark", "Could not save", "is it plugged in?", "Could not save. Is it plugged in?"},
		{"reason with a colon", "Could not save", "the reason:", "Could not save. The reason."},
		{"reason with a semicolon", "Could not save", "the reason;", "Could not save. The reason."},
		{"reason with a comma", "Could not save", "the reason,", "Could not save. The reason."},
		{"path first", "Could not save", `C:\x\b.toml: duplicate button`, `Could not save. C:\x\b.toml: duplicate button.`},
		{"file name first", "Could not save", "b.toml: duplicate button", "Could not save. b.toml: duplicate button."},
		{"kb7screen first", "Could not save", "kb7screen run is running", "Could not save. kb7screen run is running."},
		{"camelCase first", "Could not save", "saveSettings failed", "Could not save. saveSettings failed."},
		{"quoted name first", "Could not save", `"Elite: Dangerous" is taken`, `Could not save. "Elite: Dangerous" is taken.`},
		{"number first", "Could not save", "3 pictures failed", "Could not save. 3 pictures failed."},
		{"lowercase word with a colon", "Could not save", "keyboard: timed out", "Could not save. Keyboard: timed out."},
		{"lowercase word", "Could not save", "profile 2: no redraw", "Could not save. Profile 2: no redraw."},
	}
	for _, c := range cases {
		if got := asSentences(c.lead, c.reason); got != c.want {
			t.Errorf("%s: asSentences(%q, %q) = %q, want %q", c.name, c.lead, c.reason, got, c.want)
		}
	}
}

func TestUploadLeftOpenIsAFlag(t *testing.T) {
	f := newFake()
	h := newHandLoop()
	s := startInUse(t, f, h, nil)
	failSave(t, s, f, h, fmt.Errorf("apply: %w (frame 7 of 1065: timeout)", keyboard.ErrUploadLeftOpen))
	st := f.last()
	if !st.ErrUnplug || st.Err != "Could not save to the KB7. Commander was interrupted while sending a picture." {
		t.Fatalf("state %+v, want ErrUnplug with a sentence for the error", st)
	}
	failSave(t, s, f, h, errors.New("apply: profile 2: no free picture slot"))
	if st := f.last(); st.ErrUnplug {
		t.Fatalf("state %+v: ErrUnplug stays after another error", st)
	}
}

func TestOtherFailureSaysWhy(t *testing.T) {
	f := newFake()
	h := newHandLoop()
	s := startInUse(t, f, h, nil)
	failSave(t, s, f, h, errors.New("apply: profile 2: no free picture slot"))
	if st := f.last(); !st.Owed || st.NoAnswer || st.NotConnected || st.SaveErr != "apply: profile 2: no free picture slot" {
		t.Fatalf("state %+v, want the save owed with its own reason", st)
	}
	for _, err := range []error{device.ErrDisconnected, fmt.Errorf("open: %w", device.ErrTimeout)} {
		if !noAnswer(err) || notConnected(err) {
			t.Errorf("noAnswer(%v) = false or notConnected true, want not answering", err)
		}
	}
	for _, err := range []error{device.ErrNotFound, device.ErrMultiple, fmt.Errorf("open: %w", device.ErrMultiple)} {
		if noAnswer(err) || !notConnected(err) {
			t.Errorf("noAnswer(%v) = true or notConnected false, want not connected", err)
		}
	}
}

func TestDeviceReason(t *testing.T) {
	keys := module.DeviceName{Name: "keys", Given: true}
	const interrupted = "Commander was interrupted while sending a picture."
	cases := []struct {
		err             error
		product, myName string
		keysName        string
	}{
		{device.ErrNotFound, "The KB7 isn't connected.", "My board isn't connected.", "Keys isn't connected."},
		{fmt.Errorf("open: %w", device.ErrNotFound), "The KB7 isn't connected.", "My board isn't connected.", "Keys isn't connected."},
		{device.ErrMultiple, "More than one KB7 is connected. Unplug all but one.", "More than one KB7 is connected. Unplug all but one.", "More than one KB7 is connected. Unplug all but one."},
		{device.ErrTimeout, "The KB7 isn't responding.", "My board isn't responding.", "Keys isn't responding."},
		{fmt.Errorf("profile 2: %w", device.ErrTimeout), "The KB7 isn't responding.", "My board isn't responding.", "Keys isn't responding."},
		{fmt.Errorf("%w: write stream: gone", device.ErrDisconnected), "The KB7 isn't responding.", "My board isn't responding.", "Keys isn't responding."},
		{fmt.Errorf("%w (frame 7 of 1065: %w)", keyboard.ErrUploadLeftOpen, device.ErrTimeout), interrupted, interrupted, interrupted},
	}
	for _, c := range cases {
		for _, w := range []struct {
			n    module.DeviceName
			want string
		}{{productName, c.product}, {myBoard, c.myName}, {keys, c.keysName}} {
			if got, ok := deviceReason(w.n, c.err); !ok || got != w.want {
				t.Errorf("deviceReason(%q, %v) = %q, %v, want %q", w.n.Name, c.err, got, ok, w.want)
			}
		}
	}
	for _, err := range []error{device.ErrClosed, errors.New("apply: profile 2: no free picture slot")} {
		if got, ok := deviceReason(productName, err); ok || got != "" {
			t.Errorf("deviceReason(%v) = %q, %v, want no sentence", err, got, ok)
		}
	}
	if got := notRespondingFor(myBoard); got != "My board isn't responding." {
		t.Errorf("notRespondingFor = %q", got)
	}
}

func TestSaveNotConnected(t *testing.T) {
	for _, c := range []struct {
		err error
		why string
		raw string
	}{
		{fmt.Errorf("open: %w", device.ErrNotFound), "The KB7 isn't connected.", "open: device: KB7 not found"},
		{device.ErrMultiple, "More than one KB7 is connected. Unplug all but one.", "device: KB7 not found: more than one KB7 connected"},
	} {
		t.Run(c.raw, func(t *testing.T) {
			f := newFake()
			h := newHandLoop()
			s := startInUse(t, f, h, nil)
			failSave(t, s, f, h, c.err)
			st := f.last()
			if !st.Owed || st.NoAnswer || !st.NotConnected || st.SaveErr != c.why {
				t.Errorf("state %+v, want the save owed, not connected, with %q", st, c.why)
			}
			if want := "Could not save to the KB7. " + c.why; st.Err != want {
				t.Errorf("Err = %q, want %q", st.Err, want)
			}
			if f.logged("the KB7's error: "+c.raw) != 1 {
				t.Error("the raw error is not logged once")
			}
		})
	}
}

func TestBrokenConfigurationIsNotOwed(t *testing.T) {
	f := newFake()
	h := newHandLoop()
	s := startInUse(t, f, h, nil)
	f.set(func() { f.loadErr = errors.New("b.toml: duplicate button") })
	s.Apply()
	eventually(t, "the error", func() bool { return f.last().Err != "" })
	if st := f.last(); st.Owed || st.SaveFails != 0 {
		t.Fatalf("state %+v, want nothing owed: the mistake is in the files", st)
	}
	if owedOnDisk(t, s) || f.nApplies() != 0 {
		t.Fatal("a configuration that does not load made a save owed or reached the keyboard")
	}
}

func TestSaveThatWorksEndsOwed(t *testing.T) {
	f := newFake()
	h := newHandLoop()
	s := startInUse(t, f, h, nil)
	failSave(t, s, f, h, errNoAnswer)
	f.set(func() { f.applyErr = nil })
	s.Apply()
	eventually(t, "the save done", func() bool { return f.nApplies() == 2 && f.last().Phase == Running })
	if st := f.last(); st.Owed || st.SaveErr != "" || st.NoAnswer || st.SaveFails != 1 {
		t.Fatalf("state %+v, want nothing owed, the one failure still counted", st)
	}
	if owedOnDisk(t, s) {
		t.Error("the owed marker is still in the folder")
	}
	if f.logged("the KB7 no longer waits for a save: the save worked") != 1 {
		t.Error("the end of the owed save is not logged")
	}
}

func TestOwedSaveIsTriedWhenTheKB7Answers(t *testing.T) {
	f := newFake()
	h := newHandLoop()
	s := startInUse(t, f, h, nil)
	failSave(t, s, f, h, errNoAnswer)
	f.set(func() { f.applyErr = nil })
	h.report(inUse)
	eventually(t, "the save tried again", func() bool { return f.nApplies() == 2 })
	eventually(t, "the save done", func() bool { return !f.last().Owed && f.last().Phase == Running })
	if f.logged("the KB7 answers again: writing the save it does not have yet") != 1 {
		t.Error("the try is not logged with why")
	}
	if st := f.last(); st.SaveFails != 1 {
		t.Errorf("SaveFails = %d, want 1", st.SaveFails)
	}
	if owedOnDisk(t, s) {
		t.Error("the owed marker is still in the folder")
	}
	time.Sleep(4 * testPoll)
	if n := f.nApplies(); n != 2 {
		t.Fatalf("%d Applies, want 2: nothing more is owed", n)
	}
}

func TestOwedTriesAreSpaced(t *testing.T) {
	f := newFake()
	h := newHandLoop()
	c := newClock()
	s := startInUse(t, f, h, func(s *Supervisor) { s.now = c.get })
	failSave(t, s, f, h, errNoAnswer)
	starts := h.nStarts()
	h.report(inUse)
	eventually(t, "the first try", func() bool { return f.nApplies() == 2 })
	starts++
	for i, gap := range []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute, 15 * time.Minute} {
		backAfter(t, f, h, starts)
		c.pass(gap - time.Second)
		time.Sleep(4 * testPoll)
		if n := f.nApplies(); n != 2+i {
			t.Fatalf("try %d: %d Applies before %v had passed, want %d", i+2, n, gap, 2+i)
		}
		c.pass(time.Second)
		eventually(t, fmt.Sprintf("try %d after %v", i+2, gap), func() bool { return f.nApplies() == 3+i })
		starts++
	}
	if f.logged("the last try began at least 15 min ago") != 2 {
		t.Error("the later tries do not say why in the log")
	}
	backAfter(t, f, h, starts)
	s.Apply()
	eventually(t, "the save asked for", func() bool { return f.nApplies() == 7 })
	starts++
	backAfter(t, f, h, starts)
	eventually(t, "the first try again", func() bool { return f.nApplies() == 8 })
}

func TestNoTryWhileTheLoopLooksForTheKB7(t *testing.T) {
	f := newFake()
	h := newHandLoop()
	s := startInUse(t, f, h, nil)
	failSave(t, s, f, h, errNoAnswer)
	h.report(run.Status{Profile: -1, Waiting: "Swarm II"})
	time.Sleep(4 * testPoll)
	if n := f.nApplies(); n != 1 {
		t.Fatalf("%d Applies while the KB7 is left to Swarm II, want 1", n)
	}
}

func TestOwedSurvivesARestart(t *testing.T) {
	dir := t.TempDir()
	if err := defaults.SetOwed(dir, true); err != nil {
		t.Fatal(err)
	}
	f := newFake()
	h := newHandLoop()
	o := f.options()
	o.Loop = h.loop
	s, err := New(dir, o)
	if err != nil {
		t.Fatal(err)
	}
	serve(t, s)
	eventually(t, "the first loop", func() bool { return h.nStarts() == 1 })
	if st := f.last(); !st.Owed || st.SaveFails != 0 {
		t.Fatalf("state %+v at the start, want the save owed and no failure of this run", st)
	}
	if f.logged("the KB7 did not have the last save when Commander last ran") != 1 {
		t.Error("the owed save found at the start is not logged")
	}
	h.report(inUse)
	eventually(t, "the save tried", func() bool { return f.nApplies() == 1 })
	eventually(t, "the save done", func() bool { return !f.last().Owed })
	if owedOnDisk(t, s) {
		t.Error("the owed marker is still in the folder")
	}
}

func TestNoTryAtRest(t *testing.T) {
	dir := t.TempDir()
	if err := defaults.SetOwed(dir, true); err != nil {
		t.Fatal(err)
	}
	if err := defaults.SetRest(dir, defaults.RestDefaults); err != nil {
		t.Fatal(err)
	}
	f := newFake()
	o := f.options()
	s, err := New(dir, o)
	if err != nil {
		t.Fatal(err)
	}
	serve(t, s)
	eventually(t, "Resting", func() bool { return f.last().Phase == Resting })
	time.Sleep(4 * testPoll)
	if st := f.last(); st.Owed || f.nApplies() != 0 || owedOnDisk(t, s) {
		t.Fatalf("state %+v, %d Applies: want nothing owed or tried at rest", st, f.nApplies())
	}
}

func TestRestEndsOwed(t *testing.T) {
	f := newFake()
	h := newHandLoop()
	s := startInUse(t, f, h, nil)
	failSave(t, s, f, h, errNoAnswer)
	s.RestoreDefaults()
	eventually(t, "Resting", func() bool { return f.last().Phase == Resting })
	if st := f.last(); st.Owed || owedOnDisk(t, s) {
		t.Fatalf("state %+v, want nothing owed at rest", st)
	}
	if f.logged("the KB7 no longer waits for a save: Commander is not using the KB7") != 1 {
		t.Error("the end of the owed save is not logged")
	}
	time.Sleep(4 * testPoll)
	if n := f.nApplies(); n != 1 {
		t.Fatalf("%d Applies, want 1", n)
	}
}

func TestAnOwedTryOnABrokenConfigurationWaitsItsGapToo(t *testing.T) {
	f := newFake()
	h := newHandLoop()
	c := newClock()
	s := startInUse(t, f, h, func(s *Supervisor) { s.now = c.get })
	failSave(t, s, f, h, errNoAnswer)
	c.pass(time.Hour)
	f.set(func() { f.loadErr = errors.New("a.toml: unknown key") })
	h.report(inUse)
	eventually(t, "the try that does not load", func() bool { return f.logged("Could not save to the KB7. a.toml: unknown key") == 1 })
	time.Sleep(6 * testPoll)
	if n := f.logged("writing the save it does not have yet"); n != 1 {
		t.Fatalf("%d tries within a minute, want 1", n)
	}
}

func TestAnOwedMarkerThatCannotBeReadCountsAsOwed(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(defaults.Dir(dir), "owed"), 0o755); err != nil {
		t.Fatal(err)
	}
	f := newFake()
	s, err := New(dir, f.options())
	if err != nil {
		t.Fatal(err)
	}
	serve(t, s)
	eventually(t, "Running", func() bool { return f.last().Phase == Running })
	if !f.last().Owed || f.logged("the owed marker could not be read") != 1 {
		t.Fatalf("state %+v, want the save owed and the marker logged once", f.last())
	}
}
