// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"github.com/Bananenbaas/commander/screen/internal/appdata"
	"github.com/Bananenbaas/commander/screen/internal/module"
	"github.com/Bananenbaas/commander/screen/internal/modules/displaypad"
	"github.com/Bananenbaas/commander/screen/internal/modules/gigabyte"
	"github.com/Bananenbaas/commander/screen/internal/modules/kb7"
	"github.com/Bananenbaas/commander/screen/internal/modules/logitech"
)

// modules are the device modules built in: the only place that names
// them. Taking one out is deleting its line, its import and its folder
// under internal/modules/. The KB7's module is its switch alone: its loop
// and its window calls are still the core's (docs/design/device-modules.md).
var modules = []module.Module{kb7.Module{}, logitech.Module{}, displaypad.Module{}, gigabyte.Module{}}

// kb7On reports whether the KB7's module is switched on: the supervisor
// starts with the keyboard off when it is not.
func kb7On(reg *module.Registry) bool { return reg.On(kb7.ID) }

// kb7Naming is the KB7 as texts name it now, for the supervisor's texts
// and the tray's tooltip: asked each time, so a rename shows in the next
// one. A registry without the KB7's module gives the product's name.
func kb7Naming(reg *module.Registry) func() module.DeviceName {
	return func() module.DeviceName {
		if n := reg.DeviceName(kb7.ID); n.Name != "" {
			return n
		}
		return kb7ProductName()
	}
}

// kb7ProductName is the KB7 named by its product's name, as texts name it
// while no name lookup is given.
func kb7ProductName() module.DeviceName { return module.DeviceName{Name: kb7.Name} }

// newRegistry is the registry of the modules built in that pc can have, with
// the switches and names of settings.toml; when those cannot be read, every
// module is on and named by its product, and what is switched later is saved
// anew.
func newRegistry(pc module.PC, logf func(string, ...any)) (*module.Registry, error) {
	off, names, err := appdata.LoadDevices()
	if err != nil {
		logf("every device is switched on: %v", err)
	}
	return module.NewRegistry(module.For(modules, pc), module.Settings{Off: off, Names: names}, func(s module.Settings) error {
		if err := appdata.SaveDevices(s.Off, s.Names); err != nil {
			logf("the devices were not saved: %v", err)
			return err
		}
		return nil
	})
}
