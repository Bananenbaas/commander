// SPDX-License-Identifier: GPL-2.0-or-later

package module

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

func added(t *testing.T, r *Registry, m Module) {
	t.Helper()
	if err := r.Add(m); err != nil {
		t.Fatal(err)
	}
	synctest.Wait()
}

func idsOf(r *Registry) string {
	var ids []string
	for _, in := range r.Modules() {
		ids = append(ids, string(in.ID))
	}
	return strings.Join(ids, " ")
}

func adding(t *testing.T, set Settings, f func(t *testing.T, r *Registry, first *fakeModule)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		first := mod("b", 20)
		r, err := NewRegistry([]Module{first}, set, nil)
		if err != nil {
			t.Fatal(err)
		}
		f(t, r, first)
		if !r.Stop(StopWait) {
			t.Error("not everything stopped")
		}
	})
}

func TestADeviceFoundWhileCommanderRuns(t *testing.T) {
	adding(t, Settings{Names: map[string]string{"a": "Ann"}}, func(t *testing.T, r *Registry, first *fakeModule) {
		r.Start(context.Background(), host)
		var running []bool
		r.OnSwitch(func() { running = append(running, r.Instance("a") != nil) })
		a := mod("a", 10)
		added(t, r, a)
		if idsOf(r) != "a b" || !r.Known("a") || !r.On("a") || r.Name("a") != "Ann" || r.Phase("a") != Running {
			t.Errorf("modules %s, known %v, on %v, name %q, %s", idsOf(r), r.Known("a"), r.On("a"), r.Name("a"), r.Phase("a"))
		}
		if len(running) == 0 || !running[len(running)-1] {
			t.Errorf("told while it runs: %v, want true at last", running)
		}
		r.ReloadAll()
		if a.starts != 1 || first.starts != 1 || a.insts[0].reloads != 1 {
			t.Errorf("starts %d and %d, %d reloads", a.starts, first.starts, a.insts[0].reloads)
		}
		r.Stop(StopWait)
		if a.insts[0].stops != 1 {
			t.Errorf("stopped %d times", a.insts[0].stops)
		}
	})
}

func TestADeviceThatIsOffIsAddedAndNotStarted(t *testing.T) {
	adding(t, Settings{Off: []string{"a"}}, func(t *testing.T, r *Registry, _ *fakeModule) {
		r.Start(context.Background(), host)
		told := 0
		r.OnSwitch(func() { told++ })
		a := mod("a", 10)
		added(t, r, a)
		if a.starts != 0 || !r.Known("a") || r.On("a") || told == 0 {
			t.Errorf("%d starts, known %v, on %v, told %d times", a.starts, r.Known("a"), r.On("a"), told)
		}
		if err := r.SetOn("a", true, StopWait); err != nil || a.starts != 1 {
			t.Errorf("turned on: %v, %d starts", err, a.starts)
		}
	})
}

func TestAddWhileNothingRuns(t *testing.T) {
	adding(t, Settings{}, func(t *testing.T, r *Registry, _ *fakeModule) {
		early, paused, late := mod("early", 30), mod("paused", 40), mod("late", 50)
		added(t, r, early)
		if early.starts != 0 {
			t.Error("it started before the others")
		}
		r.Start(context.Background(), host)
		r.Pause(StopWait)
		added(t, r, paused)
		if early.starts != 1 || paused.starts != 0 {
			t.Errorf("during a pause: %d and %d starts, want 1 and 0", early.starts, paused.starts)
		}
		r.Resume()
		if early.starts != 2 || paused.starts != 1 {
			t.Errorf("after the pause: %d and %d starts, want 2 and 1", early.starts, paused.starts)
		}
		r.Stop(StopWait)
		added(t, r, late)
		if late.starts != 0 {
			t.Error("it started after the stop")
		}
	})
}

