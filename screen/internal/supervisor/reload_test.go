// SPDX-License-Identifier: GPL-2.0-or-later

package supervisor

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/run"
)

// handLoop is a Loop whose status reports the test makes by hand. Like the
// real loop, every loop started first reports that it looks for the
// keyboard.
type handLoop struct {
	mu     sync.Mutex
	status func(run.Status)
	starts int
	endErr chan error // a loop ends with what arrives here
}

func newHandLoop() *handLoop { return &handLoop{endErr: make(chan error, 1)} }

func (h *handLoop) loop(ctx context.Context, _ *layout.Config, _ *run.Resume, status func(run.Status)) error {
	h.mu.Lock()
	h.status = status
	h.starts++
	h.mu.Unlock()
	status(run.Status{Profile: -1, Waiting: "keyboard"})
	select {
	case <-ctx.Done():
		return nil
	case err := <-h.endErr:
		return err
	}
}

// report has the loop that runs report rs.
func (h *handLoop) report(rs run.Status) {
	h.mu.Lock()
	status := h.status
	h.mu.Unlock()
	status(rs)
}

func (h *handLoop) nStarts() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.starts
}

var inUse = run.Status{Profile: 0, Name: "Desktop"}

// startInUse serves a supervisor with a hand loop and waits until the
// keyboard is in use on profile 0.
func startInUse(t *testing.T, f *fake, h *handLoop, prepare func(*Supervisor)) *Supervisor {
	t.Helper()
	o := f.options()
	o.Loop = h.loop
	s, err := New(t.TempDir(), o)
	if err != nil {
		t.Fatal(err)
	}
	if prepare != nil {
		prepare(s)
	}
	serve(t, s)
	eventually(t, "the first loop", func() bool { return h.nStarts() == 1 })
	h.report(inUse)
	eventually(t, "the keyboard in use", func() bool { return f.last().Run == inUse })
	return s
}

// reloadAndWait asks for a reload and waits until the new loop has said
// that it looks for the keyboard.
func reloadAndWait(t *testing.T, s *Supervisor, f *fake, h *handLoop, starts int) {
	t.Helper()
	s.Reload()
	eventually(t, "the loop started again", func() bool {
		return h.nStarts() == starts && f.last().Run.Waiting == "keyboard"
	})
}

// statesSince returns the states reported from the n-th on.
func (f *fake) statesSince(n int) []State {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]State(nil), f.states[n:]...)
}

func TestReloadOfAKeyboardInUseSaysSoUntilItIsBack(t *testing.T) {
	f := newFake()
	h := newHandLoop()
	s := startInUse(t, f, h, nil)
	n := f.nStates()
	reloadAndWait(t, s, f, h, 2)
	states := f.statesSince(n)
	if st := states[0]; st.Phase != Running || st.Run != noStatus || !st.Reloading {
		t.Fatalf("first state of the reload %+v, want Running without a status, Reloading", st)
	}
	for _, st := range states {
		if !st.Reloading {
			t.Fatalf("state %+v during the reload, want Reloading", st)
		}
	}
	if st := f.last(); st.Run.Waiting != "keyboard" || !st.Reloading {
		t.Fatalf("state %+v, want the loop looking for the keyboard, still Reloading", st)
	}
	h.report(inUse)
	eventually(t, "the keyboard back", func() bool { return f.last().Run == inUse })
	if st := f.last(); st.Reloading {
		t.Fatalf("state %+v once the keyboard is back, want Reloading ended", st)
	}
}

// The reload is reported as one state: a second one only for Reloading
// would bring the tray's "Configuration reloaded" twice.
func TestReloadIsOneState(t *testing.T) {
	f := newFake()
	h := newHandLoop()
	s := startInUse(t, f, h, nil)
	n := f.nStates()
	reloadAndWait(t, s, f, h, 2)
	none := 0
	for _, st := range f.statesSince(n) {
		if st.Phase == Running && st.Run == noStatus {
			none++
		}
	}
	if none != 1 {
		t.Fatalf("%d states without a status for one reload, want 1", none)
	}
}

func TestStartIsNoReload(t *testing.T) {
	f := newFake()
	h := newHandLoop()
	startInUse(t, f, h, nil)
	for _, st := range f.statesSince(0) {
		if st.Reloading {
			t.Fatalf("state %+v at the start, want no Reloading", st)
		}
	}
}

func TestReloadOfAKeyboardNotConnectedIsNoReload(t *testing.T) {
	f := newFake()
	h := newHandLoop()
	o := f.options()
	o.Loop = h.loop
	s, err := New(t.TempDir(), o)
	if err != nil {
		t.Fatal(err)
	}
	serve(t, s)
	eventually(t, "the loop looking for the keyboard", func() bool { return f.last().Run.Waiting == "keyboard" })
	reloadAndWait(t, s, f, h, 2)
	for _, st := range f.statesSince(0) {
		if st.Reloading {
			t.Fatalf("state %+v, want no Reloading: the keyboard was not there before", st)
		}
	}
}

