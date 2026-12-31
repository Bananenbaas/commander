// SPDX-License-Identifier: GPL-2.0-or-later

package module

import (
	"context"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/battery"
	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/gameswitch"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/run"
)

const StopWait = 5 * time.Second

type ID string

type Info struct {
	ID     ID
	Name   string
	Lead   string
	Order  int
	Places int
	Vendor Vendor
	Models []Model
}

type Vendor struct {
	Name      string
	Processes []string
}

type Model struct {
	VID, PID uint16
	Name     string
	Kind     string
	Usage    uint16
	Allowed  []string
}

type Module interface {
	Info() Info
	Identify(list []device.HIDCollection) []Model
	Start(ctx context.Context, h Host) (Instance, error)
}

type Host struct {
	Dir, Version string
	Logf         func(format string, args ...any)
	Running      func(names []string) (map[string]bool, error)
	NewSteps     func() *run.Steps
	Plugins      Plugins
	WatchLocks   func(ctx context.Context, on func(locked bool)) error
	Switch       *gameswitch.Switch
	Report       func(state any)
	Keyboard     Switcher
}

type Switcher interface {
	SwitchOff() <-chan struct{}
	SwitchOn() <-chan struct{}
}

type Plugins struct {
	Fill  func(layout.Button) layout.Button
	Press func(plugin, value, button string, down bool)
	View  func(shown []layout.PluginValue, perSecond int)
}

type Instance interface {
	Stop(wait time.Duration) bool
	Reload()
}

type Values interface {
	Values()
}

type Hidden interface {
	Hidden() bool
}

type Battery interface {
	BatteryDevice() battery.Device
}

func Match(table []Model, list []device.HIDCollection) []Model {
	var out []Model
	for _, m := range table {
		for _, c := range list {
			if c.Vendor == m.VID && c.Product == m.PID {
				out = append(out, m)
				break
			}
		}
	}
	return out
}
