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

type trayIcons interface {
	SetTip(string)
	SetSecond(ico []byte, tip string)
	SetMain(ico []byte)
}

type batteryTray struct {
	mu     sync.Mutex
	tr     trayIcons
	st     supervisor.State
	kb7    bool
	levels []battery.State
	choice string
	own    bool
	shown  batteryShown
	given  bool
	logf   func(string, ...any)
	name   func(id string) module.DeviceName
	draw   func(percent int, charging bool) ([]byte, error)
}

type batteryShown struct {
	on    bool
	own   bool
	name  string
	level battery.Level
}

func newBatteryTray(devices []battery.Device, choice string, own bool, st supervisor.State, name func(id string) module.DeviceName, logf func(string, ...any)) *batteryTray {
	b := &batteryTray{st: st, kb7: true, choice: choice, own: own, name: name, logf: logf, draw: func(percent int, charging bool) ([]byte, error) {
		return icon.BatteryICO(icon.BatterySizes, percent, charging)
	}}
	for _, d := range devices {
		b.levels = append(b.levels, battery.State{ID: d.ID, Name: d.Name, Level: battery.Unknown})
	}
	return b
}

func (b *batteryTray) attach(tr trayIcons) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.tr = tr
	b.given = false
	b.push()
}

func (b *batteryTray) setState(st supervisor.State, kb7 bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.st, b.kb7 = st, kb7
	if b.tr != nil {
		b.tr.SetTip(tipShown(b.st, b.kb7Name(), b.kb7, battery.TipPart(b.named())))
	}
}

func (b *batteryTray) setLevels(levels []battery.State) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.levels = slices.Clone(levels)
	b.push()
}

func (b *batteryTray) setChoice(id string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.choice = id
	b.push()
}

func (b *batteryTray) setOwn(own bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.own = own
	b.push()
}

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

func (b *batteryTray) kb7Name() module.DeviceName {
	if b.name != nil {
		if n := b.name(string(kb7.ID)); n.Name != "" {
			return n
		}
	}
	return kb7ProductName()
}

func (b *batteryTray) renamed() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.push()
}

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
		b.tr.SetSecond(nil, "")
		b.tr.SetMain(ico)
	}
	b.shown, b.given = want, true
}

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
