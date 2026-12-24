// SPDX-License-Identifier: GPL-2.0-or-later

package winsvc

import (
	"errors"
	"syscall"
	"time"
)

const (
	stateStopped         = 1
	stateStartPending    = 2
	stateStopPending     = 3
	stateRunning         = 4
	stateContinuePending = 5
	statePausePending    = 6
	statePaused          = 7
)

func pendingState(s uint32) bool {
	switch s {
	case stateStartPending, stateStopPending, stateContinuePending, statePausePending:
		return true
	}
	return false
}

const (
	startTypeAuto   = 2
	startTypeManual = 3
)

const (
	stopWait  = 20 * time.Second
	startWait = 20 * time.Second
	pollEvery = 250 * time.Millisecond
)

type opened interface {
	status() (uint32, error)
	startType() (uint32, error)
	setStart(startType uint32) error
	stop() error
	start() error
}

type clock struct {
	now   func() time.Time
	sleep func(time.Duration)
}

var realClock = clock{now: time.Now, sleep: time.Sleep}

func errnoOf(err error) uint32 {
	var n syscall.Errno
	if errors.As(err, &n) {
		return uint32(n)
	}
	return 0
}

func failed(step Step, err error) *SwitchError {
	return &SwitchError{Step: step, Errno: errnoOf(err), Err: err}
}

var errStoppedAgain = errors.New("the service stopped again before it ran")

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
