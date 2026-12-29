// SPDX-License-Identifier: GPL-2.0-or-later

package logitech

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/battery"
	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/hidpp"
	"github.com/Bananenbaas/commander/screen/internal/module"
	"github.com/Bananenbaas/commander/screen/internal/mouse"
	"github.com/Bananenbaas/commander/screen/internal/panics"
	"github.com/Bananenbaas/commander/screen/internal/procs"
)

const ID module.ID = mouse.ID

const Name = "G703"

const Lead = "Logitech G703 LIGHTSPEED · wireless mouse"

type Module struct {
	Open func() (*hidpp.Device, error)
}

func (Module) Info() module.Info {
	return module.Info{
		ID:     ID,
		Name:   Name,
		Lead:   Lead,
		Order:  20,
		Vendor: module.Vendor{Name: "G HUB", Processes: procs.GHub},
		Models: []module.Model{
			{VID: hidpp.ReceiverVendor, PID: hidpp.WiredProduct, Name: "Logitech G703 LIGHTSPEED", Kind: "mouse"},
			{VID: hidpp.ReceiverVendor, PID: hidpp.ReceiverProduct, Name: "Logitech LIGHTSPEED receiver", Kind: "mouse"},
		},
	}
}

func (m Module) Identify(list []device.HIDCollection) []module.Model {
	return module.Match(m.Info().Models, list)
}

func (m Module) Start(_ context.Context, h module.Host) (module.Instance, error) {
	open := m.Open
	if open == nil {
		open = hidpp.Open
	}
	running := h.Running
	if running == nil {
		running = procs.Running
	}
	i := &instance{idle: make(chan struct{})}
	i.owner = &mouse.Owner{
		Dir: h.Dir, Version: h.Version, Running: running, Logf: h.Logf,
		Open: func() (*hidpp.Device, error) {
			if i.stopped.Load() {
				return nil, fmt.Errorf("%w: G703 support is switched off", hidpp.ErrNotFound)
			}
			return open()
		},
		OnBattery: func(b mouse.Battery) {
			if report := i.report.Load(); report != nil {
				(*report)(battery.Level{Percent: b.Percent, Charging: b.Charging})
			}
		},
		OnVerdict: func(v mouse.Verdict) {
			if h.Report != nil {
				h.Report(v)
			}
		},
	}
	return i, nil
}

type instance struct {
	owner   *mouse.Owner
	stopped atomic.Bool
	ask     sync.Once
	idle    chan struct{}
	report  atomic.Pointer[func(battery.Level)]
}

func (i *instance) Mouse() *mouse.Owner { return i.owner }

func (i *instance) Reload() {}

func (i *instance) Stop(wait time.Duration) bool {
	i.ask.Do(func() {
		i.stopped.Store(true)
		panics.Go(func() {
			i.owner.WaitIdle()
			close(i.idle)
		})
	})
	t := time.NewTimer(wait)
	defer t.Stop()
	select {
	case <-i.idle:
		return true
	case <-t.C:
		return false
	}
}

func (i *instance) BatteryDevice() battery.Device {
	return battery.Device{
		ID: mouse.ID, Name: Name, Read: batteryRead(i.owner.Battery),
		Listen: func(report func(battery.Level)) { i.report.Store(&report) },
	}
}

func batteryRead(read func() (mouse.Battery, error)) func() (battery.Level, error) {
	return func() (battery.Level, error) {
		b, err := read()
		switch {
		case errors.Is(err, mouse.ErrGHub):
			return battery.Unknown, battery.ErrSkipped
		case errors.Is(err, mouse.ErrNotFound):
			return battery.Unknown, battery.ErrNotConnected
		case err != nil:
			return battery.Unknown, err
		}
		return battery.Level{Percent: b.Percent, Charging: b.Charging}, nil
	}
}
