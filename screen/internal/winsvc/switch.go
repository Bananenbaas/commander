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
	stopWait  = 20 * time.Second
	startWait = 20 * time.Second
	pollEvery = 250 * time.Millisecond
)

type opened interface {
	status() (uint32, error)
	startType() (Start, error)
	setStart(startType Start) error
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
	if _, err := currentStart(h); err != nil {
		return err
	}
	ran := st != stateStopped
	if ran {
		if stop := stopAndWait(h, c); stop != nil {
			if stop.Step == StepStop && stop.NotResponding() || stop.Step == StepStopWait && stop.Timeout {
				if err := h.setStart(StartManual); err != nil {
					stop.Also = failed(StepSetStart, err)
				} else {
					stop.Manual = true
				}
			}
			return stop
		}
	}
	if err := h.setStart(StartManual); err != nil {
		result := failed(StepSetStart, err)
		if ran {
			if err := h.start(); err != nil {
				result.Also = failed(StepStart, err)
			}
		}
		return result
	}
	return nil
}

func currentStart(h opened) (Start, error) {
	mode, err := h.startType()
	if err != nil {
		return StartOther, failed(StepStatus, err)
	}
	if !mode.CanRestore() {
		return StartOther, failed(StepStatus, errors.New("unsupported service startup type"))
	}
	return mode, nil
}

func stopAndWait(h opened, c clock) *SwitchError {
	if err := h.stop(); err != nil && errnoOf(err) != errServiceNotActive {
		return failed(StepStop, err)
	}
	for end := c.now().Add(stopWait); ; {
		st, err := h.status()
		if err != nil {
			return failed(StepStopWait, err)
		}
		if st == stateStopped {
			return nil
		}
		if c.now().After(end) {
			return &SwitchError{Step: StepStopWait, Timeout: true}
		}
		c.sleep(pollEvery)
	}
}

func switchOn(h opened, c clock, mode Start) error {
	st, err := h.status()
	if err != nil {
		return failed(StepStatus, err)
	}
	if pendingState(st) {
		return &SwitchError{Step: StepStatus, Pending: true}
	}
	was, err := currentStart(h)
	if err != nil {
		return err
	}
	if err := h.setStart(mode); err != nil {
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
