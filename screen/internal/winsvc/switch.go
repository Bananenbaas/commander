// SPDX-License-Identifier: GPL-2.0-or-later

package winsvc

import (
	"errors"
	"syscall"
	"time"
)

// The switch itself, without Windows: what Off and On ask of an opened
// service, in which order, and how long they wait. On Windows the opened
// service is the service control manager's handle (winsvc_windows.go); the
// tests give it a fake with a fake clock.
//
// The rule: a stop or a start is only sent to a service that is ready for
// it. A service that is starting or stopping gets nothing (a stop one to
// three seconds after its start crashed Base Camp's service on 2026-12-09,
// which then refused every control until its process was ended), and both
// switches return only once the service reports the state they asked for.

// Windows' numbers for a service's current state (SERVICE_STATUS).
const (
	stateStopped         = 1
	stateStartPending    = 2
	stateStopPending     = 3
	stateRunning         = 4
	stateContinuePending = 5
	statePausePending    = 6
	statePaused          = 7
)

// pendingState reports whether a service in this state is on its way to
// another: not ready for a stop or a start.
func pendingState(s uint32) bool {
	switch s {
	case stateStartPending, stateStopPending, stateContinuePending, statePausePending:
		return true
	}
	return false
}

// Windows' numbers for a service's start (its start type).
const (
	startTypeAuto   = 2 // SERVICE_AUTO_START
	startTypeManual = 3 // SERVICE_DEMAND_START
)

// stopWait and startWait are the longest waits for a service to report
// that it stopped or that it runs; pollEvery is the time between two looks.
const (
	stopWait  = 20 * time.Second
	startWait = 20 * time.Second
	pollEvery = 250 * time.Millisecond
)

// opened is a service opened for a switch.
type opened interface {
	status() (uint32, error) // its current state, one of the state numbers above
	startType() (uint32, error)
	setStart(startType uint32) error
	stop() error
	start() error
}

// clock is the time a switch waits by.
type clock struct {
	now   func() time.Time
	sleep func(time.Duration)
}

// realClock is the time of the computer.
var realClock = clock{now: time.Now, sleep: time.Sleep}

// errnoOf is Windows' error number in err, or 0.
func errnoOf(err error) uint32 {
	var n syscall.Errno
	if errors.As(err, &n) {
		return uint32(n)
	}
	return 0
}

// failed is a step that failed with err.
func failed(step Step, err error) *SwitchError {
	return &SwitchError{Step: step, Errno: errnoOf(err), Err: err}
}

// errStoppedAgain is a service that stopped again after its start, before
// it reported that it runs.
var errStoppedAgain = errors.New("the service stopped again before it ran")

// switchOff stops the service first and changes its start only once it has
// stopped, so a stop that fails leaves the configuration as it was. When
// the start cannot be set after that, a service that ran is started again.
// A service that is starting or stopping gets nothing.
func switchOff(h opened, c clock) error {
	st, err := h.status()
	if err != nil {
		return failed(StepStatus, err)
	}
	if pendingState(st) {
		return &SwitchError{Step: StepStatus, Pending: true}
	}
	ran := st != stateStopped
	if ran {
		if err := h.stop(); err != nil && errnoOf(err) != errServiceNotActive {
			return failed(StepStop, err)
		}
		for end := c.now().Add(stopWait); ; {
			st, err := h.status()
			if err != nil {
				return failed(StepStopWait, err)
			}
			if st == stateStopped {
				break
			}
			if c.now().After(end) {
				return &SwitchError{Step: StepStopWait, Timeout: true}
			}
			c.sleep(pollEvery)
		}
	}
	if err := h.setStart(startTypeManual); err != nil {
		if ran {
			h.start()
		}
		return failed(StepSetStart, err)
	}
	return nil
}

// switchOn sets the start to automatic, starts the service and waits until
// it reports that it runs. When the start is refused, or the service stops
// again before it runs, its start goes back to what it was. A service that
// is still starting when the wait is over keeps the automatic start: it may
// yet run. A service that is starting or stopping gets nothing.
func switchOn(h opened, c clock) error {
	st, err := h.status()
	if err != nil {
		return failed(StepStatus, err)
	}
	if pendingState(st) {
		return &SwitchError{Step: StepStatus, Pending: true}
	}
	was, err := h.startType()
	if err != nil {
		return failed(StepStatus, err)
	}
	if err := h.setStart(startTypeAuto); err != nil {
		return failed(StepSetStart, err)
	}
	if st == stateRunning || st == statePaused {
		return nil
	}
	if err := h.start(); err != nil && errnoOf(err) != errServiceAlreadyRunning {
		h.setStart(was)
		return failed(StepStart, err)
	}
	for end := c.now().Add(startWait); ; {
		st, err := h.status()
		if err != nil {
			return failed(StepStartWait, err)
		}
		switch st {
		case stateRunning:
			return nil
		case stateStopped:
			h.setStart(was)
			return &SwitchError{Step: StepStartWait, Err: errStoppedAgain}
		}
		if c.now().After(end) {
			return &SwitchError{Step: StepStartWait, Timeout: true}
		}
		c.sleep(pollEvery)
	}
}
