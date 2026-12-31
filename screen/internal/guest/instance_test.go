// SPDX-License-Identifier: GPL-2.0-or-later

package guest

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/module"
)

type usedDevice struct {
	i    *Instance
	err  error
	told []State
}

func (b *bench) using(r *fakeRun, unit Unit, answer string) *usedDevice {
	b.Helper()
	d := &usedDevice{}
	done := make(chan struct{})
	go func() {
		defer close(done)
		d.i, d.err = b.p.Use(b.at(unit), func(s Status) { d.told = append(d.told, s.State) })
	}()
	got := r.hearsCall()
	if got.name != "use" || got.of.Unit != unit {
		b.Errorf("%+v", got)
	}
	if answer != "" {
		r.says(fmt.Sprintf(`{"id":%d,%s}`, got.id, answer))
	}
	<-done
	return d
}

func (r *fakeRun) answers(t *testing.T, name callName, text string) call {
	t.Helper()
	for {
		got := r.hearsCall()
		if got.name == "ping" {
			r.says(fmt.Sprintf(`{"id":%d,"result":{"units":1,"critical_ms":0}}`, got.id))
			continue
		}
		if got.name != name {
			t.Fatalf("%+v, want %s", got, name)
		}
		if text != "" {
			r.says(fmt.Sprintf(`{"id":%d,%s}`, got.id, text))
		}
		return got
	}
}

func stopping(i *Instance, wait time.Duration) <-chan bool {
	out := make(chan bool, 1)
	go func() { out <- i.Stop(wait) }()
	synctest.Wait()
	return out
}

func inUse(t *testing.T, f func(b *bench, r *fakeRun, d *usedDevice)) {
	t.Helper()
	onBench(t, func(b *bench) {
		b.p.Start()
		r := b.nextReady()
		r.says(foundLine("u4", "a"))
		synctest.Wait()
		d := b.using(r, "u4", done)
		if d.err != nil {
			t.Fatal(d.err)
		}
		r.says(statusLine("u4", 1, 2, StateReady))
		synctest.Wait()
		f(b, r, d)
		r.dies()
	})
}

func (d *usedDevice) was(t *testing.T, want ...State) {
	t.Helper()
	synctest.Wait()
	if fmt.Sprint(d.told) != fmt.Sprint(want) || d.i.Status().State != want[len(want)-1] {
		t.Errorf("told %v, now %s, want %v", d.told, d.i.Status().State, want)
	}
}

func TestADeviceIsTakenAndLetGo(t *testing.T) {
	inUse(t, func(b *bench, r *fakeRun, d *usedDevice) {
		r.says(pressLine("u4", 1, 3, 5, true))
		b.want("down", "u4 5 true")
		stopped := stopping(d.i, 5*time.Second)
		b.want("before the answer", "release u4")
		if got := r.answers(t, "release", done); got.of != (Use{"u4", 1}) {
			t.Errorf("%+v", got)
		}
		if !<-stopped || !d.i.Stop(0) {
			t.Error("not stopped")
		}
		d.was(t, StateOpening, StateReady, StateStopping, StateClosed)
		again := b.using(r, "u4", done)
		if again.err != nil || again.i.of != (Use{"u4", 2}) {
			t.Errorf("%+v", again)
		}
	})
}

func (b *bench) usingWith(r *fakeRun, unit Unit, report func(Status)) *Instance {
	b.Helper()
	used := make(chan *Instance, 1)
	go func() { i, _ := b.p.Use(b.at(unit), report); used <- i }()
	r.answers(b.T, "use", done)
	return <-used
}

func TestTheReportsOfADeviceKeepTheirOrderWhenItIsUsedAgain(t *testing.T) {
	onBench(t, func(b *bench) {
		b.p.Start()
		r := b.nextReady()
		r.says(foundLine("u4", "a"))
		synctest.Wait()
		var mu sync.Mutex
		var told []State
		var running atomic.Int32
		var slept atomic.Bool
		report := func(s Status) {
			if running.Add(1) > 1 {
				t.Errorf("%s comes while another report runs", s.State)
			}
			defer running.Add(-1)
			if s.State == StateClosed && slept.CompareAndSwap(false, true) {
				time.Sleep(time.Second)
			}
			mu.Lock()
			defer mu.Unlock()
			told = append(told, s.State)
		}
		first := b.usingWith(r, "u4", report)
		stopped := stopping(first, 5*time.Second)
		r.answers(t, "release", done)
		if !<-stopped {
			t.Error("not stopped")
		}
		second := b.usingWith(r, "u4", report)
		r.says(statusLine("u4", int(second.of.Gen), 2, StateReady))
		time.Sleep(3 * time.Second)
		synctest.Wait()
		if want := []State{StateOpening, StateStopping, StateClosed, StateOpening, StateReady}; !slices.Equal(told, want) {
			t.Errorf("told %v, want %v", told, want)
		}
		r.dies()
	})
}

