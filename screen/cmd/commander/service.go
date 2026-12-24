// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"errors"
	"fmt"
	"slices"

	"github.com/Bananenbaas/commander/screen/internal/winsvc"
)

const serviceFlag = "--service"

const (
	serviceDone    = 0
	serviceFailed  = 1
	serviceBadArgs = 0x10FF0000
)

const (
	failMark      = 0x10000000
	failMarkMask  = 0xF0000000
	failPending   = 1 << 25
	failTimeout   = 1 << 24
	failStepShift = 16
	failStepMask  = 0xFF << failStepShift
	failErrnoMask = 0xFFFF
	failUsed      = failMarkMask | failPending | failTimeout | failStepMask | failErrnoMask
)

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

var errBadService = errors.New("unusable service arguments")

type serviceArgs struct {
	on   bool
	name string
}

func hasService(args []string) bool {
	return slices.Contains(args, serviceFlag)
}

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

func serviceCommand(sa serviceArgs) []string {
	action := "off"
	if sa.on {
		action = "on"
	}
	return []string{serviceFlag, action, sa.name}
}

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
