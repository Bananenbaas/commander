// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/bridge"
	"github.com/Bananenbaas/commander/screen/internal/run"
	"github.com/Bananenbaas/commander/screen/internal/supervisor"
)

// shortWork makes the "work" events come every few ms for one test.
func shortWork(t *testing.T) {
	t.Helper()
	was := workEvery
	workEvery = 20 * time.Millisecond
	t.Cleanup(func() { workEvery = was })
}

// nextWork reads events until a "work" event arrives, or fails after a
// second.
func nextWork(t *testing.T, s *Service) WorkEvent {
	t.Helper()
	timeout := time.After(time.Second)
	for {
		select {
		case m := <-s.Events():
			if m.Event != "work" {
				continue
			}
			var w WorkEvent
			if err := json.Unmarshal(m.Data, &w); err != nil {
				t.Fatalf("work event %s: %v", m.Data, err)
			}
			if w.Work == nil {
				t.Fatalf("work event %s has no list", m.Data)
			}
			return w
		case <-timeout:
			t.Fatal("no work event")
		}
	}
}

// noWork fails when a "work" event arrives within ten ticks.
func noWork(t *testing.T, s *Service) {
	t.Helper()
	timeout := time.After(10 * workEvery)
	for {
		select {
		case m := <-s.Events():
			if m.Event == "work" {
				t.Fatalf("work event %s, want none", m.Data)
			}
		case <-timeout:
			return
		}
	}
}

// blockingCheck is a service whose checkUpdate call runs until release is
// closed.
func blockingCheck(t *testing.T) (*Service, chan struct{}) {
	t.Helper()
	release := make(chan struct{})
	d := (&fake{}).deps(writeFolder(t))
	d.CheckNow = func(ctx context.Context) error {
		select {
		case <-release:
		case <-ctx.Done():
		}
		return nil
	}
	return newService(t, d), release
}

// TestWorkEventsWhileACallRuns: while a call runs, every tick sends a "work"
// event with the call, its device and how long it runs; when it ends one
// event with no work goes out, and then none.
func TestWorkEventsWhileACallRuns(t *testing.T) {
	shortWork(t)
	s, release := blockingCheck(t)
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.Handle(context.Background(), "checkUpdate", json.RawMessage(`{"device":"g703"}`))
	}()
	last := int64(-1)
	for i := 0; i < 3; i++ {
		w := nextWork(t, s)
		if len(w.Work) != 1 || w.Work[0].Device != "g703" || w.Work[0].Call != "checkUpdate" {
			t.Fatalf("tick %d: %+v, want the g703's checkUpdate", i, w.Work)
		}
		if w.Work[0].MS < last {
			t.Errorf("tick %d: %d ms after %d ms", i, w.Work[0].MS, last)
		}
		last = w.Work[0].MS
	}
	close(release)
	<-done
	if w := nextWork(t, s); len(w.Work) != 0 {
		t.Fatalf("after the end: %+v, want no work", w.Work)
	}
	noWork(t, s)
}

// TestNoWorkEventsWhenIdle: no work, no events; a call that ends before the
// first tick sends none either, not even the end.
func TestNoWorkEventsWhenIdle(t *testing.T) {
	shortWork(t)
	s := newService(t, (&fake{}).deps(writeFolder(t)))
	noWork(t, s)
	for _, call := range []string{"alive", "update", "nothing such"} {
		s.Handle(context.Background(), call, nil)
	}
	noWork(t, s)
}

// TestAliveReadsNothing: the window's check answers at once with nothing.
func TestAliveReadsNothing(t *testing.T) {
	s := newService(t, (&fake{}).deps(writeFolder(t)))
	out, err := s.Handle(context.Background(), "alive", nil)
	if out != nil || err != nil {
		t.Fatalf("alive = %v, %v; want nil, nil", out, err)
	}
}

