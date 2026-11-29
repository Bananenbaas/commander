// SPDX-License-Identifier: GPL-2.0-or-later

package supervisor

import (
	"errors"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/defaults"
	"github.com/Bananenbaas/commander/screen/internal/run"
)

const (
	resetNotStarted = "the factory reset did not start: "
	resetNoAnswer   = "the factory reset was sent, but the keyboard did not answer afterwards: "
)

// restKind reads the rest marker of dir.
func restKind(t *testing.T, dir string) string {
	t.Helper()
	kind, err := defaults.RestKind(dir)
	if err != nil {
		t.Fatal(err)
	}
	return kind
}

// A factory reset stops the loop, is carried out as work for the defaults
// and ends in a rest of its own kind: Commander leaves the keyboard alone
// until the Commander profiles are put back.
func TestFactoryResetRests(t *testing.T) {
	f := newFake()
	f.status = &run.Status{Profile: 4}
	s, dir := newSupervisor(t, f)
	serve(t, s)
	eventually(t, "the loop's status", func() bool { return f.last().Run.Profile == 4 })
	s.FactoryReset()
	eventually(t, "Resting", f.resting)
	if f.loopCtx(0).Err() == nil {
		t.Fatal("the loop was not stopped for the factory reset")
	}
	if jobs, doubts, _ := f.asked(); len(jobs) != 1 || jobs[0] != Reset || doubts[0] {
		t.Fatalf("jobs %v with doubts %v, want one Reset without doubt", jobs, doubts)
	}
	if got := restKind(t, dir); got != defaults.RestFactory {
		t.Fatalf("rest marker %q, want factory", got)
	}
	st := f.last()
	if FactoryResetNote != "the KB7 is reset to factory settings" {
		t.Errorf("FactoryResetNote = %q", FactoryResetNote)
	}
	if st.Note != FactoryResetNote {
		t.Fatalf("note %q, want that the KB7 is reset", st.Note)
	}
	if st.RestKind != defaults.RestFactory || st.Err != "" || st.Changed || !st.Defaults || st.Run != noStatus {
		t.Fatalf("last state %+v, want Resting on factory settings as the outcome of work for the defaults", st)
	}
	f.mu.Lock()
	applying := false
	for _, st := range f.states {
		if st.Phase == Applying {
			applying = true
			if !st.Defaults {
				t.Errorf("the Applying state %+v is not marked as work for the defaults", st)
			}
		}
	}
	f.mu.Unlock()
	if !applying {
		t.Fatal("no Applying state reported")
	}
	time.Sleep(2 * testPoll)
	if n := f.nStarts(); n != 1 {
		t.Fatalf("%d starts, want no loop after the factory reset", n)
	}
	if n := f.nApplies(); n != 0 {
		t.Fatalf("the Apply hook was called %d times", n)
	}
	// Putting the Commander profiles back ends this rest as any other, and
	// no profile is kept for the loop: where the keyboard is after a reset
	// is not known.
	s.PutProfilesBack()
	eventually(t, "a second start", func() bool { return f.nStarts() == 2 })
	eventually(t, "Running", func() bool { return f.last().Phase == Running })
	if st := f.last(); st.Rest || st.RestKind != "" {
		t.Fatalf("state %+v, want no rest and no kind", st)
	}
	if _, _, fulls := f.asked(); len(fulls) != 1 || !fulls[0] {
		t.Fatalf("fulls %v, want one apply with every picture", fulls)
	}
	wantResume(t, f, 1, nil)
}

// A factory reset that worked ends the notice of a changed keyboard: the
// keyboard is as the player asked for it.
func TestFactoryResetEndsTheNotice(t *testing.T) {
	f := newFake()
	s, dir := newSupervisor(t, f)
	serve(t, s)
	eventually(t, "a start", func() bool { return f.nStarts() == 1 })
	s.checked(true)
	eventually(t, "the notice", func() bool { return f.last().Changed })
	s.FactoryReset()
	eventually(t, "Resting", f.resting)
	if st := f.last(); st.Changed || st.ChangedBy != "" {
		t.Fatalf("last state %+v, want the notice gone", st)
	}
	if got := changedMarker(t, dir); got != "" {
		t.Fatalf("changed marker %q, want none", got)
	}
	// The record of the picture slots is not what a reset doubts: it empties
	// the ledger itself.
	if _, doubts, _ := f.asked(); len(doubts) != 1 || doubts[0] {
		t.Fatalf("doubts %v, want none", doubts)
	}
}

// At rest already, on the defaults or with the keyboard kept as it is, a
// factory reset makes the rest one on factory settings.
func TestFactoryResetAtRest(t *testing.T) {
	f := newFake()
	s, dir := restingSupervisor(t, f)
	serve(t, s)
	eventually(t, "Resting", f.resting)
	s.FactoryReset()
	eventually(t, "the note", func() bool { return f.last().Note == FactoryResetNote })
	if st := f.last(); st.Phase != Resting || !st.Rest || st.RestKind != defaults.RestFactory {
		t.Fatalf("last state %+v, want Resting on factory settings", st)
	}
	if got := restKind(t, dir); got != defaults.RestFactory {
		t.Fatalf("rest marker %q, want factory", got)
	}
	if f.nStarts() != 0 {
		t.Fatalf("%d starts, want none", f.nStarts())
	}
}

