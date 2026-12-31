// SPDX-License-Identifier: GPL-2.0-or-later

package module

import (
	"context"
	"testing"
	"testing/synctest"
	"time"
)

type phased interface{ Phase(ID) Phase }

func wantPhase(t *testing.T, r phased, when string, want Phase) {
	t.Helper()
	synctest.Wait()
	if got := r.Phase("a"); got != want {
		t.Errorf("%s: %s, want %s", when, got, want)
	}
}

func TestPhaseOfAStopThatTakesLong(t *testing.T) {
	slowly(t, func(r *slowRig) {
		wantPhase(t, r, "after the start", Running)
		time.AfterFunc(StopWait-time.Second, func() { wantPhase(t, r, "during the wait", Stopping) })
		r.set(false)
		wantPhase(t, r, "after the wait", StillStopping)
		r.set(true)
		time.Sleep(48 * time.Hour)
		wantPhase(t, r, "turned on again, two days later", StillStopping)
		r.a.end(0)
		wantPhase(t, r, "after the end", Running)
		close(r.a.insts[1].ended)
		r.set(false)
		wantPhase(t, r, "after a stop in time", Stopped)
	})
}

func TestPhaseOfAStartThatTakesLong(t *testing.T) {
	gated(t, func(r *gatedRig) {
		<-r.started
		wantPhase(t, r, "while it starts", Starting)
		if err := r.SetOn("a", false, StopWait); err != nil {
			t.Error(err)
		}
		wantPhase(t, r, "turned off while it starts", Starting)
		r.open()
		wantPhase(t, r, "started too late", Stopping)
		time.Sleep(2 * StopWait)
		wantPhase(t, r, "after the wait", StillStopping)
		r.endAll()
		wantPhase(t, r, "after the end", Stopped)
	})
}

func TestPhaseOfADeviceThatDoesNotRun(t *testing.T) {
	bad := mod("a", 1)
	bad.failing = true
	r, err := NewRegistry([]Module{bad}, Settings{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := r.Phase("a"); got != Stopped {
		t.Errorf("before the start: %s", got)
	}
	r.Start(t.Context(), host)
	var none *Registry
	if a, b, c := r.Phase("a"), r.Phase("nope"), none.Phase("a"); a != Stopped || b != Stopped || c != Stopped {
		t.Errorf("failed to start %s, unknown %s, no registry %s, want %s", a, b, c, Stopped)
	}
}

func TestPhaseRightAfterAShortWait(t *testing.T) {
	slowly(t, func(r *slowRig) {
		if err := r.SetOn("a", false, 10*time.Millisecond); err != nil {
			t.Error(err)
		}
		wantPhase(t, r, "after 10 ms", StillStopping)
		if n := r.a.insts[0].stops; n > 2 {
			t.Errorf("asked %d times", n)
		}
	})
}

func TestPhaseOfAStopThatSaysNoTooSoon(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := &hastyModule{fakeModule{info: Info{ID: "a", Name: "Pad"}}, &hastyInstance{left: 7}}
		r, err := NewRegistry([]Module{m}, Settings{}, nil)
		if err != nil {
			t.Fatal(err)
		}
		r.Start(t.Context(), host)
		time.AfterFunc(StopWait-time.Millisecond, func() { wantPhase(t, r, "before the wait is over", Stopping) })
		if err := r.SetOn("a", false, StopWait); err != nil {
			t.Error(err)
		}
		wantPhase(t, r, "after the wait", StillStopping)
		time.Sleep(3 * askPause)
		wantPhase(t, r, "after the end", Stopped)
	})
}

type unevenInstance struct {
	slowInstance
	asked bool
}

func (i *unevenInstance) Stop(wait time.Duration) bool {
	if !i.asked {
		i.asked = true
		return false
	}
	return i.slowInstance.Stop(wait)
}

type unevenModule struct {
	fakeModule
	inst *unevenInstance
}

func (m *unevenModule) Start(context.Context, Host) (Instance, error) { return m.inst, nil }

func TestPhaseOfAStopThatSaysNoAndThenWaits(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := &unevenModule{fakeModule{info: Info{ID: "a", Name: "Pad"}}, &unevenInstance{slowInstance: slowInstance{ended: make(chan struct{})}}}
		r, err := NewRegistry([]Module{m}, Settings{}, nil)
		if err != nil {
			t.Fatal(err)
		}
		r.Start(t.Context(), host)
		if err := r.SetOn("a", false, StopWait); err != nil {
			t.Error(err)
		}
		wantPhase(t, r, "after the wait", StillStopping)
		close(m.inst.ended)
		wantPhase(t, r, "after the end", Stopped)
	})
}

type overtimeInstance struct{ slowInstance }

func (i *overtimeInstance) Stop(wait time.Duration) bool {
	time.Sleep(wait + time.Second)
	return i.over()
}

type overtimeModule struct {
	fakeModule
	inst *overtimeInstance
}

func (m *overtimeModule) Start(context.Context, Host) (Instance, error) { return m.inst, nil }

func TestPhaseAtTheMomentThatTheCallerStopsWaiting(t *testing.T) {
	for _, wait := range []time.Duration{0, StopWait} {
		synctest.Test(t, func(t *testing.T) {
			m := &overtimeModule{fakeModule{info: Info{ID: "a", Name: "Pad"}}, &overtimeInstance{slowInstance{ended: make(chan struct{})}}}
			r, err := NewRegistry([]Module{m}, Settings{}, nil)
			if err != nil {
				t.Fatal(err)
			}
			r.Start(t.Context(), host)
			if err := r.SetOn("a", false, wait); err != nil {
				t.Error(err)
			}
			if got := r.Phase("a"); got != StillStopping {
				t.Errorf("right after a wait of %v: %s", wait, got)
			}
			time.AfterFunc(time.Millisecond, func() { close(m.inst.ended) })
			time.Sleep(time.Minute)
			wantPhase(t, r, "after the end", Stopped)
		})
	}
}

func TestPhaseForACallerWhoWaitsLessThanTheFirstOne(t *testing.T) {
	slowly(t, func(r *slowRig) {
		go r.SetOn("a", false, StopWait)
		synctest.Wait()
		if err := r.SetOn("a", false, time.Second); err != nil {
			t.Error(err)
		}
		wantPhase(t, r, "the first one still waits", Stopping)
		time.Sleep(StopWait)
		wantPhase(t, r, "after the first wait", StillStopping)
	})
}
