// SPDX-License-Identifier: GPL-2.0-or-later

// Package winsvc reads and switches the few Windows services Commander
// knows. Its table is the allow-list: a name that is not in it is refused
// before anything is asked of Windows, so no other service can ever be read
// or switched through this package.
//
// Reading a service's state needs no administrator rights. Switching one
// does: Commander starts itself elevated for that one change (see
// cmd/commander), and only when the user chose the button. Nothing here
// switches a service on its own.
package winsvc

import (
	"errors"
	"fmt"
	"slices"
)

// Service is one service Commander knows.
type Service struct {
	Name    string // the service's name in Windows
	Display string // its display name, as texts name it
	Device  string // the id of the device whose page shows it
	Help    string // the anchor of its section in docs/vendor-services.md, without "#"
}

// HelpPage is the page for users about the services of the table, as
// GitHub shows docs/vendor-services.md of the main branch.
const HelpPage = "https://github.com/Bananenbaas/commander/blob/main/docs/vendor-services.md"

// HelpURL is the address of the service's section on HelpPage.
func (s Service) HelpURL() string {
	return HelpPage + "#" + s.Help
}

// known is the table, one service per device at most.
//
// logi_lamparray_service comes with G HUB, starts with Windows and runs on
// while G HUB is closed; while it runs it can leave the lamps of the G703
// off (measured on 2026-12-04, see docs/design/g703-lighting.md).
//
// BaseCampService comes with Mountain Base Camp (its program is
// BaseCamp.Service.exe) and also talks to the DisplayPad, so buttons and
// pictures can fail while it runs (see docs/design/displaypad.md).
var known = []Service{
	{Name: "logi_lamparray_service", Display: "Logitech LampArray Service", Device: "g703", Help: "logitech-lamparray-service"},
	{Name: "BaseCampService", Display: "BaseCampService", Device: "displaypad", Help: "base-camp-service"},
}

// Known returns the table.
func Known() []Service {
	return slices.Clone(known)
}

// Lookup finds a service of the table by its exact name.
func Lookup(name string) (Service, bool) {
	for _, s := range known {
		if s.Name == name {
			return s, true
		}
	}
	return Service{}, false
}

// ForDevice finds the service of the table that belongs to a device.
func ForDevice(device string) (Service, bool) {
	for _, s := range known {
		if s.Device == device {
			return s, true
		}
	}
	return Service{}, false
}

// Start is how Windows starts a service.
type Start int

const (
	StartOther    Start = iota // not known, or a driver's start mode
	StartAuto                  // with Windows
	StartManual                // only when asked
	StartDisabled              // never
)

// State is a service as Windows reports it.
type State struct {
	Installed bool // false: Windows has no service of that name
	Running   bool // anything but stopped
	Start     Start
}

// SwitchedOff reports whether the service is as Commander's Off leaves it:
// installed, not running, and started only when asked.
func (s State) SwitchedOff() bool {
	return s.Installed && !s.Running && s.Start == StartManual
}

var (
	// ErrUnknown is a name that is not in the table.
	ErrUnknown = errors.New("winsvc: not a service Commander knows")
	// ErrUnsupported is a switch on a system without Windows services.
	ErrUnsupported = errors.New("winsvc: this system has no Windows services")
)

// Backend is what reads and switches a service: Windows itself (System),
// or a fake in tests.
type Backend interface {
	// State reads the service. A service Windows does not have is a State
	// that is not Installed, and no error.
	State(name string) (State, error)
	// Off stops the service and sets its start to manual.
	Off(name string) error
	// On sets the service's start to automatic and starts it.
	On(name string) error
}

// Control reads and switches the services of the table through a Backend.
// The zero value uses Windows.
type Control struct {
	Backend Backend // nil: System()
}

func (c Control) backend() Backend {
	if c.Backend != nil {
		return c.Backend
	}
	return System()
}

// check refuses a name that is not in the table.
func check(name string) error {
	if _, ok := Lookup(name); !ok {
		return fmt.Errorf("%w: %q", ErrUnknown, name)
	}
	return nil
}

// State reads a service of the table. It needs no administrator rights.
func (c Control) State(name string) (State, error) {
	if err := check(name); err != nil {
		return State{}, err
	}
	return c.backend().State(name)
}

// Off stops a service of the table and sets its start to manual, so it no
// longer starts with Windows. It needs administrator rights.
func (c Control) Off(name string) error {
	if err := check(name); err != nil {
		return err
	}
	return c.backend().Off(name)
}

// On sets the start of a service of the table to automatic and starts it.
// It needs administrator rights.
func (c Control) On(name string) error {
	if err := check(name); err != nil {
		return err
	}
	return c.backend().On(name)
}
