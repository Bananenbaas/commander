// SPDX-License-Identifier: GPL-2.0-or-later

package supervisor

import (
	"errors"
	"sync"
	"testing"
	"time"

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
				if !errors.Is(err, errLoopRuns) {
					t.Errorf("Serve = %v, want %v", err, errLoopRuns)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("Serve hangs on a loop that doesn't stop")
			}
			jobs, _, _ := f.asked()
			if f.nStarts() != 1 || f.nApplies() != 0 || len(jobs) != 0 {
				t.Errorf("%d loops, %d saves and %d jobs beside the loop that hangs", f.nStarts()-1, f.nApplies(), len(jobs))
			}
			if err := s.FreeLocks(); !errors.Is(err, errLoopRuns) {
				t.Errorf("FreeLocks = %v, want %v", err, errLoopRuns)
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
