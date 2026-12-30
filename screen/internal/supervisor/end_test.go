// SPDX-License-Identifier: GPL-2.0-or-later

package supervisor

import (
	"context"
	"errors"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/apply"
	"github.com/Bananenbaas/commander/screen/internal/defaults"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/runlock"
)

func hanging(t *testing.T, change func(*Options)) (s *Supervisor, f *fake, dir string, let func()) {
	t.Helper()
	f = newFake()
	gate := make(chan struct{})
	f.onStop = func() { <-gate }
	o := f.options()
	if change != nil {
		change(&o)
	}
	dir = t.TempDir()
	s, err := New(dir, o)
	if err != nil {
		t.Fatal(err)
	}
	var once sync.Once
	let = func() { once.Do(func() { close(gate) }) }
	t.Cleanup(func() {
		let()
		s.locks.giveBack()
	})
	return s, f, dir, let
}

func wantLocks(t *testing.T, when, dir string, want bool) {
	t.Helper()
	held, err := runlock.Held(dir)
	if err != nil || held != want || userHeld() != want {
		t.Errorf("%s: folder lock held %v, %v, user lock held %v; want %v", when, held, err, userHeld(), want)
	}
}

func TestNoSecondLoopBesideOneThatHangs(t *testing.T) {
	s, f, _, let := hanging(t, nil)
	serve(t, s)
	eventually(t, "a start", func() bool { return f.nStarts() == 1 })
	off := s.SwitchOff()
	s.SwitchOn()
	s.SwitchOff()
	on := s.SwitchOn()
	time.Sleep(3 * testPoll)
	select {
	case <-off:
		t.Error("the switch off was answered while the loop still runs")
	default:
	}
	if n := f.nStarts(); n != 1 {
		t.Fatalf("%d loops started while the first one still runs", n)
	}
	let()
	wait(t, "the last switch on", on)
	eventually(t, "a new loop", func() bool { return f.nStarts() >= 2 && f.last().Phase == Running })
}

