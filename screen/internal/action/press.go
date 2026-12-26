// SPDX-License-Identifier: GPL-2.0-or-later

package action

import (
	"errors"
	"fmt"
	"slices"
	"time"
)

const (
	DangerHold    = 1500 * time.Millisecond
	MinDangerHold = time.Second
	MaxHold       = 5 * time.Second

	maxDangerWait = time.Second
)

var (
	ErrNotHeld = errors.New("the button was not held long enough for a dangerous action")
	ErrLate    = errors.New("the button waited too long for other steps to run a dangerous action")
)

type Plugins interface {
	Danger(p Plugin) (dangerous bool, notNow error)
	Action(p Plugin, confirmed bool, report func(error)) error
}

type Press struct {
	Confirm time.Duration
	Off     []Plugin
	Held    time.Duration
	Waited  time.Duration
	Report  func(error)
}

func (p Press) switchedOff(a Plugin) bool {
	return p.Confirm == 0 && slices.Contains(p.Off, a)
}

func (p Press) dangerHold() time.Duration {
	if p.Confirm == 0 {
		return DangerHold
	}
	return max(p.Confirm, MinDangerHold)
}

func (p Press) confirms(a Plugin) bool {
	return p.switchedOff(a) || p.Held >= p.dangerHold()
}

func (e *Executor) danger(a Plugin, p Press) (bool, error) {
	if e.Plugins == nil {
		return slices.Contains(p.Off, a), errNoPlugins
	}
	dangerous, notNow := e.Plugins.Danger(a)
	return dangerous || slices.Contains(p.Off, a), notNow
}

func (e *Executor) HoldFor(steps []Step, p Press) time.Duration {
	for _, s := range steps {
		if a, ok := s.(Plugin); ok {
			if dangerous, _ := e.danger(a, p); dangerous && !p.switchedOff(a) {
				return p.dangerHold()
			}
		}
	}
	return p.Confirm
}

func (e *Executor) mayRun(steps []Step, p Press) error {
	for _, s := range steps {
		a, ok := s.(Plugin)
		if !ok {
			continue
		}
		dangerous, notNow := e.danger(a, p)
		switch {
		case !dangerous:
		case notNow != nil:
			return fmt.Errorf("nothing of this button runs: %w", notNow)
		case p.Waited > maxDangerWait:
			return fmt.Errorf("%w: %s %s", ErrLate, a.Plugin, a.Action)
		case !p.confirms(a):
			return fmt.Errorf("%w: %s %s", ErrNotHeld, a.Plugin, a.Action)
		}
	}
	return nil
}
