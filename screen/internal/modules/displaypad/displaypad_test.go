// SPDX-License-Identifier: GPL-2.0-or-later

package displaypad

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/action"
	"github.com/Bananenbaas/commander/screen/internal/device"
	pad "github.com/Bananenbaas/commander/screen/internal/displaypad"
	"github.com/Bananenbaas/commander/screen/internal/module"
	"github.com/Bananenbaas/commander/screen/internal/run"
)

type reports struct {
	mu   sync.Mutex
	list []any
}

func (r *reports) add(v any) { r.mu.Lock(); r.list = append(r.list, v); r.mu.Unlock() }

func (r *reports) last() any {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.list) == 0 {
		return nil
	}
	return r.list[len(r.list)-1]
}

func testHost(t *testing.T, r *reports) func(module.Info) module.Host {
	return func(module.Info) module.Host {
		return module.Host{
			Dir:      t.TempDir(),
			Logf:     t.Logf,
			Running:  func([]string) (map[string]bool, error) { return map[string]bool{}, nil },
			NewSteps: func() *run.Steps { return run.StartSteps(&action.Executor{}, t.Logf) },
			Report:   r.add,
		}
	}
}

func TestInfo(t *testing.T) {
	in := Module{}.Info()
	if in.ID != "displaypad" || in.Name != "DisplayPad" || in.Lead != "Mountain DisplayPad · 12 buttons with a screen each" ||
		in.Vendor.Name != "Base Camp" || len(in.Models) != 1 || in.Models[0].VID != 0x3282 || in.Models[0].PID != 0x0009 {
		t.Fatalf("Info = %+v", in)
	}
	got := Module{}.Identify([]device.HIDCollection{{Vendor: 0x3282, Product: 0x0009}, {Vendor: 0x046d, Product: 0xc539}})
	if len(got) != 1 || got[0].Name != "Mountain DisplayPad" {
		t.Fatalf("Identify = %+v", got)
	}
	if got := (Module{}).Identify([]device.HIDCollection{{Vendor: 0x3282, Product: 0x0001}}); len(got) != 0 {
		t.Fatalf("Identify of another Mountain device = %+v", got)
	}
}

