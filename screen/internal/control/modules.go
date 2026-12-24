// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/Bananenbaas/commander/screen/internal/appdata"
	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/displaypad"
	"github.com/Bananenbaas/commander/screen/internal/gameswitch"
	"github.com/Bananenbaas/commander/screen/internal/gigabyte"
	"github.com/Bananenbaas/commander/screen/internal/module"
	"github.com/Bananenbaas/commander/screen/internal/mouse"
)

// The device modules of docs/design/device-modules.md, as the window sees
// them. The KB7, the G703 and the DisplayPad are modules. The KB7's window
// calls stay in this package behind one gate (kb7.go). The DisplayPad's
// window calls (its buttons, its settings, its game profile
// row) stay here until the button format they share with the KB7 moves
// with the KB7. The G703's window calls (mouse.go, mouselight.go) stay here
// too and work on the mouse.Owner its module hands out while it is on.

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

// switchedOff reports whether the device with id is a module that is
// switched off: its calls are refused then.
func (s *Service) switchedOff(id string) bool {
	return s.d.Modules != nil && s.d.Modules.Known(module.ID(id)) && !s.d.Modules.On(module.ID(id))
}

// mouseProduct is the G703's product name, which it has until the user
// renames it.
const mouseProduct = "G703"

// kb7Product and padProduct are the product names of the KB7 and the
// DisplayPad, which they have until the user renames them.
const (
	kb7Product = "KB7"
	padProduct = "DisplayPad"
)

// kb7ProductName is the KB7 as texts name it while the user did not rename
// it: "the KB7".
var kb7ProductName = module.DeviceName{Name: kb7Product}

// kb7Naming is the KB7 as texts name it now (module.DeviceName). It is read
// at the moment a text is made, so a rename shows in the next one.
func (s *Service) kb7Naming() module.DeviceName {
	return s.deviceNaming(deviceKB7, kb7Product)
}

// mouseOwner is Commander's G703: the mouse.Owner its module runs with while
// that is on, or Deps.Mouse in a Commander whose G703 is not a module. Nil:
// there is none, or its module is off; the G703 is then nowhere in the
// window, its calls answer that they are not available and nothing opens
// it.
func (s *Service) mouseOwner() *mouse.Owner {
	if s.d.Modules != nil && s.d.Modules.Known(mouse.ID) {
		if m, ok := s.d.Modules.Instance(mouse.ID).(interface{ Mouse() *mouse.Owner }); ok {
			return m.Mouse()
		}
		return nil
	}
	return s.d.Mouse
}

// followDevice is a device whose own profile changes can switch the game
// profile, as the setting "Follow the profile of" offers it.
type followDevice struct {
	ID   string `json:"id"`   // "kb7"
	Name string `json:"name"` // "KB7"
}

// followDevices are the devices the setting offers besides None: the KB7,
// the only device with profiles of its own to follow, while it is listed
// (kb7Listed). Switched off or never seen it is not offered, and the list
// is empty; a device module that can lead is added here once it is
// switched on.
func (s *Service) followDevices() []followDevice {
	if !s.kb7Open() {
		return []followDevice{}
	}
	return []followDevice{{ID: gameswitch.LeadKB7, Name: s.deviceName(deviceKB7, kb7Product)}}
}

// followed is the device the setting shows as followed: lead when it is
// offered, else none. What is saved is kept.
func (s *Service) followed(lead string) string {
	for _, d := range s.followDevices() {
		if d.ID == lead {
			return lead
		}
	}
	return gameswitch.LeadNone
}

// deviceName is the name of the device with id: the one the user gave
// it, else product.
func (s *Service) deviceName(id, product string) string {
	return s.deviceNaming(id, product).Name
}

// deviceNaming is the device with id as texts name it (module.DeviceName):
// the name the user gave it, else product, and whether it was given.
func (s *Service) deviceNaming(id, product string) module.DeviceName {
	if n := s.d.Modules.DeviceName(module.ID(id)); n.Name != "" {
		return n
	}
	return module.DeviceName{Name: product}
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

// The reasons a device's switch or name could not be saved, after the lead
// ("Could not switch off the G703.", "Could not save."): the settings file
// could not be saved, could not be read, or, for a cause Commander cannot
// name, the log has it.
const (
	settingsNotSavedText = "Commander can't save its settings."
	settingsNotReadText  = "Commander can't read its settings."
	reasonInLogText      = "The reason is in the log."
)

// settingsReason is the sentence that says why err kept the settings from
// being saved: an *appdata.SettingsError says whether the file could not be
// read or not be saved; any other error is in the log.
func settingsReason(err error) string {
	var se *appdata.SettingsError
	if !errors.As(err, &se) {
		return reasonInLogText
	}
	if se.Read {
		return settingsNotReadText
	}
	return settingsNotSavedText
}

// switchFailedText answers a switch that could not be saved because of
// err, with the device named as n: "Could not switch off the G703.
// Commander can't save its settings.", or "Could not switch off My mouse.
// ..." for a name the user gave (settingsReason).
func switchFailedText(on bool, n module.DeviceName, err error) string {
	verb := "off"
	if on {
		verb = "on"
	}
	return "Could not switch " + verb + " " + n.InSentence() + ". " + settingsReason(err)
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
	if a.ID == deviceKB7 && !*a.On && s.kb7Busy() {
		// Before anything is saved: the save on the keyboard is never cut
		// short, and the switch stays as it is.
		s.logf("%s not switched off: Commander is saving to it", product)
		return map[string]any{"ok": false, "error": kb7BusyText(s.kb7Naming()), "modules": s.modules()}, nil
	}
	if err := s.d.Modules.SetOn(module.ID(a.ID), *a.On, module.StopWait); err != nil {
		s.logf("control: setDevice %s on=%v: %v", a.ID, *a.On, err)
		return map[string]any{"ok": false, "error": switchFailedText(*a.On, s.deviceNaming(a.ID, product), err), "modules": s.modules()}, nil
	}
	if *a.On {
		s.logf("%s switched on", product)
	} else {
		s.logf("%s switched off", product)
		if a.ID == mouse.ID {
			// Switched on again, the G703 is not connected until a check
			// finds it.
			s.mu.Lock()
			s.mouseConnected, s.mouseRefusal = false, device.Refusal{}
			s.mu.Unlock()
		}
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
		// The window puts "Could not save." in front.
		return nil, errors.New("renameDevice: " + settingsReason(err))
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
// DisplayPad's displaypad.Status, the motherboard's gigabyte.Status and the
// G703's mouse.Verdict. Anything else is ignored.
func (s *Service) SetModuleState(id module.ID, state any) {
	switch st := state.(type) {
	case displaypad.Status:
		if id == devicePad {
			s.SetPad(st)
		}
	case gigabyte.Status:
		if id == deviceBoard {
			s.SetBoard(st)
		}
	case mouse.Verdict:
		if id == mouse.ID {
			s.checkMouseAgain()
		}
	}
}
