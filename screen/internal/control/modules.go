// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"github.com/Bananenbaas/commander/screen/internal/displaypad"
	"github.com/Bananenbaas/commander/screen/internal/module"
)

// The device modules of docs/design/device-modules.md, as the window sees
// them. Only the DisplayPad is a module so far; its window calls (its
// buttons, its settings, its game profile row) stay here until the button
// format they share with the KB7 moves with the KB7.

// moduleOn reports whether the device with id may be used: its module is
// on, or Commander has no modules (every device it has is on).
func (s *Service) moduleOn(id string) bool {
	return s.d.Modules == nil || s.d.Modules.On(module.ID(id))
}

// padOn reports whether Commander has a DisplayPad loop and its module is
// on. While it is off the DisplayPad is nowhere in the window: no sidebar
// entry, no game profile row, no button target, and its calls are refused.
func (s *Service) padOn() bool {
	return s.d.PadReload != nil && s.moduleOn(devicePad)
}

// deviceName is the name of the device with id: the one the player gave
// it, else product.
func (s *Service) deviceName(id, product string) string {
	if s.d.Modules != nil {
		if n := s.d.Modules.Name(module.ID(id)); n != "" {
			return n
		}
	}
	return product
}

// modules are the device modules built in, for the state; nil without
// Deps.Modules.
func (s *Service) modules() []moduleInfo {
	var out []moduleInfo
	for _, in := range s.d.Modules.Modules() {
		out = append(out, moduleInfo{
			ID: string(in.ID), Name: s.d.Modules.Name(in.ID), Product: in.Name, Lead: in.Lead,
			On: s.d.Modules.On(in.ID), Renamed: s.d.Modules.Renamed(in.ID),
			Buttons: in.ID == devicePad,
		})
	}
	return out
}

// SetModuleState takes what a device module reports for the window: the
// DisplayPad's displaypad.Status. Anything else is ignored.
func (s *Service) SetModuleState(id module.ID, state any) {
	if st, ok := state.(displaypad.Status); ok && id == devicePad {
		s.SetPad(st)
	}
}