func TestOffNeverOpens(t *testing.T) {
	var opens atomic.Int32
	var off atomic.Bool
	off.Store(true)
	m := Module{Open: func() (pad.Transport, error) {
		if off.Load() {
			t.Error("the DisplayPad was opened while its module is off")
		}
		opens.Add(1)
		return nil, pad.ErrNotFound
	}}
	r, err := module.NewRegistry([]module.Module{m}, module.Settings{Off: []string{"displaypad"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	rep := &reports{}
	r.Start(context.Background(), testHost(t, rep))
	r.ReloadAll()
	r.Values()
	time.Sleep(100 * time.Millisecond)
	if opens.Load() != 0 || rep.last() != nil {
		t.Fatalf("off: %d opens, report %v", opens.Load(), rep.last())
	}

	off.Store(false)
	if err := r.SetOn(ID, true, time.Second); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for opens.Load() == 0 {
		if time.Now().After(deadline) {
			t.Fatal("switched on, the loop never looked for the DisplayPad")
		}
		time.Sleep(10 * time.Millisecond)
	}
	r.ReloadAll()
	r.Values()

	if err := r.SetOn(ID, false, 5*time.Second); err != nil {
		t.Fatal(err)
	}
	off.Store(true)
	if st, ok := rep.last().(pad.Status); !ok || st != (pad.Status{}) {
		t.Fatalf("after switching off the last report is %#v, want a DisplayPad not in use", rep.last())
	}
	n := opens.Load()
	time.Sleep(100 * time.Millisecond)
	if opens.Load() != n {
		t.Fatal("the loop went on after its module was switched off")
	}
	if !r.Stop(time.Second) {
		t.Fatal("Stop")
	}
}

func TestReloadAndValuesDoNotWait(t *testing.T) {
	i := &instance{reload: make(chan struct{}, 1), values: make(chan struct{}, 1)}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for range 3 {
			i.Reload()
			i.Values()
		}
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("a loop that is busy holds up its caller")
	}
	if len(i.reload) != 1 || len(i.values) != 1 {
		t.Errorf("%d reloads and %d values wait, want 1 each", len(i.reload), len(i.values))
	}
}

type stuckPC struct{ gate chan struct{} }

func (s stuckPC) Down(action.Key) error      { return nil }
func (s stuckPC) Up(action.Key) error        { return nil }
func (s stuckPC) Run(string, []string) error { <-s.gate; return nil }
func (s stuckPC) Open(string) error          { return nil }

func TestStopHasOneDeadline(t *testing.T) {
	dir := t.TempDir()
	synctest.Test(t, func(t *testing.T) {
		pc := stuckPC{gate: make(chan struct{})}
		rep := &reports{}
		m := Module{Open: func() (pad.Transport, error) { <-pc.gate; return nil, pad.ErrNotFound }}
		inst, err := m.Start(context.Background(), module.Host{
			Dir: dir, Logf: t.Logf, Report: rep.add,
			Running:  func([]string) (map[string]bool, error) { return map[string]bool{}, nil },
			NewSteps: func() *run.Steps { return run.StartSteps(&action.Executor{Keys: action.NewKeys(pc), L: pc}, t.Logf) },
		})
		if err != nil {
			t.Fatal(err)
		}
		inst.(*instance).steps.Tap([]action.Step{action.Run{Program: "slow"}}, action.Press{}, "a button")
		synctest.Wait()
		began := time.Now()
		if inst.Stop(5 * time.Second) {
			t.Error("Stop says that it stopped while its loop and a step still run")
		}
		if d := time.Since(began); d != 5*time.Second {
			t.Errorf("Stop took %v, want the 5s it was given", d)
		}
		close(pc.gate)
		for range 2 {
			if !inst.Stop(5 * time.Second) {
				t.Error("Stop again doesn't see that everything ended")
			}
		}
		if st, ok := rep.last().(pad.Status); !ok || st != (pad.Status{}) {
			t.Errorf("the last report is %#v, want a DisplayPad not in use", rep.last())
		}
	})
}

type notingPC struct{ ran atomic.Int32 }

func (n *notingPC) Down(action.Key) error      { n.ran.Add(1); return nil }
func (n *notingPC) Up(action.Key) error        { return nil }
func (n *notingPC) Run(string, []string) error { n.ran.Add(1); return nil }
func (n *notingPC) Open(string) error          { n.ran.Add(1); return nil }

func TestStopEndsAMacroWhileTheLoopIsBusy(t *testing.T) {
	dir := t.TempDir()
	synctest.Test(t, func(t *testing.T) {
		pc, gate := &notingPC{}, make(chan struct{})
		m := Module{Open: func() (pad.Transport, error) { <-gate; return nil, pad.ErrNotFound }}
		inst, err := m.Start(context.Background(), module.Host{
			Dir: dir, Logf: t.Logf,
			Running:  func([]string) (map[string]bool, error) { return map[string]bool{}, nil },
			NewSteps: func() *run.Steps { return run.StartSteps(&action.Executor{Keys: action.NewKeys(pc), L: pc}, t.Logf) },
		})
		if err != nil {
			t.Fatal(err)
		}
		inst.(*instance).steps.Tap([]action.Step{action.Wait{D: time.Second}, action.Run{Program: "late"}}, action.Press{}, "a button")
		synctest.Wait()
		if inst.Stop(5 * time.Second) {
			t.Error("Stop says that it stopped while its loop still runs")
		}
		if n := pc.ran.Load(); n != 0 {
			t.Errorf("%d steps ran after the DisplayPad was turned off", n)
		}
		close(gate)
		if !inst.Stop(5 * time.Second) {
			t.Error("Stop again doesn't see that everything ended")
		}
	})
}