func TestReloadEndsWhenTheKeyboardDoesNotAnswer(t *testing.T) {
	for _, waiting := range []string{run.WaitReplug, "Swarm II"} {
		t.Run(waiting, func(t *testing.T) {
			f := newFake()
			h := newHandLoop()
			s := startInUse(t, f, h, nil)
			reloadAndWait(t, s, f, h, 2)
			h.report(run.Status{Profile: -1, Waiting: waiting})
			eventually(t, "the loop waiting", func() bool { return f.last().Run.Waiting == waiting })
			if st := f.last(); st.Reloading {
				t.Fatalf("state %+v, want Reloading ended", st)
			}
		})
	}
}

func TestReloadEndsWhenTheKeyboardDoesNotComeBack(t *testing.T) {
	f := newFake()
	h := newHandLoop()
	var mu sync.Mutex
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	pass := func(d time.Duration) {
		mu.Lock()
		defer mu.Unlock()
		now = now.Add(d)
	}
	s := startInUse(t, f, h, func(s *Supervisor) {
		s.now = func() time.Time {
			mu.Lock()
			defer mu.Unlock()
			return now
		}
	})
	reloadAndWait(t, s, f, h, 2)
	pass(reloadLimit - time.Second)
	time.Sleep(3 * testPoll)
	if st := f.last(); !st.Reloading {
		t.Fatalf("state %+v before the limit, want Reloading", st)
	}
	pass(time.Second)
	eventually(t, "the reload given up", func() bool { return !f.last().Reloading })
	if st := f.last(); st.Phase != Running || st.Run.Waiting != "keyboard" {
		t.Fatalf("state %+v, want the loop still looking for the keyboard", st)
	}
}

func TestSecondReloadKeepsSayingSo(t *testing.T) {
	f := newFake()
	h := newHandLoop()
	s := startInUse(t, f, h, nil)
	reloadAndWait(t, s, f, h, 2)
	n := f.nStates()
	reloadAndWait(t, s, f, h, 3)
	for _, st := range f.statesSince(n) {
		if !st.Reloading {
			t.Fatalf("state %+v during the second reload, want Reloading", st)
		}
	}
	h.report(inUse)
	eventually(t, "the keyboard back", func() bool { return f.last().Run == inUse && !f.last().Reloading })
}

func TestReloadEndsWhenTheLoopFails(t *testing.T) {
	f := newFake()
	h := newHandLoop()
	s := startInUse(t, f, h, nil)
	reloadAndWait(t, s, f, h, 2)
	h.endErr <- errors.New("run: broken")
	eventually(t, "Failed", func() bool { return f.last().Phase == Failed })
	if st := f.last(); st.Reloading || st.Err != "run: broken" {
		t.Fatalf("state %+v, want Failed with the loop's error, Reloading ended", st)
	}
}

func TestReloadEndsWhenServeStops(t *testing.T) {
	f := newFake()
	h := newHandLoop()
	s := startInUse(t, f, h, nil)
	reloadAndWait(t, s, f, h, 2)
	s.Stop()
	eventually(t, "Stopped", func() bool { return f.last().Phase == Stopped })
	if st := f.last(); st.Reloading {
		t.Fatalf("state %+v, want Reloading ended", st)
	}
}

// After an Apply the keyboard is away while the new loop opens it, as after
// a reload: the state says so until the loop reports it back.
func TestApplyOfAKeyboardInUseSaysItIsAwayUntilItIsBack(t *testing.T) {
	f := newFake()
	h := newHandLoop()
	s := startInUse(t, f, h, nil)
	s.Apply()
	eventually(t, "the loop started again", func() bool {
		return h.nStarts() == 2 && f.last().Phase == Running && f.last().Run.Waiting == "keyboard"
	})
	if st := f.last(); !st.Reloading {
		t.Fatalf("state %+v after the Apply, want Reloading until the keyboard is back", st)
	}
	h.report(inUse)
	eventually(t, "the keyboard back", func() bool { return f.last().Run == inUse })
	if st := f.last(); st.Reloading {
		t.Fatalf("state %+v once the keyboard is back, want Reloading ended", st)
	}
}

func TestApplyDuringAReloadEndsIt(t *testing.T) {
	f := newFake()
	h := newHandLoop()
	s := startInUse(t, f, h, nil)
	reloadAndWait(t, s, f, h, 2)
	s.Apply()
	eventually(t, "Applying", func() bool { return f.sawApplying() })
	for _, st := range f.statesSince(0) {
		if st.Phase == Applying && st.Reloading {
			t.Fatalf("state %+v, want no Reloading while applying", st)
		}
	}
}
