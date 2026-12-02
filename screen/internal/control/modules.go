// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"encoding/json"
	"errors"
	"fmt"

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

// switchFailedText answers a switch that could not be saved, with the
// device's product name: "Could not switch off the G703. The reason is in
// the log."
func switchFailedText(on bool, product string) string {
	verb := "off"
	if on {
		verb = "on"
	}
	return "Could not switch " + verb + " the " + product + ". The reason is in the log."
}

// setDevice switches a device module on or off, {id, on}: saved in the
// settings, then the module stops as quitting does or starts, and the
// window gets a state event. The answer lists the modules as they are then.
func (s *Service) setDevice(args json.RawMessage) (any, error) {
	var a struct {
		ID string `json:"id"`
		On *bool  `json:"on"`
	}
	if err := json.Unmarshal(args, &a); err != nil {
		return nil, fmt.Errorf("setDevice: bad arguments: %w", err)
	}
	if a.On == nil {
		return nil, errors.New("setDevice: bad arguments: on is needed")
	}
	if s.d.Modules == nil || !s.d.Modules.Known(module.ID(a.ID)) {
		return nil, fmt.Errorf("setDevice: unknown device %q", a.ID)
	}
	product := s.productOf(module.ID(a.ID))
	if err := s.d.Modules.SetOn(module.ID(a.ID), *a.On, module.StopWait); err != nil {
		s.logf("control: setDevice %s on=%v: %v", a.ID, *a.On, err)
		return map[string]any{"ok": false, "error": switchFailedText(*a.On, product), "modules": s.modules()}, nil
	}
	if *a.On {
		s.logf("%s switched on", product)
	} else {
		s.logf("%s switched off", product)
	}
	s.queueState()
	return map[string]any{"ok": true, "modules": s.modules()}, nil
}

// renameDevice gives the device of a module a name, {id, name}; "" or the
// product's name goes back to the product's name. The name is kept per PC
// with the switches and shows in the sidebar and on the device's page. The
// answer lists the modules as they are then.
func (s *Service) renameDevice(args json.RawMessage) (any, error) {
	var a struct {
		ID   string  `json:"id"`
		Name *string `json:"name"`
	}
	if err := json.Unmarshal(args, &a); err != nil {
		return nil, fmt.Errorf("renameDevice: bad arguments: %w", err)
	}
	if a.Name == nil {
		return nil, errors.New("renameDevice: bad arguments: name is needed")
	}
	if s.d.Modules == nil || !s.d.Modules.Known(module.ID(a.ID)) {
		return nil, fmt.Errorf("renameDevice: unknown device %q", a.ID)
	}
	if err := s.d.Modules.Rename(module.ID(a.ID), *a.Name); err != nil {
		s.logf("control: renameDevice %s: %v", a.ID, err)
		if errors.Is(err, module.ErrName) {
			return nil, fmt.Errorf("renameDevice: %w", err)
		}
		return nil, errors.New("renameDevice: the reason is in the log")
	}
	s.logf("%s named %q", s.productOf(module.ID(a.ID)), s.d.Modules.Name(module.ID(a.ID)))
	s.queueState()
	return map[string]any{"ok": true, "modules": s.modules()}, nil
}

// productOf is the product's name of module id.
func (s *Service) productOf(id module.ID) string {
	for _, in := range s.d.Modules.Modules() {
		if in.ID == id {
			return in.Name
		}
	}
	return string(id)
}

// queueState has the worker queue a state event for the window.
func (s *Service) queueState() {
	s.mu.Lock()
	if !s.closed {
		s.pending, s.hasPending = s.st, true
	}
	s.mu.Unlock()
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// SetModuleState takes what a device module reports for the window: the
// DisplayPad's displaypad.Status. Anything else is ignored.
func (s *Service) SetModuleState(id module.ID, state any) {
	if st, ok := state.(displaypad.Status); ok && id == devicePad {
		s.SetPad(st)
	}
}
