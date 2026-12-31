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
	"github.com/Bananenbaas/commander/screen/internal/unit"
)

func (s *Service) moduleOn(id string) bool {
	return s.d.Modules == nil || s.d.Modules.On(module.ID(id))
}

func (s *Service) padOn() bool {
	return s.d.PadReload != nil && s.moduleOn(devicePad)
}

func (s *Service) switchedOff(id string) bool {
	return s.d.Modules != nil && s.d.Modules.Known(module.ID(id)) && !s.d.Modules.On(module.ID(id))
}

const mouseProduct = "G703"

const (
	kb7Product = "KB7"
	padProduct = "DisplayPad"
)

var kb7ProductName = module.DeviceName{Name: kb7Product}

func (s *Service) kb7Naming() module.DeviceName {
	return s.deviceNaming(deviceKB7, kb7Product)
}

func (s *Service) mouseOwner() *mouse.Owner {
	if s.d.Modules != nil && s.d.Modules.Known(mouse.ID) {
		if m, ok := s.d.Modules.Instance(mouse.ID).(interface{ Mouse() *mouse.Owner }); ok {
			return m.Mouse()
		}
		return nil
	}
	return s.d.Mouse
}

type followDevice struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func (s *Service) followDevices() []followDevice {
	if !s.kb7Open() {
		return []followDevice{}
	}
	return []followDevice{{ID: gameswitch.LeadKB7, Name: s.deviceName(deviceKB7, kb7Product)}}
}

func (s *Service) followed(lead string) string {
	for _, d := range s.followDevices() {
		if d.ID == lead {
			return lead
		}
	}
	return gameswitch.LeadNone
}

func (s *Service) deviceName(id, product string) string {
	return s.deviceNaming(id, product).Name
}

func (s *Service) deviceNaming(id, product string) module.DeviceName {
	if n := s.d.Modules.DeviceName(module.ID(id)); n.Name != "" {
		return n
	}
	return module.DeviceName{Name: product}
}

func (s *Service) modules() []moduleInfo {
	var out []moduleInfo
	for _, in := range s.d.Modules.Modules() {
		lead := in.Lead
		if _, ok := s.d.Modules.Instance(in.ID).(everestInstance); ok && s.d.Modules.On(in.ID) {
			s.mu.Lock()
			lead = everestLead(lead, s.everest)
			s.mu.Unlock()
		}
		out = append(out, moduleInfo{
			ID: string(in.ID), Name: s.d.Modules.Name(in.ID), Product: in.Name, Lead: lead,
			On: s.d.Modules.On(in.ID), Renamed: s.d.Modules.Renamed(in.ID),
			Buttons: in.ID == devicePad,
		})
	}
	return out
}

const (
	settingsNotSavedText = "Commander can't save its settings."
	settingsNotReadText  = "Commander can't read its settings."
	reasonInLogText      = "The reason is in the log."
)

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

func switchFailedText(on bool, n module.DeviceName, err error) string {
	verb := "off"
	if on {
		verb = "on"
	}
	return "Could not turn " + verb + " " + n.InSentence() + ". " + settingsReason(err)
}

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
			s.mu.Lock()
			s.mouseConnected, s.mouseRefusal = false, device.Refusal{}
			s.mouseChecked = nil
			s.mouseSwitches++
			s.mu.Unlock()
		}
	}
	s.queueState()
	return map[string]any{"ok": true, "modules": s.modules()}, nil
}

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
		return nil, errors.New("renameDevice: " + settingsReason(err))
	}
	s.logf("%s named %q", s.productOf(module.ID(a.ID)), s.d.Modules.Name(module.ID(a.ID)))
	s.queueState()
	return map[string]any{"ok": true, "modules": s.modules()}, nil
}

func (s *Service) productOf(id module.ID) string {
	for _, in := range s.d.Modules.Modules() {
		if in.ID == id {
			return in.Name
		}
	}
	return string(id)
}

func (s *Service) ModulesChanged() {
	s.queueState()
	mo := s.mouseOwner()
	s.mu.Lock()
	changed := mo != nil && mo != s.mouseChecked
	s.mu.Unlock()
	if changed {
		s.checkMouse()
	}
}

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

func (s *Service) SetModuleState(id module.ID, state any) {
	switch st := state.(type) {
	case unit.Status:
		s.queueState()
	case module.EverestStatus:
		s.setEverest(id, st)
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
