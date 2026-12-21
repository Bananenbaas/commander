// SPDX-License-Identifier: GPL-2.0-or-later

package module

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/battery"
	"github.com/Bananenbaas/commander/screen/internal/device"
)

// fakeModule counts its starts; its instances count their stops, reloads
// and value signals.
type fakeModule struct {
	info    Info
	failing bool

	mu     sync.Mutex
	starts int
	insts  []*fakeInstance
}

func (f *fakeModule) Info() Info                                   { return f.info }
func (f *fakeModule) Identify(list []device.HIDCollection) []Model { return Match(f.info.Models, list) }

func (f *fakeModule) Start(ctx context.Context, h Host) (Instance, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.starts++
	if f.failing {
		return nil, errors.New("no")
	}
	i := &fakeInstance{}
	f.insts = append(f.insts, i)
	return i, nil
}

type fakeInstance struct {
	mu                      sync.Mutex
	stops, reloads, signals int
}

func (i *fakeInstance) Stop(time.Duration) bool { i.mu.Lock(); i.stops++; i.mu.Unlock(); return true }
func (i *fakeInstance) Reload()                 { i.mu.Lock(); i.reloads++; i.mu.Unlock() }
func (i *fakeInstance) Values()                 { i.mu.Lock(); i.signals++; i.mu.Unlock() }

func mod(id string, order int) *fakeModule {
	return &fakeModule{info: Info{ID: ID(id), Name: strings.ToUpper(id), Order: order}}
}

func host(Info) Host { return Host{Logf: func(string, ...any) {}} }

