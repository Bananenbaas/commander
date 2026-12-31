// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"github.com/Bananenbaas/commander/screen/internal/appdata"
	"github.com/Bananenbaas/commander/screen/internal/module"
	"github.com/Bananenbaas/commander/screen/internal/modules/displaypad"
	"github.com/Bananenbaas/commander/screen/internal/modules/everest"
	"github.com/Bananenbaas/commander/screen/internal/modules/gigabyte"
	"github.com/Bananenbaas/commander/screen/internal/modules/kb7"
	"github.com/Bananenbaas/commander/screen/internal/modules/logitech"
)

var modules = []module.Module{kb7.Module{}, logitech.Module{}, displaypad.Module{}, everest.Module{}, gigabyte.Module{}}

func kb7On(reg *module.Registry) bool { return reg.On(kb7.ID) }

func kb7Naming(reg *module.Registry) func() module.DeviceName {
	return func() module.DeviceName {
		if n := reg.DeviceName(kb7.ID); n.Name != "" {
			return n
		}
		return kb7ProductName()
	}
}

func kb7ProductName() module.DeviceName { return module.DeviceName{Name: kb7.Name} }

func newRegistry(builtIn []module.Module, pc module.PC, logf func(string, ...any)) (*module.Registry, error) {
	off, names, order, err := appdata.LoadDevices()
	if err != nil {
		logf("every device is switched on: %v", err)
	}
	return module.NewRegistry(module.For(builtIn, pc), module.Settings{Off: off, Names: names, Order: order}, func(s module.Settings) error {
		if err := appdata.SaveDevices(s.Off, s.Names, s.Order); err != nil {
			logf("the devices were not saved: %v", err)
			return err
		}
		return nil
	})
}