func TestTheLastReportOfAUseIsNeverLeftOut(t *testing.T) {
	onBench(t, func(b *bench) {
		b.p.Start()
		r := b.nextReady()
		r.says(foundLine("u4", "a"))
		synctest.Wait()
		goOn := make(chan struct{})
		var told []State
		report := func(s Status) { <-goOn; told = append(told, s.State) }
		n := 1
		says := func(gen Count, state State) {
			for range maxUntold {
				n++
				r.says(statusLine("u4", int(gen), n, state))
			}
		}
		first := b.usingWith(r, "u4", report)
		says(first.of.Gen, StateReady)
		stopped := stopping(first, 5*time.Second)
		r.answers(t, "release", done)
		<-stopped
		second := b.usingWith(r, "u4", report)
		says(second.of.Gen, StateReady)
		says(second.of.Gen, StateHeld)
		synctest.Wait()
		close(goOn)
		synctest.Wait()
		if len(told) != maxUntold+1 || told[1] != StateClosed || told[2] != StateHeld && told[2] != StateReady || told[maxUntold] != StateHeld {
			t.Errorf("%d reports: %v", len(told), told)
		}
		r.dies()
	})
}
func TestADeviceThatIsStillInUseHasNotStopped(t *testing.T) {
	inUse(t, func(b *bench, r *fakeRun, d *usedDevice) {
		stopped := stopping(d.i, 5*time.Second)
		r.answers(t, "release", fail(CodeStopping))
		if <-stopped {
			t.Error("stopped, and the program says that it hasn't")
		}
		later := stopping(d.i, time.Hour)
		r.says(statusLine("u4", 1, 3, StateStillStopping))
		r.says(statusLine("u4", 1, 4, StateClosed))
		if !<-later {
			t.Error("closed, and not stopped")
		}
		d.was(t, StateOpening, StateReady, StateStopping, StateStillStopping, StateStillStopping, StateClosed)
	})
}

func TestAReleaseThatFindsNoRoomIsAskedAgain(t *testing.T) {
	inUse(t, func(b *bench, r *fakeRun, d *usedDevice) {
		stopped := stopping(d.i, 5*time.Second)
		r.answers(t, "release", fail(CodeBusy))
		r.answers(t, "release", done)
		if !<-stopped {
			t.Error("not stopped")
		}
	})
}

func TestADeviceIsUsedOnce(t *testing.T) {
	inUse(t, func(b *bench, r *fakeRun, d *usedDevice) {
		if i, err := b.p.Use(b.at("u4"), nil); i != nil || !errors.Is(err, ErrInUse) {
			t.Errorf("%v, %v", i, err)
		}
	})
}

func TestADeviceThatIsRefusedCanBeTriedAgain(t *testing.T) {
	onBench(t, func(b *bench) {
		b.p.Start()
		r := b.nextReady()
		r.says(foundLine("u4", "a"))
		synctest.Wait()
		if d := b.using(r, "u4", fail(CodeNotAllowed)); d.i != nil || codeIn(d.err) != CodeNotAllowed {
			t.Errorf("%+v", d)
		}
		if d := b.using(r, "u4", done); d.err != nil || d.i.of.Gen != 2 {
			t.Errorf("%+v", d)
		}
		r.dies()
	})
}

func TestADeviceWhoseUseIsNotAnsweredMayBeOpen(t *testing.T) {
	onBench(t, func(b *bench) {
		b.p.Start()
		r := b.nextReady()
		r.says(foundLine("u4", "a"))
		synctest.Wait()
		d := b.using(r, "u4", "")
		if d.err != nil || d.i == nil {
			t.Fatalf("%+v", d)
		}
		d.was(t, StateOpening, StateSilent)
		r.says(statusLine("u4", 1, 2, StateReady))
		d.was(t, StateOpening, StateSilent, StateReady)
		r.dies()
	})
}

