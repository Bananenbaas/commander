// SPDX-License-Identifier: GPL-2.0-or-later

package supervisor

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/defaults"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/request"
	"github.com/Bananenbaas/commander/screen/internal/run"
	"github.com/Bananenbaas/commander/screen/internal/runlock"
)

// guarded is a fake whose every way to the keyboard (the loop, an Apply,
// work for the defaults) and the load of the configuration fail the test
// once shut is set: that is the keyboard of a KB7 that is switched off.
type guarded struct {
	*fake
	t    *testing.T
	shut atomic.Bool
}

func newGuarded(t *testing.T, shut bool) *guarded {
	g := &guarded{fake: newFake(), t: t}
	g.shut.Store(shut)
	return g
}

func (g *guarded) options() Options {
	o := g.fake.options()
	o.Load = func(dir string) (*layout.Config, error) {
		if g.shut.Load() {
			g.t.Error("the configuration was loaded while the KB7 is off")
		}
		return g.fake.load(dir)
	}
	o.Loop = func(ctx context.Context, cfg *layout.Config, resume *run.Resume, status func(run.Status)) error {
		if g.shut.Load() {
			g.t.Error("the loop was started while the KB7 is off: the keyboard would be opened")
		}
		return g.fake.loop(ctx, cfg, resume, status)
	}
	o.Apply = func(ctx context.Context, cfg *layout.Config, full bool) (string, error) {
		if g.shut.Load() {
			g.t.Error("an Apply ran while the KB7 is off: the keyboard would be opened")
		}
		return g.fake.apply(ctx, cfg, full)
	}
	o.Defaults = func(ctx context.Context, job DefaultsJob, doubt bool) (string, bool, error) {
		if g.shut.Load() {
			g.t.Errorf("%v ran while the KB7 is off: the keyboard would be opened", job)
		}
		return g.fake.defaults(ctx, job, doubt)
	}
	return o
}

// wait waits for a switch to be carried out.
func wait(t *testing.T, what string, done <-chan struct{}) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out waiting for %s", what)
	}
}

// isOff reports whether the last state is Off.
func (f *fake) isOff() bool { return f.last().Phase == Off }

// phases returns the phase of every state reported from the i-th on.
func (f *fake) phases(i int) []Phase {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []Phase
	for _, st := range f.states[i:] {
		out = append(out, st.Phase)
	}
	return out
}

func TestStartingOffOpensNothing(t *testing.T) {
	g := newGuarded(t, true)
	o := g.options()
	o.Off = true
	s, err := New(t.TempDir(), o)
	if err != nil {
		t.Fatal(err)
	}
	done := serve(t, s)
	eventually(t, "Off", g.isOff)
	time.Sleep(3 * testPoll)
	if n := g.nLoaded() + g.nStarts() + g.nApplies(); n != 0 {
		t.Fatalf("%d loads, loops and applies with the KB7 off, want none", n)
	}
	for _, p := range g.phases(0) {
		if p != Off {
			t.Fatalf("phases %v, want Off alone", g.phases(0))
		}
	}
	if st := s.State(); st.Phase != Off || st.Err != "" || st.Note != "" || st.Run != noStatus {
		t.Fatalf("state %+v, want Off and nothing else", st)
	}
	s.Stop()
	waitServe(t, done)
	if st := g.last(); st.Phase != Stopped {
		t.Fatalf("last state %+v, want Stopped", st)
	}
}

// offJobs is every request that reaches the keyboard, or loads the
// configuration for it.
var offJobs = []struct {
	name string
	ask  func(s *Supervisor, dir string) error
	poll bool // taken at a poll, not from the queue
}{
	{"reload", func(s *Supervisor, _ string) error { s.Reload(); return nil }, false},
	{"reload by the request file", func(_ *Supervisor, dir string) error { return request.Write(dir, request.Reload) }, true},
	{"save", func(s *Supervisor, _ string) error { s.Apply(); return nil }, false},
	{"restore default settings", func(s *Supervisor, _ string) error { s.RestoreDefaults(); return nil }, false},
	{"keep as it is", func(s *Supervisor, _ string) error { s.KeepAsIs(); return nil }, false},
	{"save default settings again", func(s *Supervisor, _ string) error { s.SaveDefaultsAgain(); return nil }, false},
	{"factory reset", func(s *Supervisor, _ string) error { s.FactoryReset(); return nil }, false},
	{"put profiles back", func(s *Supervisor, _ string) error { s.PutProfilesBack(); return nil }, false},
}

