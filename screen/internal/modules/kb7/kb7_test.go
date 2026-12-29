// SPDX-License-Identifier: GPL-2.0-or-later

package kb7

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/module"
	"github.com/Bananenbaas/commander/screen/internal/modules/logitech"
)

type fakeKeyboard struct {
	mu      sync.Mutex
	on, off int
	answer  chan struct{}
}

func (f *fakeKeyboard) SwitchOn() <-chan struct{} {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.on++
	return f.answer
}

func (f *fakeKeyboard) SwitchOff() <-chan struct{} {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.off++
	return f.answer
}

func (f *fakeKeyboard) counts() (on, off int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.on, f.off
}

func closed() chan struct{} {
	c := make(chan struct{})
	close(c)
	return c
}

func TestInfo(t *testing.T) {
	in := Module{}.Info()
	if in.ID != "kb7" || in.Name != "KB7" {
		t.Errorf("id %q, name %q", in.ID, in.Name)
	}
	if in.Lead != "Turtle Beach Command Series · touchscreen, per-key lighting, volume mixer" {
		t.Errorf("lead %q", in.Lead)
	}
	if first := (logitech.Module{}).Info().Order; in.Order >= first {
		t.Errorf("order %d, want it before the G703's %d", in.Order, first)
	}
	if len(in.Models) != 1 || in.Models[0].VID != device.VendorID || in.Models[0].PID != device.ProductID || in.Models[0].Kind != "keyboard" {
		t.Errorf("models %+v", in.Models)
	}
	if in.Vendor.Name != "Swarm II" || len(in.Vendor.Processes) == 0 {
		t.Errorf("vendor %+v", in.Vendor)
	}
}

func TestIdentify(t *testing.T) {
	list := []device.HIDCollection{{Vendor: 0x046D, Product: 0xC539}, {Vendor: device.VendorID, Product: device.ProductID}}
	if got := (Module{}).Identify(list); len(got) != 1 || got[0].Kind != "keyboard" {
		t.Errorf("with a KB7: %+v", got)
	}
	if got := (Module{}).Identify(list[:1]); len(got) != 0 {
		t.Errorf("without a KB7: %+v", got)
	}
}

func TestStartDoesNotWait(t *testing.T) {
	kb := &fakeKeyboard{answer: make(chan struct{})}
	done := make(chan module.Instance, 1)
	go func() {
		inst, err := Module{}.Start(context.Background(), module.Host{Keyboard: kb})
		if err != nil {
			t.Error(err)
		}
		done <- inst
	}()
	select {
	case inst := <-done:
		if inst == nil {
			t.Fatal("no instance")
		}
		inst.Reload()
	case <-time.After(2 * time.Second):
		t.Fatal("Start waits for the supervisor")
	}
	if on, off := kb.counts(); on != 1 || off != 0 {
		t.Fatalf("%d switches on and %d off, want 1 and 0", on, off)
	}
}

func TestStopWaitsForTheAnswer(t *testing.T) {
	kb := &fakeKeyboard{answer: make(chan struct{})}
	inst, err := Module{}.Start(context.Background(), module.Host{Keyboard: kb})
	if err != nil {
		t.Fatal(err)
	}
	stopped := make(chan bool, 1)
	go func() { stopped <- inst.Stop(5 * time.Second) }()
	select {
	case <-stopped:
		t.Fatal("Stop returned before the supervisor answered")
	case <-time.After(50 * time.Millisecond):
	}
	close(kb.answer)
	select {
	case ok := <-stopped:
		if !ok {
			t.Fatal("Stop says the keyboard was not let go")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Stop did not return after the answer")
	}
	if on, off := kb.counts(); on != 1 || off != 1 {
		t.Fatalf("%d switches on and %d off, want 1 and 1", on, off)
	}
}

func TestStopAfterTheSupervisorEnded(t *testing.T) {
	kb := &fakeKeyboard{answer: closed()}
	inst, err := Module{}.Start(context.Background(), module.Host{Keyboard: kb})
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if !inst.Stop(5 * time.Second) {
		t.Fatal("Stop says the keyboard was not let go")
	}
	if d := time.Since(start); d > time.Second {
		t.Fatalf("Stop took %v with a supervisor that has ended", d)
	}
}

func TestStopGivesUpWaiting(t *testing.T) {
	kb := &fakeKeyboard{answer: make(chan struct{})}
	inst, err := Module{}.Start(context.Background(), module.Host{Keyboard: kb})
	if err != nil {
		t.Fatal(err)
	}
	if inst.Stop(30 * time.Millisecond) {
		t.Fatal("Stop says the keyboard was let go, without an answer")
	}
	if _, off := kb.counts(); off != 1 {
		t.Fatalf("%d switches off, want 1", off)
	}
}

func TestStoppingAgainAsksNothingTwice(t *testing.T) {
	kb := &fakeKeyboard{answer: make(chan struct{})}
	inst, err := Module{}.Start(context.Background(), module.Host{Keyboard: kb})
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if inst.Stop(0) {
			t.Fatal("Stop says the keyboard was let go, without an answer")
		}
	}
	close(kb.answer)
	if !inst.Stop(time.Minute) {
		t.Fatal("Stop doesn't see the answer that came late")
	}
	if on, off := kb.counts(); on != 1 || off != 1 {
		t.Fatalf("%d switches on and %d off, want 1 and 1: a second one could undo a later switch on", on, off)
	}
}

func TestWithoutASupervisor(t *testing.T) {
	inst, err := Module{}.Start(context.Background(), module.Host{})
	if err != nil {
		t.Fatal(err)
	}
	if !inst.Stop(time.Second) {
		t.Fatal("Stop without a supervisor")
	}
}

func TestSwitchThroughTheRegistry(t *testing.T) {
	kb := &fakeKeyboard{answer: closed()}
	reg, err := module.NewRegistry([]module.Module{Module{}}, module.Settings{Off: []string{"kb7"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	reg.Start(context.Background(), func(module.Info) module.Host { return module.Host{Keyboard: kb} })
	if on, off := kb.counts(); on != 0 || off != 0 {
		t.Fatalf("a module that is off asked the supervisor: %d on, %d off", on, off)
	}
	if err := reg.SetOn(ID, true, time.Second); err != nil {
		t.Fatal(err)
	}
	if on, off := kb.counts(); on != 1 || off != 0 {
		t.Fatalf("after switching on: %d on, %d off", on, off)
	}
	if err := reg.SetOn(ID, false, time.Second); err != nil {
		t.Fatal(err)
	}
	if on, off := kb.counts(); on != 1 || off != 1 {
		t.Fatalf("after switching off: %d on, %d off", on, off)
	}
	if !reg.Stop(time.Second) {
		t.Fatal("the registry did not stop")
	}
	if _, off := kb.counts(); off != 1 {
		t.Fatalf("a module that is off was stopped again: %d off", off)
	}
}