func TestQuittingDoesNotHangOnALoop(t *testing.T) {
	for name, first := range map[string]func(*Supervisor){
		"a stop":                      func(*Supervisor) {},
		"a stop after a switch off":   func(s *Supervisor) { s.SwitchOff() },
		"a stop after a reload":       func(s *Supervisor) { s.Reload() },
		"a stop after a save":         func(s *Supervisor) { s.Apply() },
		"a stop after a restore":      func(s *Supervisor) { s.RestoreDefaults() },
		"a stop after giving back":    func(s *Supervisor) { go s.GiveBackLocks() },
		"a stop, the program goes on": func(s *Supervisor) { s.Stop(); s.Reload() },
	} {
		t.Run(name, func(t *testing.T) {
			s, f, dir, _ := hanging(t, nil)
			s.end.wait = 2 * testPoll
			done := serve(t, s)
			eventually(t, "a start", func() bool { return f.nStarts() == 1 })
			first(s)
			time.Sleep(testPoll)
			s.Stop()
			select {
			case err := <-done:
				if !errors.Is(err, errStillRuns) {
					t.Errorf("Serve = %v, want %v", err, errStillRuns)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("Serve hangs on a loop that doesn't stop")
			}
			jobs, _, _ := f.asked()
			if f.nStarts() != 1 || f.nApplies() != 0 || len(jobs) != 0 {
				t.Errorf("%d loops, %d saves and %d jobs beside the loop that hangs", f.nStarts()-1, f.nApplies(), len(jobs))
			}
			if err := s.FreeLocks(); !errors.Is(err, errStillRuns) {
				t.Errorf("FreeLocks = %v, want %v", err, errStillRuns)
			}
			wantLocks(t, "with a loop that still runs", dir, true)
		})
	}
}

func TestASlowLoopIsWaitedFor(t *testing.T) {
	s, f, dir, let := hanging(t, nil)
	done := serve(t, s)
	eventually(t, "a start", func() bool { return f.nStarts() == 1 })
	s.Stop()
	time.AfterFunc(3*testPoll, let)
	waitServe(t, done)
	wantLocks(t, "after a normal end", dir, false)
}

func TestTheLocksStayUntilTheyAreFreed(t *testing.T) {
	keep := func(o *Options) { o.KeepLocks = true }
	t.Run("after Serve", func(t *testing.T) {
		s, f, dir, let := hanging(t, keep)
		let()
		done := serve(t, s)
		eventually(t, "a start", func() bool { return f.nStarts() == 1 })
		s.Stop()
		waitServe(t, done)
		wantLocks(t, "after Serve", dir, true)
		if err := s.FreeLocks(); err != nil {
			t.Fatal(err)
		}
		wantLocks(t, "freed", dir, false)
	})
	t.Run("after End", func(t *testing.T) {
		s, _, dir, _ := hanging(t, keep)
		off := s.SwitchOff()
		if err := s.End(); err != nil {
			t.Fatal(err)
		}
		wait(t, "a switch off before End", off)
		wantLocks(t, "after End", dir, true)
		if err := s.FreeLocks(); err != nil {
			t.Fatal(err)
		}
		wantLocks(t, "freed", dir, false)
	})
	t.Run("after Close", func(t *testing.T) {
		s, _, dir, _ := hanging(t, keep)
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
		wantLocks(t, "after Close", dir, false)
	})
}

func savingFor(t *testing.T, work func(ctx context.Context) error, change ...func(*Supervisor)) (*Supervisor, *fake, string, <-chan error) {
	t.Helper()
	entered := make(chan struct{})
	s, f, dir, let := hanging(t, func(o *Options) {
		o.Apply = func(ctx context.Context, _ *layout.Config, _ bool) (string, error) {
			close(entered)
			return "", work(ctx)
		}
		o.Defaults = func(ctx context.Context, _ DefaultsJob, _ bool) (string, bool, error) {
			close(entered)
			return "", true, work(ctx)
		}
	})
	let()
	s.end.wait, s.end.save = 2*testPoll, 2*testPoll
	for _, c := range change {
		c(s)
	}
	done := serve(t, s)
	eventually(t, "a start", func() bool { return f.nStarts() == 1 })
	s.Apply()
	wait(t, "the save", entered)
	return s, f, dir, done
}

func TestQuittingDoesNotHangOnASave(t *testing.T) {
	gate := make(chan struct{})
	defer close(gate)
	s, f, dir, done := savingFor(t, func(context.Context) error { <-gate; return nil })
	s.Stop()
	select {
	case err := <-done:
		if !errors.Is(err, errStillRuns) {
			t.Errorf("Serve = %v, want %v", err, errStillRuns)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Serve hangs on a save that doesn't end")
	}
	if n := f.nStarts(); n != 1 {
		t.Errorf("%d loops started beside the save", n-1)
	}
	if err := s.FreeLocks(); !errors.Is(err, errStillRuns) {
		t.Errorf("FreeLocks = %v, want %v", err, errStillRuns)
	}
	wantLocks(t, "with a save that still runs", dir, true)
}

func TestALongSaveStopsAtASafePointWhenQuitting(t *testing.T) {
	var asked time.Time
	var after time.Duration
	s, _, dir, done := savingFor(t, func(ctx context.Context) error {
		<-ctx.Done()
		after = time.Since(asked)
		return apply.ErrStopped
	})
	asked = time.Now()
	s.Stop()
	waitServe(t, done)
	if after < 2*testPoll {
		t.Errorf("the save was asked to stop after %v, want the time it gets", after)
	}
	wantLocks(t, "after the save stopped", dir, false)
	if owed, err := defaults.Owed(dir); err != nil || !owed {
		t.Errorf("owed = %v, %v: want the rest of the save written at the next start", owed, err)
	}
}

func TestASaveMayFinishWhenQuitting(t *testing.T) {
	s, f, dir, done := savingFor(t, func(ctx context.Context) error {
		time.Sleep(testPoll)
		return ctx.Err()
	})
	s.Stop()
	waitServe(t, done)
	if owed, err := defaults.Owed(dir); err != nil || owed || f.last().Err != "" {
		t.Errorf("owed = %v, %v, state %+v: want a save that worked", owed, err, f.last())
	}
}

func TestAWriteThatGoesOnMayFinishWhenQuitting(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var moved atomic.Int64
		s, _, dir, done := savingFor(t, func(ctx context.Context) error {
			<-ctx.Done()
			for range 12 {
				time.Sleep(testPoll)
				moved.Store(time.Now().UnixNano())
			}
			return apply.ErrStopped
		}, func(s *Supervisor) {
			s.end.hard = time.Minute
			s.end.moved = func() time.Time { return time.Unix(0, moved.Load()) }
		})
		s.Stop()
		waitServe(t, done)
		wantLocks(t, "after the picture was finished", dir, false)
	})
}