// offFolders are the folders the jobs are asked for: in use, at rest (where
// putting the profiles back would end the rest) and with the notice of a
// changed keyboard up (where keeping it as it is, and putting the layout
// back, are carried out).
var offFolders = []struct {
	name          string
	rest, changed bool
}{
	{"in use", false, false},
	{"at rest", true, false},
	{"changed", false, true},
}

func offFolder(t *testing.T, rest, changed bool) string {
	t.Helper()
	dir := t.TempDir()
	if rest {
		if err := defaults.SetRest(dir, defaults.RestDefaults); err != nil {
			t.Fatal(err)
		}
	}
	if changed {
		if err := defaults.SetChanged(dir, defaults.ChangedFound); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// checkUntouched checks that job, asked while off, reached nothing and left
// the folder's markers alone.
func checkUntouched(t *testing.T, g *guarded, s *Supervisor, dir string, rest, changed bool, ask func(*Supervisor, string) error, poll bool) {
	t.Helper()
	loaded, starts, applies := g.nLoaded(), g.nStarts(), g.nApplies()
	jobs, _, _ := g.asked()
	from := g.nStates()
	if err := ask(s, dir); err != nil {
		t.Fatal(err)
	}
	// The request file is looked for at every poll, and a switch off asked
	// afterward is carried out behind what was queued: once it is done, so
	// is the job.
	if poll {
		time.Sleep(3 * testPoll)
	}
	wait(t, "the queue", s.SwitchOff())
	if n := g.nLoaded(); n != loaded {
		t.Errorf("%d loads of the configuration while off", n-loaded)
	}
	if n := g.nStarts(); n != starts {
		t.Errorf("%d loops started while off", n-starts)
	}
	if n := g.nApplies(); n != applies {
		t.Errorf("%d applies while off", n-applies)
	}
	if after, _, _ := g.asked(); len(after) != len(jobs) {
		t.Errorf("work for the defaults while off: %v", after[len(jobs):])
	}
	for _, p := range g.phases(from) {
		if p != Off {
			t.Errorf("phases %v reported while off, want none but Off", g.phases(from))
			break
		}
	}
	st := s.State()
	if st.Phase != Off || st.Err != "" || st.Note != "" {
		t.Errorf("state %+v, want Off without error or note", st)
	}
	if st.Rest != rest || st.Changed != changed {
		t.Errorf("state Rest %v Changed %v, want %v %v", st.Rest, st.Changed, rest, changed)
	}
	if got := atRest(t, dir); got != rest {
		t.Errorf("the rest marker: at rest %v, want %v", got, rest)
	}
	reason, err := defaults.Changed(dir)
	if err != nil {
		t.Fatal(err)
	}
	if (reason != "") != changed {
		t.Errorf("the changed marker: %q, want changed %v", reason, changed)
	}
	if _, ok, err := request.Take(dir); err != nil || ok {
		t.Errorf("a request file was left in the folder: %v, %v", ok, err)
	}
}

// Started with the KB7 off, no job opens the keyboard, loads the
// configuration or changes a marker.
func TestNoJobReachesTheKeyboardWhenStartedOff(t *testing.T) {
	for _, folder := range offFolders {
		for _, job := range offJobs {
			t.Run(folder.name+"/"+job.name, func(t *testing.T) {
				g := newGuarded(t, true)
				dir := offFolder(t, folder.rest, folder.changed)
				o := g.options()
				o.Off = true
				s, err := New(dir, o)
				if err != nil {
					t.Fatal(err)
				}
				serve(t, s)
				eventually(t, "Off", g.isOff)
				checkUntouched(t, g, s, dir, folder.rest, folder.changed, job.ask, job.poll)
			})
		}
	}
}

// The same after a switch off while Commander used the keyboard.
func TestNoJobReachesTheKeyboardAfterSwitchingOff(t *testing.T) {
	for _, folder := range offFolders {
		for _, job := range offJobs {
			t.Run(folder.name+"/"+job.name, func(t *testing.T) {
				g := newGuarded(t, false)
				g.status = &run.Status{Profile: 2}
				dir := offFolder(t, folder.rest, folder.changed)
				s, err := New(dir, g.options())
				if err != nil {
					t.Fatal(err)
				}
				serve(t, s)
				if folder.rest {
					eventually(t, "Resting", g.resting)
				} else {
					eventually(t, "the loop's status", func() bool { return g.last().Run.Profile == 2 })
				}
				wait(t, "the switch off", s.SwitchOff())
				g.shut.Store(true)
				if !g.isOff() {
					t.Fatalf("state %+v after switching off, want Off", g.last())
				}
				if !folder.rest && g.loopCtx(0).Err() == nil {
					t.Fatal("the loop still runs after switching off")
				}
				checkUntouched(t, g, s, dir, folder.rest, folder.changed, job.ask, job.poll)
			})
		}
	}
}

// Switching off forgets the profile the next loop would resume and that the
// keyboard was compared with the layout: while off it may have been used by
// hand. A reload keeps both, which is what the contrast below shows.
func TestSwitchingOffForgetsWhatWasKnown(t *testing.T) {
	for _, off := range []bool{false, true} {
		name := "reload"
		if off {
			name = "off and on"
		}
		t.Run(name, func(t *testing.T) {
			f := newFake()
			f.status = &run.Status{Profile: 2, Name: "SC"}
			s, _ := newSupervisor(t, f)
			serve(t, s)
			eventually(t, "the loop's status", func() bool { return f.last().Run.Profile == 2 })
			s.checked(false)
			if s.takeCheck() {
				t.Fatal("takeCheck is true after a comparison")
			}
			if off {
				wait(t, "the switch off", s.SwitchOff())
				if !s.takeCheck() {
					t.Error("the comparison is still counted as done after switching off")
				}
				wait(t, "the switch on", s.SwitchOn())
			} else {
				s.Reload()
			}
			eventually(t, "a second start", func() bool { return f.nStarts() == 2 })
			if off {
				wantResume(t, f, 1, nil)
				if !s.takeCheck() {
					t.Error("the keyboard is not compared again after switching on")
				}
			} else {
				wantResume(t, f, 1, &run.Resume{Profile: 2, Active: true})
				if s.takeCheck() {
					t.Error("a reload forgot the comparison")
				}
			}
		})
	}
}

// A status of the loop that was stopped does not come back as the state
// after switching on.
func TestSwitchingOnStartsWithNoStatus(t *testing.T) {
	f := newFake()
	f.status = &run.Status{Profile: 3}
	s, _ := newSupervisor(t, f)
	serve(t, s)
	eventually(t, "the loop's status", func() bool { return f.last().Run.Profile == 3 })
	wait(t, "the switch off", s.SwitchOff())
	if st := s.State(); st.Phase != Off || st.Run != noStatus {
		t.Fatalf("state %+v, want Off without a status", st)
	}
	f.set(func() { f.status = nil })
	from := f.nStates()
	wait(t, "the switch on", s.SwitchOn())
	eventually(t, "Running", func() bool { return f.last().Phase == Running })
	time.Sleep(2 * testPoll)
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, st := range f.states[from:] {
		if st.Run != noStatus {
			t.Fatalf("state %+v after switching on carries the old status", st)
		}
	}
}

func TestSwitchOnIsAReload(t *testing.T) {
	g := newGuarded(t, true)
	o := g.options()
	o.Off = true
	s, err := New(t.TempDir(), o)
	if err != nil {
		t.Fatal(err)
	}
	serve(t, s)
	eventually(t, "Off", g.isOff)
	g.shut.Store(false)
	wait(t, "the switch on", s.SwitchOn())
	eventually(t, "a start", func() bool { return g.nStarts() == 1 && g.last().Phase == Running })
	if l, n := g.nLoaded(), g.nStarts(); l != 1 || n != 1 {
		t.Fatalf("%d loads and %d loops after switching on, want 1 and 1", l, n)
	}
	wantResume(t, g.fake, 0, nil)
	// On already: nothing happens.
	wait(t, "a second switch on", s.SwitchOn())
	time.Sleep(2 * testPoll)
	if l, n := g.nLoaded(), g.nStarts(); l != 1 || n != 1 {
		t.Fatalf("%d loads and %d loops after switching on twice, want 1 and 1", l, n)
	}
	// Off already: nothing happens either.
	wait(t, "the switch off", s.SwitchOff())
	from := g.nStates()
	wait(t, "a second switch off", s.SwitchOff())
	if n := g.nStates(); n != from {
		t.Fatalf("%d states reported by switching off twice", n-from)
	}
}

// At rest a switch off and on ends at rest again: no loop, the marker kept.
func TestSwitchOffAndOnAtRestStaysAtRest(t *testing.T) {
	f := newFake()
	s, dir := restingSupervisor(t, f)
	serve(t, s)
	eventually(t, "Resting", f.resting)
	wait(t, "the switch off", s.SwitchOff())
	if st := s.State(); st.Phase != Off || !st.Rest || st.RestKind != defaults.RestDefaults {
		t.Fatalf("state %+v, want Off with the rest kept", st)
	}
	wait(t, "the switch on", s.SwitchOn())
	if !f.resting() {
		t.Fatalf("state %+v after switching on at rest, want Resting", f.last())
	}
	if n := f.nStarts(); n != 0 {
		t.Fatalf("%d loops started at rest", n)
	}
	if !atRest(t, dir) {
		t.Fatal("the rest marker is gone")
	}
}

func TestSwitchOnWithABrokenConfigurationFails(t *testing.T) {
	f := newFake()
	o := f.options()
	o.Off = true
	s, err := New(t.TempDir(), o)
	if err != nil {
		t.Fatal(err)
	}
	serve(t, s)
	eventually(t, "Off", f.isOff)
	f.set(func() { f.loadErr = errors.New("a.toml: profile is required") })
	wait(t, "the switch on", s.SwitchOn())
	if st := s.State(); st.Phase != Failed || !strings.Contains(st.Err, "profile is required") {
		t.Fatalf("state %+v, want Failed with the load error", st)
	}
	// Switching off clears the error with the rest of what was known.
	wait(t, "the switch off", s.SwitchOff())
	if st := s.State(); st.Phase != Off || st.Err != "" {
		t.Fatalf("state %+v, want Off without the error", st)
	}
}

// A switch off waits for an Apply that runs: the save is never cut short.
func TestSwitchOffWaitsForAnApply(t *testing.T) {
	f := newFake()
	f.applyFor = 200 * time.Millisecond
	s, _ := newSupervisor(t, f)
	serve(t, s)
	eventually(t, "a start", func() bool { return f.nStarts() == 1 })
	s.Apply()
	<-f.applied
	off := s.SwitchOff()
	select {
	case <-off:
		t.Fatal("switched off while the Apply ran")
	case <-time.After(50 * time.Millisecond):
	}
	wait(t, "the switch off", off)
	f.mu.Lock()
	finished := f.finished
	f.mu.Unlock()
	if finished.IsZero() {
		t.Fatal("switched off before the Apply returned")
	}
	if !f.isOff() {
		t.Fatalf("state %+v, want Off", f.last())
	}
	if n := f.nApplies(); n != 1 {
		t.Fatalf("%d applies, want 1", n)
	}
}

// The same for work for the defaults.
func TestSwitchOffWaitsForTheDefaults(t *testing.T) {
	f := newFake()
	f.defaultsFor = 200 * time.Millisecond
	s, dir := newSupervisor(t, f)
	serve(t, s)
	eventually(t, "a start", func() bool { return f.nStarts() == 1 })
	s.RestoreDefaults()
	<-f.defaultsStarted
	off := s.SwitchOff()
	select {
	case <-off:
		t.Fatal("switched off while the defaults were restored")
	case <-time.After(50 * time.Millisecond):
	}
	wait(t, "the switch off", off)
	f.mu.Lock()
	ended := f.defaultsEnd
	f.mu.Unlock()
	if ended.IsZero() {
		t.Fatal("switched off before the work returned")
	}
	if st := s.State(); st.Phase != Off || !st.Rest {
		t.Fatalf("state %+v, want Off, at rest as the work left it", st)
	}
	if !atRest(t, dir) {
		t.Fatal("the rest marker was not written")
	}
}

// Nobody is left waiting for a switch once Serve has ended, or never ran.
func TestSwitchWaitersAreLetGoWhenServeEnds(t *testing.T) {
	t.Run("asked after Serve", func(t *testing.T) {
		f := newFake()
		s, _ := newSupervisor(t, f)
		done := serve(t, s)
		eventually(t, "a start", func() bool { return f.nStarts() == 1 })
		s.Stop()
		waitServe(t, done)
		wait(t, "a switch off after Serve", s.SwitchOff())
		wait(t, "a switch on after Serve", s.SwitchOn())
		if st := s.State(); st.Phase != Stopped {
			t.Fatalf("state %+v, want Stopped", st)
		}
	})
	t.Run("queued behind a stop", func(t *testing.T) {
		f := newFake()
		s, _ := newSupervisor(t, f)
		s.Stop()
		off := s.SwitchOff()
		done := serve(t, s)
		waitServe(t, done)
		wait(t, "a switch off behind a stop", off)
		for _, p := range f.phases(0) {
			if p == Off {
				t.Fatal("a switch off behind a stop was carried out")
			}
		}
	})
	t.Run("closed without Serve", func(t *testing.T) {
		s, _ := newSupervisor(t, newFake())
		off := s.SwitchOff()
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
		wait(t, "a switch off before Close", off)
		wait(t, "a switch off after Close", s.SwitchOff())
	})
}

func TestOffPhaseString(t *testing.T) {
	if got := Off.String(); got != "off" {
		t.Errorf("Off = %q", got)
	}
}

func TestGiveBackLocksAndTakeThemAgain(t *testing.T) {
	f := newFake()
	s, dir := newSupervisor(t, f)
	serve(t, s)
	eventually(t, "a start", func() bool { return f.nStarts() == 1 })
	if err := s.GiveBackLocks(); err != nil {
		t.Fatal(err)
	}
	if !f.isOff() || userHeld() {
		t.Fatalf("state %+v, user lock held %v: want Off without the lock", f.last(), userHeld())
	}
	if held, err := runlock.Held(dir); err != nil || held {
		t.Fatalf("the folder's lock is held %v, %v", held, err)
	}
	wait(t, "a switch on without the locks", s.SwitchOn())
	if !f.isOff() || f.nStarts() != 1 {
		t.Fatalf("switched on without the locks: %+v, %d starts", f.last(), f.nStarts())
	}
	if err := s.TakeLocksAgain(); err != nil {
		t.Fatal(err)
	}
	if !userHeld() {
		t.Fatal("the user lock was not taken again")
	}
	wait(t, "the switch on", s.SwitchOn())
	eventually(t, "a second start", func() bool { return f.nStarts() == 2 })
}

func TestTakeLocksAgainFailsWhileAnotherHoldsThem(t *testing.T) {
	f := newFake()
	s, _ := newSupervisor(t, f)
	serve(t, s)
	eventually(t, "a start", func() bool { return f.nStarts() == 1 })
	if err := s.GiveBackLocks(); err != nil {
		t.Fatal(err)
	}
	release, err := acquireUser()
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if err := s.TakeLocksAgain(); !errors.Is(err, runlock.ErrUserHeld) {
		t.Fatalf("TakeLocksAgain = %v, want the user lock held", err)
	}
}

func TestGiveBackLocksKeepsTrackOfALockThatStaysHeld(t *testing.T) {
	stuck := errors.New("the handle is invalid")
	real := acquireUser
	taken, released := 0, 0
	fail := true
	acquireUser = func() (func() error, error) {
		release, err := real()
		if err != nil {
			return nil, err
		}
		taken++
		return func() error {
			if fail {
				return stuck
			}
			released++
			return release()
		}, nil
	}
	t.Cleanup(func() { acquireUser = real })
	f := newFake()
	s, dir := newSupervisor(t, f)
	serve(t, s)
	eventually(t, "a start", func() bool { return f.nStarts() == 1 })

	if err := s.GiveBackLocks(); !errors.Is(err, stuck) {
		t.Fatalf("GiveBackLocks = %v, want %v", err, stuck)
	}
	if held, err := runlock.Held(dir); err != nil || held || !userHeld() {
		t.Fatalf("folder lock held %v, %v, user lock held %v: want only the user lock", held, err, userHeld())
	}
	wait(t, "a switch on with one lock", s.SwitchOn())
	if !f.isOff() {
		t.Fatalf("switched on without the folder's lock: %+v", f.last())
	}
	if err := s.TakeLocksAgain(); err != nil {
		t.Fatalf("TakeLocksAgain with the user lock still held: %v", err)
	}
	if held, err := runlock.Held(dir); err != nil || !held || taken != 1 {
		t.Fatalf("folder lock held %v, %v, the user lock taken %d times: want held and once", held, err, taken)
	}

	if err := s.GiveBackLocks(); !errors.Is(err, stuck) {
		t.Fatalf("the second GiveBackLocks = %v, want %v", err, stuck)
	}
	fail = false
	for range 2 {
		if err := s.GiveBackLocks(); err != nil {
			t.Fatal(err)
		}
	}
	if userHeld() || released != 1 {
		t.Fatalf("user lock held %v, released %d times: want free and once", userHeld(), released)
	}
}