// TestWorkEventsForTheKB7: the KB7's loop is running work while it applies
// and while the KB7 is away after a reload, as one piece that keeps its
// start; it ends with the state that says neither.
func TestWorkEventsForTheKB7(t *testing.T) {
	shortWork(t)
	s := newService(t, (&fake{}).deps(writeFolder(t)))
	none := run.Status{Profile: -1}
	s.SetState(supervisor.State{Phase: supervisor.Applying, Run: none})
	w := nextWork(t, s)
	if len(w.Work) != 1 || w.Work[0] != (Work{Device: "kb7", Call: kb7WorkApply, MS: w.Work[0].MS}) {
		t.Fatalf("applying: %+v", w.Work)
	}
	applied := w.Work[0].MS
	s.SetState(supervisor.State{Phase: supervisor.Running, Run: none, Reloading: true})
	for {
		w = nextWork(t, s)
		if len(w.Work) == 1 && w.Work[0].Call == kb7WorkReload {
			break
		}
	}
	if w.Work[0].Device != "kb7" || w.Work[0].MS < applied {
		t.Fatalf("reloading: %+v, want the KB7's piece from before (%d ms)", w.Work, applied)
	}
	s.SetState(supervisor.State{Phase: supervisor.Running, Run: none})
	for {
		w = nextWork(t, s)
		if len(w.Work) == 0 {
			break
		}
	}
	noWork(t, s)
}

// TestWorkEventListsTheOldestFirst: two pieces, in the order they began;
// the event at the end comes only with the last.
func TestWorkEventListsTheOldestFirst(t *testing.T) {
	shortWork(t)
	s := newService(t, (&fake{}).deps(writeFolder(t)))
	endA := s.work.begin("displaypad", "saveDisplayPad")
	endB := s.work.begin("", "saveDeviceProfiles")
	w := nextWork(t, s)
	if len(w.Work) != 2 || w.Work[0].Device != "displaypad" || w.Work[1].Call != "saveDeviceProfiles" || w.Work[1].Device != "" {
		t.Fatalf("%+v, want the DisplayPad's piece, then the one without a device", w.Work)
	}
	endA()
	endA() // a second end changes nothing
	for {
		w = nextWork(t, s)
		if len(w.Work) == 1 {
			break
		}
		if len(w.Work) == 0 {
			t.Fatal("the end went out while a piece still runs")
		}
	}
	if w.Work[0].Call != "saveDeviceProfiles" {
		t.Fatalf("%+v, want the piece that runs", w.Work)
	}
	endB()
	for len(w.Work) != 0 {
		w = nextWork(t, s)
	}
	noWork(t, s)
}

// TestWorkDeviceIsShort: a device argument that is not an id of Commander's
// is left out of the event.
func TestWorkDeviceIsShort(t *testing.T) {
	for args, want := range map[string]string{
		`{"device":"g703"}`: "g703",
		`{"device":"` + strings.Repeat("x", maxWorkDevice+1) + `"}`: "",
		`{"profile":1}`: "",
		`[1, 2]`:        "",
		``:              "",
	} {
		w := newWorkList(func(bridge.Message) {})
		end := w.begin(deviceArg(json.RawMessage(args)), "c")
		if got := w.event().Work[0].Device; got != want {
			t.Errorf("%s: device %q, want %q", args, got, want)
		}
		end()
		w.close()
	}
}

// TestWorkStopsAtClose: Close stops the ticker and waits for it, also while a
// call still runs; nothing is sent after, not when that call ends, and work
// that begins after Close starts nothing.
func TestWorkStopsAtClose(t *testing.T) {
	shortWork(t)
	s, release := blockingCheck(t)
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.Handle(context.Background(), "checkUpdate", nil)
	}()
	nextWork(t, s)
	closed := make(chan struct{})
	go func() { s.Close(); close(closed) }()
	select {
	case <-closed:
	case <-time.After(time.Second):
		t.Fatal("Close waits for the call")
	}
	end := s.work.begin("kb7", "saveScreen")
	s.SetState(supervisor.State{Phase: supervisor.Applying, Run: run.Status{Profile: -1}})
	close(release)
	<-done
	end()
	// What the ticker queued before Close may still be there; nothing after.
	s.DropEvents()
	noWork(t, s)
	s.work.mu.Lock()
	stop := s.work.stop
	s.work.mu.Unlock()
	if stop != nil {
		t.Error("a ticker runs after Close")
	}
}
