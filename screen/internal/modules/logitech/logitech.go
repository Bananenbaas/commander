// SPDX-License-Identifier: GPL-2.0-or-later

// Package logitech is the device module of the Logitech G703 (the HID++
// family): it makes the mouse's owner of package internal/mouse and hands
// it to Commander while the module is on. The protocol and the list of
// requests the mouse may get stay in internal/hidpp, the memory layout in
// internal/g703 and every read and write in internal/mouse.
package logitech

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/battery"
	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/hidpp"
	"github.com/Bananenbaas/commander/screen/internal/module"
	"github.com/Bananenbaas/commander/screen/internal/mouse"
	"github.com/Bananenbaas/commander/screen/internal/procs"
)

// ID is the module's id: its page, its settings key and its folder.
const ID module.ID = mouse.ID

// Name is the product's type name.
const Name = "G703"

// Lead is the line under the module's switch in Settings.
const Lead = "Logitech G703 LIGHTSPEED · wireless mouse"

// Module is the G703's module. The zero value opens the real mouse.
type Module struct {
	// Open opens the mouse; nil: hidpp.Open.
	Open func() (*hidpp.Device, error)
}

// Info describes the module.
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

// Identify is the G703, or a receiver it may be behind, in the list Windows
// keeps.
func (m Module) Identify(list []device.HIDCollection) []module.Model {
	return module.Match(m.Info().Models, list)
}

// Start makes the mouse's owner and returns at once: the G703 has no loop,
// it is opened for a call or a read of its battery and closed after. Nothing
// is opened or sent here.
func (m Module) Start(_ context.Context, h module.Host) (module.Instance, error) {
	open := m.Open
	if open == nil {
		open = hidpp.Open
	}
	running := h.Running
	if running == nil {
		running = procs.Running
	}
	i := &instance{}
	i.owner = &mouse.Owner{
		Dir: h.Dir, Version: h.Version, Running: running, Logf: h.Logf,
		// Once the module is switched off, work that still holds its owner
		// finds no mouse: nothing is opened any more.
		Open: func() (*hidpp.Device, error) {
			if i.stopped.Load() {
				return nil, fmt.Errorf("%w: G703 support is switched off", hidpp.ErrNotFound)
			}
			return open()
		},
		// A level the window's read gave goes to whoever listens for it.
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

// instance is the G703's owner while the module is on.
type instance struct {
	owner   *mouse.Owner
	stopped atomic.Bool
	// report is where the levels go that a read for the window gave; nil
	// until the batteries' reader listens.
	report atomic.Pointer[func(battery.Level)]
}

// Mouse is the one owner of the G703, which the window's calls in package
// control share with the reads of its battery, so they never overlap.
func (i *instance) Mouse() *mouse.Owner { return i.owner }

// Reload does nothing: the mouse's files are read when a call needs them.
func (i *instance) Reload() {}

// Stop ends the module's use of the mouse: from now on its owner opens
// nothing. Work on the mouse that runs already ends by itself and closes
// the mouse; a write is never cut short.
func (i *instance) Stop(time.Duration) bool {
	i.stopped.Store(true)
	return true
}

// BatteryDevice is the G703 for the reads of its battery. Its Name is the
// product's, as the log names it; what the user reads (the tooltips, the
// choice in Settings) takes the name the user gave in its place.
func (i *instance) BatteryDevice() battery.Device {
	return battery.Device{
		ID: mouse.ID, Name: Name, Read: batteryRead(i.owner.Battery),
		Listen: func(report func(battery.Level)) { i.report.Store(&report) },
	}
}

// batteryRead turns the mouse owner's battery read into a battery.Device
// read: G HUB running is a read skipped, a mouse not there one not
// connected.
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
