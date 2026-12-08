// SPDX-License-Identifier: GPL-2.0-or-later

// Package module is what a device module is to Commander's core: one
// interface per protocol family, the registry of the modules built in, and
// which of them are switched on and how the user named their devices.
// It holds no device code. Design in docs/design/device-modules.md.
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

// StopWait is the longest wait for each part of a module when it stops:
// its loop, then its step runner.
const StopWait = 5 * time.Second

// ID names a module for good: in settings.toml, as the window's page id,
// in its calls and as its folder ("kb7", "g703", "displaypad").
type ID string

// Info describes a module without touching a device; it is there while the
// module is off.
type Info struct {
	ID ID
	// Name is the product's type name: the switch's label in Settings and
	// the device's name until the user renames it ("DisplayPad").
	Name string
	// Lead is the device page's lead line, shown under the switch.
	Lead string
	// Order is the module's place in the sidebar and in Settings.
	Order int
	// Places is how many game profiles the device holds, each on a place
	// of its own (the KB7: 5); 0 for a device that keeps no profiles
	// itself (the DisplayPad). A game profile's page has a row for each
	// device with places, docs/design/one-profile.md.
	Places int
	// Vendor is the software that has the device while it runs.
	Vendor Vendor
	// Models is the model table.
	Models []Model
}

// Vendor is the maker's software that drives the device itself.
type Vendor struct {
	Name      string   // "Base Camp"
	Processes []string // procs.BaseCamp
}

// Model is one row of a module's model table.
type Model struct {
	VID, PID uint16
	Name     string // "Mountain DisplayPad"
	Kind     string // "keyboard", "mouse", "keypad", "lighting"
	// Usage is the HID collection to open; 0: the module's choice.
	Usage uint16
	// Allowed names reads and writes from the module's code list; a row
	// never widens what the code allows.
	Allowed []string
}

// Module is one protocol family.
type Module interface {
	Info() Info
	// Identify is this module's devices in the list Windows keeps
	// (device.ListHID); nothing is sent.
	Identify(list []device.HIDCollection) []Model
	// Start begins the module's work and returns at once: a loop, or
	// nothing until a call. It is never called while the module is off.
	Start(ctx context.Context, h Host) (Instance, error)
}

// Host is what the core gives a module; never another module.
type Host struct {
	Dir, Version string
	// Logf reports what happens; never nil.
	Logf func(format string, args ...any)
	// Running reports which of the named programs run; nil: procs.Running.
	Running func(names []string) (map[string]bool, error)
	// NewSteps starts a step runner of the module's own, for its buttons.
	NewSteps func() *run.Steps
	// Plugins are the plugin values a module may draw and tell of presses.
	Plugins Plugins
	// WatchLocks has on told when Windows locks (true) and unlocks
	// (false), until ctx ends.
	WatchLocks func(ctx context.Context, on func(locked bool)) error
	// Switch is the game profile switched to by hand, which every loop
	// shares.
	Switch *gameswitch.Switch
	// Report hands the core the module's newest state for the window. It
	// must not block.
	Report func(state any)
	// Keyboard is the switch of the KB7's loop, which the core still runs
	// itself (package supervisor): the KB7's module passes its own switch on
	// to it. No other module uses it. Nil: there is no such loop.
	Keyboard Switcher
}

// Switcher switches a loop that the core runs off and on. Each call returns
// at once with a channel that is closed once the loop came to the request,
// and also when the loop has ended, or ends, without doing so.
type Switcher interface {
	SwitchOff() <-chan struct{}
	SwitchOn() <-chan struct{}
}

// Plugins are what a module may use of the plugins.
type Plugins struct {
	// Fill is a button as it is drawn now, with its plugin value in it.
	Fill func(layout.Button) layout.Button
	// Press tells a plugin that a button showing its value was pressed or
	// released.
	Press func(plugin, value, button string, down bool)
}

// Instance is a module that is on and started.
type Instance interface {
	// Stop ends the work as quitting does: keys let go, device closed.
	// It waits at most wait for each part and says whether all ended.
	Stop(wait time.Duration) bool
	// Reload has the module read the configuration folder again; it never
	// blocks.
	Reload()
}

// Values is an Instance that draws plugin values: it draws again the ones
// that changed. It never blocks.
type Values interface {
	Values()
}

// Battery is an Instance whose device has a battery. Commander reads it
// every few minutes while the module is on, for the tooltip of its icon and
// the setting "Battery in the notification area".
type Battery interface {
	// BatteryDevice is the device with its read, which only reads.
	BatteryDevice() battery.Device
}

// Match is the models of table whose vendor and product ids are in list.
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