func TestADeviceThatSaidSomethingIsNotSilentWithoutItsAnswer(t *testing.T) {
	onBench(t, func(b *bench) {
		b.p.Start()
		r := b.nextReady()
		r.says(foundLine("u4", "a"))
		synctest.Wait()
		time.AfterFunc(time.Second, func() { r.says(statusLine("u4", 1, 2, StateReady)) })
		b.using(r, "u4", "").was(t, StateOpening, StateReady)
		r.dies()
	})
}

func TestADeviceThatWasUnpluggedHasStopped(t *testing.T) {
	inUse(t, func(b *bench, r *fakeRun, d *usedDevice) {
		r.says(eventLine("gone", "u4", 0, 3, "{}"))
		d.was(t, StateOpening, StateReady, StateClosed)
		if !d.i.Stop(0) {
			t.Error("not stopped")
		}
	})
}

func TestADeviceWhoseProgramCrashedDoesNotAnswer(t *testing.T) {
	inUse(t, func(b *bench, r *fakeRun, d *usedDevice) {
		r.dies()
		d.was(t, StateOpening, StateReady, StateSilent)
		if !d.i.Stop(0) {
			t.Error("not stopped, and the program is gone")
		}
		if _, err := b.p.Use(b.at("u4"), nil); !errors.Is(err, errEnded) {
			t.Errorf("used without a program: %v", err)
		}
	})
}

func TestADeviceHasNotStoppedWhileItsProgramIsStillThere(t *testing.T) {
	inUse(t, func(b *bench, r *fakeRun, d *usedDevice) {
		r.sticks()
		r.hangsUp()
		time.Sleep(3 * time.Second)
		d.was(t, StateOpening, StateReady, StateStillStopping)
		if d.i.Stop(time.Minute) {
			t.Error("stopped while the program can still hold it")
		}
		r.comesLoose()
		if !d.i.Stop(time.Minute) {
			t.Error("not stopped after its end")
		}
	})
}

func TestAnOldUseNeverReachesTheNextProgram(t *testing.T) {
	inUse(t, func(b *bench, r *fakeRun, old *usedDevice) {
		r.dies()
		time.Sleep(time.Second)
		next := b.nextReady()
		next.says(foundLine("u4", "b"))
		synctest.Wait()
		d := b.using(next, "u4", done)
		next.says(statusLine("u4", int(d.i.of.Gen), 2, StateReady))
		next.says(pressLine("u4", int(d.i.of.Gen), 3, 5, true))
		synctest.Wait()
		b.take()
		if d.i.of == old.i.of {
			t.Errorf("both are %+v", d.i.of)
		}
		if !old.i.Stop(0) {
			t.Error("the old one has not stopped")
		}
		b.want("the old one stops")
		if got := next.hearsCall(); got.name != "ping" {
			t.Errorf("the next program got %+v", got)
		}
		next.dies()
	})
}

type oneDevice struct {
	use func() (module.Instance, error)
}

func (oneDevice) Info() module.Info                              { return module.Info{ID: "a", Name: "A"} }
func (oneDevice) Identify([]device.HIDCollection) []module.Model { return nil }
func (o oneDevice) Start(context.Context, module.Host) (module.Instance, error) {
	return o.use()
}

func TestTheRegistryKnowsWhatADeviceOfTheProgramDoes(t *testing.T) {
	onBench(t, func(b *bench) {
		b.p.Start()
		r := b.nextReady()
		r.says(foundLine("u4", "a"))
		synctest.Wait()
		reg, err := module.NewRegistry([]module.Module{oneDevice{func() (module.Instance, error) { return b.p.Use(b.at("u4"), nil) }}}, module.Settings{}, nil)
		if err != nil {
			t.Fatal(err)
		}
		phase := func(want module.Phase) {
			t.Helper()
			synctest.Wait()
			if got := reg.Phase("a"); got != want {
				t.Errorf("%s, want %s", got, want)
			}
		}
		go reg.Start(context.Background(), func(module.Info) module.Host { return module.Host{Logf: t.Logf} })
		phase(module.Starting)
		r.answers(t, "use", done)
		phase(module.Running)
		go reg.SetOn("a", false, 5*time.Second)
		phase(module.Stopping)
		r.answers(t, "release", "")
		time.Sleep(5 * time.Second)
		phase(module.StillStopping)
		r.says(statusLine("u4", 1, 2, StateClosed))
		time.Sleep(time.Second)
		phase(module.Stopped)
		r.dies()
	})
}
