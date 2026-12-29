// SPDX-License-Identifier: GPL-2.0-or-later

package logitech

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/battery"
	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/hidpp"
	"github.com/Bananenbaas/commander/screen/internal/module"
	"github.com/Bananenbaas/commander/screen/internal/mouse"
	"github.com/Bananenbaas/commander/screen/internal/mouse/mousetest"
)

func testHost(t *testing.T) func(module.Info) module.Host {
	dir := t.TempDir()
	return func(module.Info) module.Host {
		return module.Host{
			Dir: dir, Version: "test", Logf: t.Logf,
			Running: func([]string) (map[string]bool, error) { return map[string]bool{}, nil },
		}
	}
}

func TestInfo(t *testing.T) {
	in := Module{}.Info()
	if in.ID != "g703" || in.Name != "G703" || in.Lead != "Logitech G703 LIGHTSPEED · wireless mouse" ||
		in.Order != 20 || in.Vendor.Name != "G HUB" || len(in.Models) != 2 {
		t.Fatalf("Info = %+v", in)
	}
	got := Module{}.Identify([]device.HIDCollection{{Vendor: hidpp.ReceiverVendor, Product: hidpp.ReceiverProduct}, {Vendor: 0x3282, Product: 0x0009}})
	if len(got) != 1 || got[0].Kind != "mouse" {
		t.Fatalf("Identify = %+v", got)
	}
	if got := (Module{}).Identify([]device.HIDCollection{{Vendor: 0x3282, Product: 0x0009}}); len(got) != 0 {
		t.Fatalf("Identify of another device = %+v", got)
	}
}

func TestBatteryRead(t *testing.T) {
	cases := []struct {
		b       mouse.Battery
		err     error
		want    battery.Level
		wantErr error
	}{
		{mouse.Battery{Percent: 95}, nil, battery.Level{Percent: 95}, nil},
		{mouse.Battery{Percent: 75, Charging: true}, nil, battery.Level{Percent: 75, Charging: true}, nil},
		{mouse.Battery{Percent: -1}, mouse.ErrGHub, battery.Unknown, battery.ErrSkipped},
		{mouse.Battery{Percent: -1}, fmt.Errorf("%w: off", mouse.ErrNotFound), battery.Unknown, battery.ErrNotConnected},
	}
	for _, c := range cases {
		got, err := batteryRead(func() (mouse.Battery, error) { return c.b, c.err })()
		if got != c.want || !errors.Is(err, c.wantErr) {
			t.Errorf("batteryRead(%+v, %v) = %+v, %v; want %+v, %v", c.b, c.err, got, err, c.want, c.wantErr)
		}
	}
	other := errors.New("no answer")
	if got, err := batteryRead(func() (mouse.Battery, error) { return mouse.Battery{Percent: 50}, other })(); got.Known() || !errors.Is(err, other) {
		t.Errorf("an error gave %+v, %v", got, err)
	}
}

func TestOffNeverOpens(t *testing.T) {
	fm := mousetest.Measured(t, "../../g703/testdata")
	var opens atomic.Int32
	m := Module{Open: func() (*hidpp.Device, error) {
		opens.Add(1)
		return fm.Device(), nil
	}}
	r, err := module.NewRegistry([]module.Module{m}, module.Settings{Off: []string{"g703"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	r.Start(context.Background(), testHost(t))
	r.ReloadAll()
	if r.Instance(ID) != nil || len(r.Batteries()) != 0 || opens.Load() != 0 {
		t.Fatalf("off: instance %v, batteries %v, %d opens", r.Instance(ID), r.Batteries(), opens.Load())
	}

	if err := r.SetOn(ID, true, time.Second); err != nil {
		t.Fatal(err)
	}
	r.ReloadAll()
	if opens.Load() != 0 {
		t.Fatalf("switching on opened the mouse %d times", opens.Load())
	}
	inst, ok := r.Instance(ID).(interface{ Mouse() *mouse.Owner })
	if !ok {
		t.Fatalf("the instance %T hands out no owner", r.Instance(ID))
	}
	owner := inst.Mouse()
	if !owner.Check() || opens.Load() != 1 {
		t.Fatalf("on: the mouse was not found, %d opens", opens.Load())
	}
	bats := r.Batteries()
	if len(bats) != 1 || bats[0].ID != "g703" || bats[0].Name != "G703" {
		t.Fatalf("batteries %+v", bats)
	}
	if l, err := bats[0].Read(); err != nil || !l.Known() {
		t.Fatalf("battery read: %+v, %v", l, err)
	}
	n := opens.Load()

	if err := r.SetOn(ID, false, time.Second); err != nil {
		t.Fatal(err)
	}
	if r.Instance(ID) != nil || len(r.Batteries()) != 0 {
		t.Fatal("switched off, the module still runs")
	}
	if owner.Check() {
		t.Error("the mouse.Owner of a module switched off found the mouse")
	}
	if l, err := bats[0].Read(); !errors.Is(err, battery.ErrNotConnected) || l.Known() {
		t.Errorf("battery read after the switch: %+v, %v", l, err)
	}
	if _, err := owner.Read(); err != nil {
		t.Errorf("a read after the switch: %v", err)
	}
	if opens.Load() != n {
		t.Fatalf("the mouse was opened %d times after its module was switched off", opens.Load()-n)
	}
	if !r.Stop(time.Second) {
		t.Fatal("Stop")
	}
}

func TestTheVerdictIsReported(t *testing.T) {
	fm := mousetest.Measured(t, "../../g703/testdata")
	fm.Description[1] = 5
	h := testHost(t)(module.Info{})
	var got []any
	h.Report = func(v any) { got = append(got, v) }
	i, err := Module{Open: func() (*hidpp.Device, error) { return fm.Device(), nil }}.Start(context.Background(), h)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := i.(module.Battery).BatteryDevice().Read(); !errors.Is(err, battery.ErrNotConnected) {
		t.Errorf("battery read: %v", err)
	}
	if len(got) != 1 || got[0] != (mouse.Verdict{Undecided: true}) {
		t.Errorf("reported %+v", got)
	}
}

func TestStopWaitsForWorkOnTheMouse(t *testing.T) {
	busy, gate, worked := make(chan struct{}), make(chan struct{}), make(chan struct{})
	m := Module{Open: func() (*hidpp.Device, error) {
		close(busy)
		<-gate
		return nil, hidpp.ErrNotFound
	}}
	inst, err := m.Start(context.Background(), testHost(t)(module.Info{}))
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		defer close(worked)
		inst.(interface{ Mouse() *mouse.Owner }).Mouse().Check()
	}()
	<-busy
	if inst.Stop(0) {
		t.Error("Stop says that it stopped while the mouse is still in use")
	}
	close(gate)
	<-worked
	for range 2 {
		if !inst.Stop(time.Minute) {
			t.Error("Stop again doesn't see that the work ended")
		}
	}
}
