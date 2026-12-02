// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"errors"
	"slices"
	"sync"

	"github.com/Bananenbaas/commander/screen/internal/battery"
	"github.com/Bananenbaas/commander/screen/internal/control"
	"github.com/Bananenbaas/commander/screen/internal/icon"
	"github.com/Bananenbaas/commander/screen/internal/mouse"
	"github.com/Bananenbaas/commander/screen/internal/supervisor"
)

// batteryDevices are Commander's wireless devices with a battery: today
// the G703, read through its owner m.
func batteryDevices(m *mouse.Owner) []battery.Device {
	return []battery.Device{{ID: mouse.ID, Name: "G703", Read: mouseBattery(m.Battery)}}
}

// mouseBattery turns the mouse owner's battery read into a battery.Device
// read: G HUB running is a read skipped, a mouse not there one not
// connected.
func mouseBattery(read func() (mouse.Battery, error)) func() (battery.Level, error) {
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

// trayIcons is what batteryTray needs of the tray.
type trayIcons interface {
	SetTip(string)
	SetSecond(ico []byte, tip string)
}

// batteryTray keeps the tooltip of Commander's icon and the battery icon in
// step with the loop's state, the batteries read and the setting "Battery
// in the notification area". It may be used from any goroutine.
type batteryTray struct {
	mu     sync.Mutex
	tr     trayIcons // nil until attach
	st     supervisor.State
	levels []battery.State
	choice string // the device of the battery icon; "" is off
	// shown is what SetSecond was given last; valid while given.
	shown batteryShown
	given bool
	logf  func(string, ...any)
	draw  func(percent int, charging bool) ([]byte, error)
}

// batteryShown is the battery icon as shown: off, or a device's level.
type batteryShown struct {
	on    bool
	name  string
	level battery.Level
}

// newBatteryTray starts with every device's level not known and the loop
// at st.
func newBatteryTray(devices []battery.Device, choice string, st supervisor.State, logf func(string, ...any)) *batteryTray {
	b := &batteryTray{st: st, choice: choice, logf: logf, draw: func(percent int, charging bool) ([]byte, error) {
		return icon.BatteryICO(icon.BatterySizes, percent, charging)
	}}
	for _, d := range devices {
		b.levels = append(b.levels, battery.State{ID: d.ID, Name: d.Name, Level: battery.Unknown})
	}
	return b
}

// attach hands over the tray, once it is up, and shows what is known.
func (b *batteryTray) attach(tr trayIcons) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.tr = tr
	b.given = false
	b.push()
}

// setState takes the loop's new state.
func (b *batteryTray) setState(st supervisor.State) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.st = st
	if b.tr != nil {
		b.tr.SetTip(tipWith(b.st, battery.TipPart(b.levels)))
	}
}

// setLevels takes what the batteries' reader knows now.
func (b *batteryTray) setLevels(levels []battery.State) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.levels = slices.Clone(levels)
	b.push()
}

// setChoice takes the setting: a device's id, or "" for off.
func (b *batteryTray) setChoice(id string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.choice = id
	b.push()
}

// devices are the devices the setting offers besides Off: those whose
// battery was read since Commander started, and the one chosen.
func (b *batteryTray) devices() []control.BatteryDevice {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := []control.BatteryDevice{}
	for _, s := range b.levels {
		if s.Seen || s.ID == b.choice {
			out = append(out, control.BatteryDevice{ID: s.ID, Name: s.Name})
		}
	}
	return out
}

// push gives the tray the tooltip and, when it changed, the battery icon.
// b.mu is held.
func (b *batteryTray) push() {
	if b.tr == nil {
		return
	}
	b.tr.SetTip(tipWith(b.st, battery.TipPart(b.levels)))
	want := batteryIconFor(b.choice, b.levels)
	if b.given && want == b.shown {
		return
	}
	if !want.on {
		b.tr.SetSecond(nil, "")
		b.shown, b.given = want, true
		return
	}
	ico, err := b.draw(want.level.Percent, want.level.Charging)
	if err != nil {
		b.logf("cannot draw the battery icon: %v", err)
		return
	}
	b.tr.SetSecond(ico, battery.IconTip(want.name, want.level))
	b.shown, b.given = want, true
}

// batteryIconFor is what the battery icon shows for the setting choice:
// off for "" or an id that is not a device, else the device's level, not
// known until it is read.
func batteryIconFor(choice string, levels []battery.State) batteryShown {
	if choice == "" {
		return batteryShown{}
	}
	i := slices.IndexFunc(levels, func(s battery.State) bool { return s.ID == choice })
	if i < 0 {
		return batteryShown{}
	}
	return batteryShown{on: true, name: levels[i].Name, level: levels[i].Level}
}
