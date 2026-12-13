// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"fmt"
	"slices"

	"github.com/Bananenbaas/commander/screen/internal/mouse"
)

// BatteryDevice is a wireless device with a battery, as the setting
// "Battery in the notification area" offers it.
type BatteryDevice struct {
	ID   string `json:"id"`   // "g703"
	Name string `json:"name"` // "G703", or the name the user gave it
}

// batteryDevices are the devices the setting offers besides Off: those
// Commander supplies (the ones whose battery was read, and the one chosen)
// and the G703 once the window knows it. Each has its name as the sidebar
// shows it: the one the user gave, else the name it came with, which is the
// product's. Never nil.
func (s *Service) batteryDevices() []BatteryDevice {
	out := []BatteryDevice{}
	if s.d.BatteryDevices != nil {
		out = append(out, s.d.BatteryDevices()...)
	}
	if s.mouseOwner() != nil {
		s.mu.Lock()
		e := s.mouseEntry()
		s.mu.Unlock()
		if e.Known && !slices.ContainsFunc(out, func(d BatteryDevice) bool { return d.ID == mouse.ID }) {
			out = append(out, BatteryDevice{ID: mouse.ID, Name: mouseProduct})
		}
	}
	for i := range out {
		out[i].Name = s.deviceName(out[i].ID, out[i].Name)
	}
	return out
}

// batterySetting reads the setting and what it offers. The device chosen
// is "" for Off, and also when the setting is not available.
func (s *Service) batterySetting() (chosen string, devices []BatteryDevice, err error) {
	devices = []BatteryDevice{}
	if s.d.BatteryTray == nil {
		return "", devices, nil
	}
	chosen, err = s.d.BatteryTray()
	if err != nil {
		return "", nil, err
	}
	devices = s.batteryDevices()
	if !slices.ContainsFunc(devices, func(d BatteryDevice) bool { return d.ID == chosen }) {
		// The device chosen is not offered, as while its module is switched
		// off: that counts as Off. What is saved is kept.
		chosen = ""
	}
	return chosen, devices, nil
}

// checkBatteryTray says whether id may be saved: "" (Off) or one of the
// devices offered. Without the setting, Off is all there is.
func (s *Service) checkBatteryTray(id string) error {
	if id == "" {
		return nil
	}
	if s.d.SetBatteryTray == nil || !slices.ContainsFunc(s.batteryDevices(), func(d BatteryDevice) bool { return d.ID == id }) {
		return fmt.Errorf("unknown device %q", id)
	}
	return nil
}

// saveBatteryTray saves the setting, which checkBatteryTray took.
func (s *Service) saveBatteryTray(id string) error {
	if s.d.SetBatteryTray == nil {
		return nil
	}
	return s.d.SetBatteryTray(id)
}