func TestNewRegistryChecks(t *testing.T) {
	for _, c := range []struct {
		mods []Module
		want string
	}{
		{[]Module{&fakeModule{info: Info{Name: "X"}}}, "without an id"},
		{[]Module{&fakeModule{info: Info{ID: "x"}}}, "has no name"},
		{[]Module{mod("x", 1), mod("x", 2)}, "listed twice"},
	} {
		if _, err := NewRegistry(c.mods, Settings{}, nil); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("NewRegistry: %v, want %q", err, c.want)
		}
	}
	r, err := NewRegistry([]Module{mod("c", 30), mod("a", 10), mod("b", 10)}, Settings{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var ids []ID
	for _, in := range r.Modules() {
		ids = append(ids, in.ID)
	}
	if !reflect.DeepEqual(ids, []ID{"a", "b", "c"}) {
		t.Errorf("order %v", ids)
	}
}

// TestOffIsNeverStarted: a module that is off is not started, one that is
// on is, and switching it starts and stops it after the setting is saved.
func TestOffIsNeverStarted(t *testing.T) {
	pad, other := mod("pad", 30), mod("other", 10)
	var saved []Settings
	r, err := NewRegistry([]Module{pad, other}, Settings{Off: []string{"pad", "gone"}}, func(s Settings) error {
		saved = append(saved, s)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if r.On("pad") || !r.On("other") || r.On("gone") {
		t.Fatalf("on: pad %v, other %v, gone %v", r.On("pad"), r.On("other"), r.On("gone"))
	}
	r.Start(context.Background(), host)
	if pad.starts != 0 || other.starts != 1 {
		t.Fatalf("starts: pad %d, other %d", pad.starts, other.starts)
	}
	r.ReloadAll()
	r.Values()
	if pad.starts != 0 || other.insts[0].reloads != 1 || other.insts[0].signals != 1 {
		t.Fatalf("after ReloadAll and Values: %+v", other.insts[0])
	}

	if err := r.SetOn("pad", true, time.Second); err != nil {
		t.Fatal(err)
	}
	if !r.On("pad") || pad.starts != 1 || !reflect.DeepEqual(saved[0].Off, []string{"gone"}) {
		t.Fatalf("switched on: on %v, starts %d, saved %+v", r.On("pad"), pad.starts, saved)
	}
	r.Reload("pad")
	if pad.insts[0].reloads != 1 {
		t.Fatalf("Reload did not reach the pad")
	}
	if err := r.SetOn("pad", false, time.Second); err != nil {
		t.Fatal(err)
	}
	if r.On("pad") || pad.insts[0].stops != 1 || !reflect.DeepEqual(saved[1].Off, []string{"gone", "pad"}) {
		t.Fatalf("switched off: on %v, stops %d, saved %+v", r.On("pad"), pad.insts[0].stops, saved)
	}
	r.Reload("pad")
	r.ReloadAll()
	if pad.insts[0].reloads != 1 {
		t.Fatalf("a module that is off was reloaded")
	}
	if err := r.SetOn("nope", true, time.Second); !errors.Is(err, ErrUnknown) {
		t.Fatalf("an unknown module: %v", err)
	}

	if !r.Stop(time.Second) || other.insts[0].stops != 1 {
		t.Fatalf("Stop: %+v", other.insts[0])
	}
	// After Stop a switch is saved, but nothing starts.
	if err := r.SetOn("pad", true, time.Second); err != nil || pad.starts != 1 || !r.On("pad") {
		t.Fatalf("on after Stop: %v, starts %d", err, pad.starts)
	}
}

func TestSwitchNotSavedChangesNothing(t *testing.T) {
	pad := mod("pad", 30)
	r, err := NewRegistry([]Module{pad}, Settings{}, func(Settings) error { return errors.New("disk full") })
	if err != nil {
		t.Fatal(err)
	}
	r.Start(context.Background(), host)
	if err := r.SetOn("pad", false, time.Second); err == nil {
		t.Fatal("a switch that was not saved answered nil")
	}
	if !r.On("pad") || pad.insts[0].stops != 0 {
		t.Fatalf("a switch that was not saved stopped the module")
	}
	if err := r.Rename("pad", "Left"); err == nil || r.Name("pad") != "PAD" {
		t.Fatalf("a name that was not saved: %v, %q", err, r.Name("pad"))
	}
}

func TestModuleThatDoesNotStart(t *testing.T) {
	bad := mod("bad", 1)
	bad.failing = true
	r, err := NewRegistry([]Module{bad}, Settings{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	r.Start(context.Background(), host)
	r.ReloadAll()
	if !r.On("bad") || bad.starts != 1 || !r.Stop(time.Second) {
		t.Fatalf("a module that did not start: on %v, starts %d", r.On("bad"), bad.starts)
	}
}

func TestRename(t *testing.T) {
	var saved Settings
	r, err := NewRegistry([]Module{mod("pad", 1)}, Settings{Names: map[string]string{"gone": "Old"}}, func(s Settings) error {
		saved = s
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if r.Name("pad") != "PAD" || r.Renamed("pad") || r.Name("gone") != "" {
		t.Fatalf("before: %q %v %q", r.Name("pad"), r.Renamed("pad"), r.Name("gone"))
	}
	if err := r.Rename("pad", "  Stream pad "); err != nil {
		t.Fatal(err)
	}
	if r.Name("pad") != "Stream pad" || !r.Renamed("pad") || !reflect.DeepEqual(saved.Names, map[string]string{"gone": "Old", "pad": "Stream pad"}) {
		t.Fatalf("renamed: %q, saved %+v", r.Name("pad"), saved)
	}
	for _, bad := range []string{strings.Repeat("x", MaxName+1), "a\nb", "tab\there"} {
		if err := r.Rename("pad", bad); !errors.Is(err, ErrName) {
			t.Errorf("Rename(%q) was taken", bad)
		}
	}
	if r.Name("pad") != "Stream pad" {
		t.Fatalf("a refused name changed it: %q", r.Name("pad"))
	}
	if err := r.Rename("pad", strings.Repeat("é", MaxName)); err != nil {
		t.Errorf("%d characters: %v", MaxName, err)
	}
	// The product's name, or none, goes back to it.
	for _, back := range []string{"PAD", ""} {
		if err := r.Rename("pad", "X"); err != nil {
			t.Fatal(err)
		}
		if err := r.Rename("pad", back); err != nil || r.Renamed("pad") || r.Name("pad") != "PAD" {
			t.Fatalf("Rename(%q): %v, %q", back, err, r.Name("pad"))
		}
	}
	if !reflect.DeepEqual(saved.Names, map[string]string{"gone": "Old"}) {
		t.Fatalf("saved %+v", saved)
	}
	if err := r.Rename("gone", "x"); !errors.Is(err, ErrUnknown) {
		t.Fatalf("renaming a module not built in: %v", err)
	}
}

func TestMatch(t *testing.T) {
	table := []Model{{VID: 1, PID: 2, Name: "A"}, {VID: 1, PID: 3, Name: "B"}}
	got := Match(table, []device.HIDCollection{{Vendor: 1, Product: 3}, {Vendor: 1, Product: 3}, {Vendor: 2, Product: 2}})
	if len(got) != 1 || got[0].Name != "B" {
		t.Fatalf("Match = %+v", got)
	}
}

// batteryInstance is an instance whose device has a battery.
type batteryInstance struct {
	fakeInstance
	id string
}

func (b *batteryInstance) BatteryDevice() battery.Device {
	return battery.Device{ID: b.id, Name: strings.ToUpper(b.id)}
}

// batteryModule starts batteryInstances.
type batteryModule struct{ fakeModule }

func (b *batteryModule) Start(context.Context, Host) (Instance, error) {
	return &batteryInstance{id: string(b.info.ID)}, nil
}

// TestInstanceBatteriesAndOnSwitch: the instance and the batteries are
// those of the modules that run now, in their Order, and OnSwitch is told
// after each switch, once the module has stopped or started.
func TestInstanceBatteriesAndOnSwitch(t *testing.T) {
	a, b, c := &batteryModule{*mod("a", 20)}, &batteryModule{*mod("b", 10)}, mod("c", 30)
	r, err := NewRegistry([]Module{a, b, c}, Settings{Off: []string{"a"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if r.Instance("b") != nil || len(r.Batteries()) != 0 {
		t.Fatal("an instance before Start")
	}
	r.Start(context.Background(), host)
	ids := func() string {
		var out []string
		for _, d := range r.Batteries() {
			out = append(out, d.ID)
		}
		return strings.Join(out, ",")
	}
	if r.Instance("a") != nil || r.Instance("b") == nil || r.Instance("c") == nil || r.Instance("nope") != nil || ids() != "b" {
		t.Fatalf("after Start: batteries %q", ids())
	}
	var seen []string
	r.OnSwitch(func() { seen = append(seen, ids()) })
	if err := r.SetOn("a", true, time.Second); err != nil {
		t.Fatal(err)
	}
	if err := r.SetOn("b", false, time.Second); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(seen, []string{"b,a", "a"}) {
		t.Fatalf("OnSwitch saw %q", seen)
	}
	r.Stop(time.Second)
	if r.Instance("a") != nil || ids() != "" {
		t.Fatal("an instance after Stop")
	}
}

func TestPauseAndResume(t *testing.T) {
	pad, other := mod("pad", 30), mod("other", 10)
	r, err := NewRegistry([]Module{pad, other}, Settings{Off: []string{"pad"}}, func(Settings) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	switched := 0
	r.OnSwitch(func() { switched++ })
	r.Start(context.Background(), host)
	if !r.Pause(time.Second) || other.insts[0].stops != 1 || r.Instance("other") != nil {
		t.Fatalf("Pause: %+v", other.insts[0])
	}
	if err := r.SetOn("pad", true, time.Second); err != nil || pad.starts != 0 {
		t.Fatalf("a switch while paused: %v, starts %d", err, pad.starts)
	}
	r.Resume()
	if other.starts != 2 || pad.starts != 1 {
		t.Fatalf("Resume: starts other %d, pad %d", other.starts, pad.starts)
	}
	if switched != 3 {
		t.Errorf("OnSwitch called %d times, want 3", switched)
	}
	r.Stop(time.Second)
	r.Resume()
	if other.starts != 2 {
		t.Fatalf("Resume after Stop started a module")
	}
}
