// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"errors"
	"testing"

	"golang.org/x/sys/windows/registry"

	"github.com/Bananenbaas/commander/screen/internal/devicetest"
)

func TestLightingSettings(t *testing.T) {
	const (
		all    = `Software\Microsoft\Lighting`
		device = `Software\Microsoft\Lighting\Devices\hid#vid_048d&pid_5711&mi_00#9&1&0&0000#{4d1e55b2-f16f-11cf-88cb-001111000030}`
		path   = `\\?\hid#vid_048d&pid_5711&mi_00#9&1&0&0000#{4d1e55b2-f16f-11cf-88cb-001111000030}`
	)
	noAccess := errors.New("no access")
	for name, tt := range map[string]struct {
		values map[string]uint64
		fail   string
		want   devicetest.WindowsLighting
		err    error
	}{
		"nothing":     {},
		"on":          {values: map[string]uint64{all: 1}, want: devicetest.WindowsLighting{All: devicetest.TurnedOn}},
		"off for all": {values: map[string]uint64{all: 0, device: 1}, want: devicetest.WindowsLighting{All: devicetest.TurnedOff, This: devicetest.TurnedOn}},
		"off for one": {values: map[string]uint64{all: 1, device: 0}, want: devicetest.WindowsLighting{All: devicetest.TurnedOn, This: devicetest.TurnedOff}},
		"no access":   {fail: all, err: noAccess},
		"no access 2": {values: map[string]uint64{all: 0}, fail: device, err: noAccess},
	} {
		got, err := lightingSettings(path, func(key, name string) (uint64, error) {
			if name != "AmbientLightingEnabled" {
				t.Errorf("asked for %q", name)
			}
			if key == tt.fail {
				return 0, noAccess
			}
			if v, ok := tt.values[key]; ok {
				return v, nil
			}
			return 0, registry.ErrNotExist
		})
		if !errors.Is(err, tt.err) || err == nil && got != tt.want {
			t.Errorf("%s: %+v, %v", name, got, err)
		}
	}
}

func TestADeviceWindowsNeverSawHasNoSetting(t *testing.T) {
	w, err := windowsLighting(`\\?\hid#nothing`)
	if err != nil || w.This != devicetest.NotSet {
		t.Errorf("%+v, %v", w, err)
	}
}