func TestAWriteWithoutEndDoesNotHoldUpQuitting(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		gate := make(chan struct{})
		defer close(gate)
		s, _, dir, done := savingFor(t, func(context.Context) error { <-gate; return nil }, func(s *Supervisor) {
			s.end.hard = 6 * testPoll
			s.end.moved = time.Now
		})
		began := time.Now()
		s.Stop()
		select {
		case err := <-done:
			if !errors.Is(err, errStillRuns) {
				t.Errorf("Serve = %v, want %v", err, errStillRuns)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("Serve waits without end for a write that goes on")
		}
		if d := time.Since(began); d < 8*testPoll {
			t.Errorf("a write that goes on was given up after %v", d)
		}
		wantLocks(t, "with a write that still goes on", dir, true)
	})
}

func TestWorkThatIsBrokenOffIsKnownAtTheNextStart(t *testing.T) {
	for name, tt := range map[string]struct {
		ask     func(*Supervisor)
		changed bool
	}{
		"a save":                     {ask: (*Supervisor).Apply},
		"restoring default settings": {(*Supervisor).RestoreDefaults, true},
		"a factory reset":            {(*Supervisor).FactoryReset, true},
	} {
		t.Run(name, func(t *testing.T) {
			var owed, whole bool
			var changed string
			var dir string
			entered, gate := make(chan struct{}), make(chan struct{})
			look := func() {
				owed, _ = defaults.Owed(dir)
				whole, _ = defaults.Interrupted(dir)
				changed, _ = defaults.Changed(dir)
				close(entered)
				<-gate
			}
			s, f, d, let := hanging(t, func(o *Options) {
				o.Apply = func(context.Context, *layout.Config, bool) (string, error) { look(); return "", nil }
				o.Defaults = func(context.Context, DefaultsJob, bool) (string, bool, error) { look(); return "", true, nil }
			})
			let()
			dir = d
			serve(t, s)
			eventually(t, "a start", func() bool { return f.nStarts() == 1 })
			tt.ask(s)
			wait(t, "the work", entered)
			if tt.changed != (changed == defaults.ChangedUnfinished) || tt.changed == owed || tt.changed == whole {
				t.Errorf("before the first write: owed %v, interrupted %v, changed %q", owed, whole, changed)
			}
			close(gate)
			wait(t, "the work done", s.SwitchOff())
			owed, _ = defaults.Owed(dir)
			changed, _ = defaults.Changed(dir)
			if owed || changed != "" {
				t.Errorf("after work that succeeded: owed %v, changed %q", owed, changed)
			}
		})
	}
}

func TestASaveThatWasBrokenOffIsDoneAgainInFull(t *testing.T) {
	dir := t.TempDir()
	if err := defaults.SetInterrupted(dir); err != nil {
		t.Fatal(err)
	}
	f, h := newFake(), newHandLoop()
	o := f.options()
	o.Loop = h.loop
	s, err := New(dir, o)
	if err != nil {
		t.Fatal(err)
	}
	serve(t, s)
	eventually(t, "a start", func() bool { return h.nStarts() == 1 })
	f.set(func() { f.applyErr = errNoAnswer })
	h.report(inUse)
	eventually(t, "the save again", func() bool { return f.nApplies() == 1 && h.nStarts() == 2 })
	if again, err := defaults.Interrupted(dir); err != nil || !again {
		t.Errorf("after a try that failed: interrupted %v, %v", again, err)
	}
	f.set(func() { f.applyErr = nil })
	s.Apply()
	eventually(t, "the user's own save", func() bool { return f.nApplies() == 2 && h.nStarts() == 3 })
	s.Apply()
	eventually(t, "a later save", func() bool { return f.nApplies() == 3 && h.nStarts() == 4 })
	if _, _, fulls := f.asked(); !slices.Equal(fulls, []bool{true, true, false}) {
		t.Errorf("every picture again: %v, want until one save worked", fulls)
	}
}
