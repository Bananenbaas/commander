// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"slices"
	"sync"

	"github.com/Bananenbaas/commander/screen/internal/battery"
	"github.com/Bananenbaas/commander/screen/internal/control"
	"github.com/Bananenbaas/commander/screen/internal/icon"
	"github.com/Bananenbaas/commander/screen/internal/module"
	"github.com/Bananenbaas/commander/screen/internal/modules/kb7"
	"github.com/Bananenbaas/commander/screen/internal/supervisor"
)

// trayIcons is what batteryTray needs of the tray.
type trayIcons interface {
	SetTip(string)
	SetSecond(ico []byte, tip string)
	SetMain(ico []byte)
}

// batteryTray keeps the tooltip of Commander's icon and the battery icon in
// step with the loop's state, the batteries read and the setting "Battery
// in the notification area". It may be used from any goroutine.
type batteryTray struct {
	mu     sync.Mutex
	tr     trayIcons // nil until attach
	st     supervisor.State
	kb7    bool // the tooltip names the KB7's status (see tipShown)
	levels []battery.State
	choice string // the device of the battery icon; "" is off
	own    bool   // an icon of its own; else Commander's icon turns into it
	// shown is what the tray was given last; valid while given.
	shown batteryShown
	given bool
	logf  func(string, ...any)
	// name is a device's name as the user reads it now, asked each time a
	// text is made so that a rename shows without a restart. A battery icon
	// tooltip and the tooltip's part for the batteries are labels without an
	// article: the name stands as it is. nil keeps the name the battery
	// reader gave, as does an id the lookup does not know.
	name func(id string) module.DeviceName
	draw func(percent int, charging bool) ([]byte, error)
}

// batteryShown is the battery icon as shown: off, or a device's level, as
// an icon of its own or in place of Commander's.
type batteryShown struct {
	on    bool
	own   bool
	name  string
	level battery.Level
}

// newBatteryTray starts with every device's level not known and the loop
// at st, its status in the tooltip until setState says otherwise. own says
// that the battery has an icon of its own.
func newBatteryTray(devices []battery.Device, choice string, own bool, st supervisor.State, name func(id string) module.DeviceName, logf func(string, ...any)) *batteryTray {
	b := &batteryTray{st: st, kb7: true, choice: choice, own: own, name: name, logf: logf, draw: func(percent int, charging bool) ([]byte, error) {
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

// setState takes the loop's new state. kb7 says whether the tray shows the
// KB7: without it the tooltip is "Commander" and the batteries.
func (b *batteryTray) setState(st supervisor.State, kb7 bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.st, b.kb7 = st, kb7
	if b.tr != nil {
		b.tr.SetTip(tipShown(b.st, b.kb7Name(), b.kb7, battery.TipPart(b.named())))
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

// setOwn takes the setting "Show it as": an icon of its own, or Commander's
// icon.
func (b *batteryTray) setOwn(own bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.own = own
	b.push()
}

// level is what the reader knows of device id's battery; battery.Unknown
// for a device it does not read.
func (b *batteryTray) level(id string) battery.Level {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, s := range b.levels {
		if s.ID == id {
			return s.Level
		}
	}
	return battery.Unknown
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

// named is the levels with each device's name as the user reads it now.
// b.mu is held.
func (b *batteryTray) named() []battery.State {
	if b.name == nil {
		return b.levels
	}
	out := slices.Clone(b.levels)
	for i := range out {
		if n := b.name(out[i].ID).Bare(); n != "" {
			out[i].Name = n
		}
	}
	return out
}

// kb7Name is the KB7 as the user reads it now, for the tooltip's status:
// asked each time the tooltip is made. Without a lookup, or for a name it
// does not know, the product's name. b.mu is held.
func (b *batteryTray) kb7Name() module.DeviceName {
	if b.name != nil {
		if n := b.name(string(kb7.ID)); n.Name != "" {
			return n
		}
	}
	return kb7ProductName()
}

// renamed has the tooltips made again after a device was renamed: the
// status with the KB7's name, and the batteries' part.
func (b *batteryTray) renamed() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.push()
}

// push gives the tray the tooltip and, when it changed, the battery icon.
// b.mu is held.
func (b *batteryTray) push() {
	if b.tr == nil {
		return
	}
	levels := b.named()
	b.tr.SetTip(tipShown(b.st, b.kb7Name(), b.kb7, battery.TipPart(levels)))
	want := batteryIconFor(b.choice, b.own, levels)
	if b.given && want == b.shown {
		return
	}
	if !want.on {
		b.tr.SetSecond(nil, "")
		b.tr.SetMain(nil)
		b.shown, b.given = want, true
		return
	}
	ico, err := b.draw(want.level.Percent, want.level.Charging)
	if err != nil {
		b.logf("cannot draw the battery icon: %v", err)
		return
	}
	if want.own {
		b.tr.SetMain(nil)
		b.tr.SetSecond(ico, battery.IconTip(want.name, want.level))
	} else {
		// Commander's icon turns into the battery; its tooltip names the
		// level already.
		b.tr.SetSecond(nil, "")
		b.tr.SetMain(ico)
	}
	b.shown, b.given = want, true
}

// batteryIconFor is what the battery icon shows for the setting choice:
// off for "" or an id that is not a device, else the device's level, not
// known until it is read, as an icon of its own or not.
func batteryIconFor(choice string, own bool, levels []battery.State) batteryShown {
	if choice == "" {
		return batteryShown{}
	}
	i := slices.IndexFunc(levels, func(s battery.State) bool { return s.ID == choice })
	if i < 0 {
		return batteryShown{}
	}
	return batteryShown{on: true, own: own, name: levels[i].Name, level: levels[i].Level}
}