func TestAddRefusesWhatNewRegistryRefuses(t *testing.T) {
	adding(t, Settings{}, func(t *testing.T, r *Registry, first *fakeModule) {
		r.Start(context.Background(), host)
		again := mod("b", 5)
		if err := r.Add(again); !errors.Is(err, ErrTwice) {
			t.Errorf("a second one with the same id: %v", err)
		}
		for want, in := range map[string]Info{"without an id": {Name: "X"}, "has no name": {ID: "x"}} {
			if err := r.Add(&fakeModule{info: in}); err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("Add: %v, want %q", err, want)
			}
		}
		synctest.Wait()
		if idsOf(r) != "b" || again.starts != 0 || first.starts != 1 {
			t.Errorf("modules %s, %d and %d starts", idsOf(r), again.starts, first.starts)
		}
	})
}

func TestAddDoesNotWaitForTheStart(t *testing.T) {
	adding(t, Settings{}, func(t *testing.T, r *Registry, _ *fakeModule) {
		r.Start(context.Background(), host)
		slow := &gatedModule{&slowModule{t: t, info: Info{ID: "a", Name: "Pad"}}, make(chan struct{})}
		began := time.Now()
		added(t, r, slow)
		if took := time.Since(began); took != 0 || r.Phase("a") != Starting {
			t.Errorf("Add took %v, and then it is %s", took, r.Phase("a"))
		}
		close(slow.gate)
		synctest.Wait()
		if r.Phase("a") != Running {
			t.Errorf("after the start it is %s", r.Phase("a"))
		}
		close(slow.insts[0].ended)
	})
}

func TestAddAtTheSameTimeAsEverythingElse(t *testing.T) {
	first := mod("first", 0)
	r, err := NewRegistry([]Module{first}, Settings{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var solos []*soloModule
	var wg sync.WaitGroup
	for _, id := range []ID{"a", "b", "c", "d"} {
		solo := &soloModule{}
		solo.info = Info{ID: id, Name: string(id)}
		solos = append(solos, solo)
		wg.Go(func() {
			if err := r.Add(solo); err != nil {
				t.Error(err)
			}
			if err := r.SetOn(id, false, time.Second); err != nil {
				t.Error(err)
			}
			if err := r.SetOn(id, true, time.Second); err != nil {
				t.Error(err)
			}
		})
	}
	for _, do := range []func(){
		func() { r.Start(context.Background(), host) },
		func() { r.Pause(time.Second); r.Resume() },
		func() { r.ReloadAll(); r.Modules(); r.Batteries(); r.Phase("c") },
		func() {
			if err := r.Reorder([]string{"d", "first"}); err != nil {
				t.Error(err)
			}
		},
	} {
		wg.Go(do)
	}
	wg.Wait()
	r.Resume()
	ids := strings.Fields(idsOf(r))
	slices.Sort(ids)
	if !slices.Equal(ids, []string{"a", "b", "c", "d", "first"}) {
		t.Errorf("modules %q", ids)
	}
	for _, s := range solos {
		if s.active.Load() != 1 || s.most.Load() != 1 {
			t.Errorf("%s: %d run, at most %d at once, want 1 and 1", s.info.ID, s.active.Load(), s.most.Load())
		}
	}
	if !r.Stop(5 * time.Second) {
		t.Error("not everything stopped")
	}
	for _, s := range solos {
		if s.active.Load() != 0 {
			t.Errorf("%s runs after the stop", s.info.ID)
		}
	}
}

type askingModule struct {
	fakeModule
	r *Registry
}

func (m *askingModule) Info() Info {
	if m.r != nil {
		m.r.Phase(m.info.ID)
	}
	return m.info
}

func TestAModuleMayAskTheRegistryWhenItSaysWhatItIs(t *testing.T) {
	r, err := NewRegistry([]Module{mod("b", 20)}, Settings{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	r.Start(context.Background(), host)
	done := make(chan struct{})
	go func() {
		defer close(done)
		m := &askingModule{r: r}
		m.info = Info{ID: "a", Name: "Pad", Order: 1}
		if err := r.Add(m); err != nil {
			t.Error(err)
		}
		if err := r.Add(mod("c", 5)); err != nil {
			t.Error(err)
		}
		if r.Name("a") != "Pad" || r.DeviceName("a").Name != "Pad" || idsOf(r) != "a c b" {
			t.Errorf("%q, %q, %s", r.Name("a"), r.DeviceName("a").Name, idsOf(r))
		}
		r.ReloadAll()
		if !r.Stop(StopWait) {
			t.Error("not stopped")
		}
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the registry waits for itself")
	}
}
