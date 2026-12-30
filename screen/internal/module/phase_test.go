// SPDX-License-Identifier: GPL-2.0-or-later

package module

import (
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
