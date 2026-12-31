// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"time"

	"github.com/Bananenbaas/commander/screen/internal/control"
	"github.com/Bananenbaas/commander/screen/internal/module"
)

type stoppable interface {
	Pause(wait time.Duration) bool
	Resume()
}

type lockHolder interface {
	GiveBackLocks() error
	TakeLocksAgain() error
}

type closable interface {
	Close()
	Reopen()
}

func handoverOf(devices stoppable, locks lockHolder, plugins closable, mark func() (func() error, error), logf func(string, ...any)) handover {
	stopped := false
	return handover{
		mark: mark,
		pause: func() error {
			if stopped = devices.Pause(module.StopWait); !stopped {
				return control.ErrNotStopped
			}
			plugins.Close()
			return locks.GiveBackLocks()
		},
		resume: func() error {
			if !stopped {
				devices.Resume()
				return nil
			}
			if err := takeLocksWithin(locks.TakeLocksAgain, lockWait); err != nil {
				logf("the devices and plugins stay off, because another Commander can be using them: quit this one, and start it again: %v", err)
				return err
			}
			devices.Resume()
			plugins.Reopen()
			return nil
		},
	}
}

func freeAfterStop(stopped bool, free func() error, logf func(string, ...any)) (isFree bool) {
	if !stopped {
		logf("a device did not stop: the locks stay until this Commander is gone")
		return false
	}
	if err := free(); err != nil {
		logf("giving back the locks: %v", err)
		return false
	}
	return true
}
