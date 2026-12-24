// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"errors"
	"fmt"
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
// The one program of the table (RGB Fusion) is only switched off.
//
// That run makes the one change and ends: it reads no settings, opens no
// device, writes no log and shows nothing. The name must be in the table of
// internal/winsvc, so the run cannot be used to switch any other service or
// end any other program, whoever starts it.

// serviceFlag starts the arguments of the elevated run.
const serviceFlag = "--service"

// The exit codes of the elevated run. The run writes no log and shows
// nothing, so its exit code is all Commander learns of it: a switch that
// failed says in it why.
const (
	serviceDone   = 0 // the change was made
	serviceFailed = 1 // it failed, and the run cannot say more; see winsvc for what is undone
	// serviceBadArgs: the arguments were not usable; nothing was asked of
	// Windows. It has the mark of the codes below with the step 0xFF, which
	// no step has, so it is never the 2 a Go program ends with when it
	// panics or meets a fatal error: such a 2 reads as an unknown code.
	serviceBadArgs = 0x10FF0000
)

// A switch that failed with a *winsvc.SwitchError ends with a code that
// carries it, one 32 bit number:
//
//	bits 28 to 31  0x1, the mark of such a code
//	bit 25         Pending: the service was starting or stopping, nothing was sent
//	bit 24         Timeout: the service did not report the state asked for in time
//	bits 16 to 23  the step (winsvc.Step: 1 open, 2 status, 3 stop, 4 wait for
//	               stop, 5 set start, 6 start, 7 wait for start; of a program:
//	               8 find, 9 check, 10 window, 11 read startup entry, 12 remove
//	               startup entry, 13 end, 14 wait for the end)
//	bits 0 to 15   Windows' error number, 0 when there is none or it is larger
//
// So "stop: Windows error 1061" is 0x1003_0425. The mark keeps these codes
// apart from 0 and 1, from the 2 of a Go program that crashed, and from the codes Windows gives a process that
// crashed (0xC0000005 and the like, with bit 31 set).
const (
	failMark      = 0x10000000
	failMarkMask  = 0xF0000000
	failPending   = 1 << 25
	failTimeout   = 1 << 24
	failStepShift = 16
	failStepMask  = 0xFF << failStepShift
	failErrnoMask = 0xFFFF
	// failUsed is every bit a code may have; a code with another is not one.
	failUsed = failMarkMask | failPending | failTimeout | failStepMask | failErrnoMask
)

// encodeFailure is the exit code that carries e.
func encodeFailure(e *winsvc.SwitchError) uint32 {
	code := uint32(failMark) | uint32(e.Step)<<failStepShift
	if e.Errno <= failErrnoMask {
		code |= e.Errno
	}
	if e.Timeout {
		code |= failTimeout
	}
	if e.Pending {
		code |= failPending
	}
	return code
}

// exitError is what the exit code of the elevated run says: nil when the
// change was made, a *winsvc.SwitchError when the code carries one, and
// otherwise an error that names the code (a plain 2 too: a Go crash).
func exitError(code uint32) error {
	switch code {
	case serviceDone:
		return nil
	case serviceFailed:
		return errors.New("the run with administrator rights ended with code 1, without saying why")
	case serviceBadArgs:
		return errors.New("the run with administrator rights did not take its arguments")
	}
	step := winsvc.Step((code & failStepMask) >> failStepShift)
	if code&failMarkMask != failMark || code&^uint32(failUsed) != 0 || !step.Known() {
		return fmt.Errorf("the run with administrator rights ended with code 0x%08X", code)
	}
	return &winsvc.SwitchError{
		Step:    step,
		Errno:   code & failErrnoMask,
		Timeout: code&failTimeout != 0,
		Pending: code&failPending != 0,
	}
}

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
// then off or on, then the name of a service of the table; a program only
// takes off.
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
	if s, ok := winsvc.Lookup(args[2]); !ok || sa.on && s.Program {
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
// change through c and returns the exit code, which carries the reason of a
// switch that failed. It does nothing else.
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
	if err == nil {
		return serviceDone
	}
	var se *winsvc.SwitchError
	if errors.As(err, &se) && se.Step.Known() {
		return int(encodeFailure(se))
	}
	return serviceFailed
}
