// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"fmt"
	"slices"

	"github.com/Bananenbaas/commander/screen/internal/battery"
	"github.com/Bananenbaas/commander/screen/internal/mouse"
)

type BatteryDevice struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func (s *Service) batteryDevices() []BatteryDevice {
	out := []BatteryDevice{}
	if s.d.BatteryDevices != nil {
		out = append(out, s.d.BatteryDevices()...)
	}
	if s.mouseOwner() != nil {
		e := s.mouseEntry(s.mouseNow())
		if e.Known && !slices.ContainsFunc(out, func(d BatteryDevice) bool { return d.ID == mouse.ID }) {
			out = append(out, BatteryDevice{ID: mouse.ID, Name: mouseProduct})
		}
	}
	for i := range out {
		out[i].Name = s.deviceName(out[i].ID, out[i].Name)
	}
	return out
}

func (s *Service) BatteryChanged() { s.queueState() }

func (s *Service) addBatteries(devices []deviceInfo) {
	if s.d.BatteryLevel == nil {
		return
	}
	for i, d := range devices {
		if !d.Connected {
			continue
		}
		if text := battery.LevelText(s.d.BatteryLevel(d.ID)); text != "" {
			devices[i].Battery = text
		}
	}
}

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
		chosen = ""
	}
	return chosen, devices, nil
}

func (s *Service) checkBatteryTray(id string) error {
	if id == "" {
		return nil
	}
	if s.d.SetBatteryTray == nil || !slices.ContainsFunc(s.batteryDevices(), func(d BatteryDevice) bool { return d.ID == id }) {
		return fmt.Errorf("unknown device %q", id)
	}
	return nil
}

func (s *Service) saveBatteryTray(id string) error {
	if s.d.SetBatteryTray == nil {
		return nil
	}
	return s.d.SetBatteryTray(id)
}
