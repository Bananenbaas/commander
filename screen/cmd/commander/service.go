// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"errors"
	"slices"

	"github.com/Bananenbaas/commander/screen/internal/winsvc"
)

// Commander runs without administrator rights. To switch a Windows service
// it starts its own program file once more with administrator rights, which
// shows Windows' permission prompt, as
//
//	commander.exe --service off <name>
//	commander.exe --service on <name>
//
// That run makes the one change and ends: it reads no settings, opens no
// device, writes no log and shows nothing. The name must be in the table of
// internal/winsvc, so the run cannot be used to switch any other service,
// whoever starts it.

// serviceFlag starts the arguments of the elevated run.
const serviceFlag = "--service"

// The exit codes of the elevated run.
const (
	serviceDone    = 0 // the change was made
	serviceFailed  = 1 // Windows refused or the service did not follow; see winsvc for what is undone
	serviceBadArgs = 2 // the arguments were not usable; nothing was asked of Windows
)

// errBadService means the arguments with --service are not exactly the
// flag, off or on, and a name of the table.
var errBadService = errors.New("unusable service arguments")

// serviceArgs is what the elevated run is asked to do.
type serviceArgs struct {
	on   bool
	name string
}

// hasService reports whether --service is among the arguments: they are
// then the elevated run's and nothing else of Commander looks at them.
func hasService(args []string) bool {
	return slices.Contains(args, serviceFlag)
}

// parseService reads the arguments of the elevated run: exactly --service,
// then off or on, then the name of a service of the table.
func parseService(args []string) (serviceArgs, error) {
	if len(args) != 3 || args[0] != serviceFlag {
		return serviceArgs{}, errBadService
	}
	var sa serviceArgs
	switch args[1] {
	case "off":
	case "on":
		sa.on = true
	default:
		return serviceArgs{}, errBadService
	}
	if _, ok := winsvc.Lookup(args[2]); !ok {
		return serviceArgs{}, errBadService
	}
	sa.name = args[2]
	return sa, nil
}

// serviceCommand is the arguments that make the elevated run do sa.
func serviceCommand(sa serviceArgs) []string {
	action := "off"
	if sa.on {
		action = "on"
	}
	return []string{serviceFlag, action, sa.name}
}

// runService is the elevated run: it checks the arguments, makes the one
// change through c and returns the exit code. It does nothing else.
func runService(args []string, c winsvc.Control) int {
	sa, err := parseService(args)
	if err != nil {
		return serviceBadArgs
	}
	if sa.on {
		err = c.On(sa.name)
	} else {
		err = c.Off(sa.name)
	}
	if err != nil {
		return serviceFailed
	}
	return serviceDone
}