// A factory reset that failed before the reset was sent changed nothing: the
// failure is reported and things go on as they were.
func TestFactoryResetThatDidNotStart(t *testing.T) {
	t.Run("running", func(t *testing.T) {
		f := newFake()
		f.defaultsErr = errors.New("SwarmII.exe is running; close it first")
		f.noWrite = true
		s, dir := newSupervisor(t, f)
		serve(t, s)
		eventually(t, "a start", func() bool { return f.nStarts() == 1 })
		s.FactoryReset()
		eventually(t, "a second start", func() bool { return f.nStarts() == 2 })
		eventually(t, "Running", func() bool { return f.last().Phase == Running })
		st := f.last()
		if st.Err != resetNotStarted+"SwarmII.exe is running; close it first" || st.Changed || st.Rest || !st.Defaults {
			t.Fatalf("last state %+v, want Running with the failure and no notice", st)
		}
		if got := changedMarker(t, dir); got != "" {
			t.Fatalf("changed marker %q, want none", got)
		}
		if atRest(t, dir) {
			t.Fatal("at rest after a factory reset that did not start")
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.starts[1] != f.starts[0] {
			t.Fatal("the loop was started again with another configuration")
		}
	})
	t.Run("at rest", func(t *testing.T) {
		f := newFake()
		f.defaultsErr = errors.New("the keyboard was not found")
		f.noWrite = true
		s, dir := restingSupervisor(t, f)
		serve(t, s)
		eventually(t, "Resting", f.resting)
		s.FactoryReset()
		eventually(t, "the failure", func() bool { return f.last().Err != "" })
		st := f.last()
		if st.Phase != Resting || !st.Rest || st.RestKind != defaults.RestDefaults || st.Changed ||
			st.Err != resetNotStarted+"the keyboard was not found" {
			t.Fatalf("last state %+v, want the rest kept as it was and no notice", st)
		}
		if got := restKind(t, dir); got != defaults.RestDefaults {
			t.Fatalf("rest marker %q, want it as it was", got)
		}
		if got := changedMarker(t, dir); got != "" {
			t.Fatalf("changed marker %q, want none", got)
		}
		if f.nStarts() != 0 {
			t.Fatalf("%d starts, want none", f.nStarts())
		}
	})
}

// A factory reset that failed after the reset was sent leaves a keyboard
// nobody knows the contents of: the notice is raised as unfinished, and the
// error says that the reset was sent.
func TestFactoryResetWithoutAnAnswerAfterwards(t *testing.T) {
	t.Run("running", func(t *testing.T) {
		f := newFake()
		f.status = &run.Status{Profile: 4}
		f.defaultsErr = errors.New("reading ready reply: timeout")
		s, dir := newSupervisor(t, f)
		serve(t, s)
		eventually(t, "the loop's status", func() bool { return f.last().Run.Profile == 4 })
		s.FactoryReset()
		eventually(t, "a second start", func() bool { return f.nStarts() == 2 })
		eventually(t, "the failure", func() bool { return f.last().Err != "" })
		st := f.last()
		if st.Err != resetNoAnswer+"reading ready reply: timeout" || !st.Changed || st.ChangedBy != defaults.ChangedUnfinished || st.Rest {
			t.Fatalf("last state %+v, want the failure with the notice as unfinished", st)
		}
		if got := changedMarker(t, dir); got != defaults.ChangedUnfinished {
			t.Fatalf("changed marker %q, want unfinished", got)
		}
		if atRest(t, dir) {
			t.Fatal("at rest after a factory reset that failed")
		}
		// The profile is chosen again by the loop: the keyboard is not known
		// to be on the one it was on.
		if r := f.resume(1); r != nil && r.Active {
			t.Fatalf("resume %+v, want the profile not taken to be active", r)
		}
	})
	t.Run("at rest", func(t *testing.T) {
		f := newFake()
		f.defaultsErr = errors.New("reading ready reply: timeout")
		s, dir := restingSupervisor(t, f)
		serve(t, s)
		eventually(t, "Resting", f.resting)
		s.FactoryReset()
		eventually(t, "the failure", func() bool { return f.last().Err != "" })
		st := f.last()
		if st.Phase != Resting || st.RestKind != defaults.RestDefaults || !st.Changed || st.ChangedBy != defaults.ChangedUnfinished {
			t.Fatalf("last state %+v, want the rest kept and the notice as unfinished", st)
		}
		if got := changedMarker(t, dir); got != defaults.ChangedUnfinished {
			t.Fatalf("changed marker %q, want unfinished", got)
		}
	})
}

func TestResetJobString(t *testing.T) {
	if got := Reset.String(); got != "factory reset the KB7" {
		t.Errorf("Reset = %q", got)
	}
}
