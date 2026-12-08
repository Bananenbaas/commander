// SPDX-License-Identifier: GPL-2.0-or-later

// Package kb7 is the KB7's device module: the switch that takes the keyboard
// out of Commander and puts it back. It holds no keyboard code. The KB7's
// loop is still run by package supervisor and its window calls by package
// control; the module only passes its switch on to the supervisor, which
// stops using the keyboard while it is off (docs/design/device-modules.md,
// phase 3).
package kb7

import (
	"context"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/module"
	"github.com/Bananenbaas/commander/screen/internal/procs"
)

// ID is the module's id: its page, its settings key and its folder.
const ID module.ID = "kb7"

// Name is the product's type name.
const Name = "KB7"

// Lead is the KB7 page's lead line, shown under its switch too.
const Lead = "Turtle Beach Command Series · touchscreen, per-key lighting, volume mixer"

// Places is how many game profiles the KB7 holds: its five profiles.
const Places = 5

// Module is the KB7's module.
type Module struct{}

// Info describes the module. It is the first in the sidebar and in
// Settings.
func (Module) Info() module.Info {
	return module.Info{
		ID:     ID,
		Name:   Name,
		Lead:   Lead,
		Order:  10,
		Places: Places,
		Vendor: module.Vendor{Name: "Swarm II", Processes: procs.Swarm},
		Models: []module.Model{{VID: device.VendorID, PID: device.ProductID, Name: "Turtle Beach Command Series KB7", Kind: "keyboard"}},
	}
}

// Identify is the KB7 in the list Windows keeps.
func (m Module) Identify(list []device.HIDCollection) []module.Model {
	return module.Match(m.Info().Models, list)
}

// Start asks the supervisor to use the keyboard and returns at once, without
// waiting for it: at the start of Commander the supervisor does not serve
// yet, and it was made on already, so the request then changes nothing.
// After a switch off it is the reload that looks for the keyboard again.
// Nothing is opened or sent here.
func (Module) Start(_ context.Context, h module.Host) (module.Instance, error) {
	if h.Keyboard != nil {
		h.Keyboard.SwitchOn()
	}
	return &instance{keyboard: h.Keyboard}, nil
}

// instance is the KB7's module while it is on.
type instance struct {
	keyboard module.Switcher
}

// Reload does nothing: Commander asks the supervisor itself to read the
// configuration again.
func (*instance) Reload() {}

// Stop asks the supervisor to stop using the keyboard, as quitting does
// (held keys released, stored lighting sent, keyboard closed), and waits at
// most wait for it. A supervisor that has ended already answers at once, so
// quitting does not wait here. It says whether the keyboard was let go in
// time; a request that is still waiting its turn is carried out later.
func (i *instance) Stop(wait time.Duration) bool {
	if i.keyboard == nil {
		return true
	}
	done := i.keyboard.SwitchOff()
	t := time.NewTimer(wait)
	defer t.Stop()
	select {
	case <-done:
		return true
	case <-t.C:
		return false
	}
}
