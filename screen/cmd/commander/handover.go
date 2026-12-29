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

func handoverOf(devices stoppable, locks lockHolder, plugins closable, mark func() (func() error, error)) handover {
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
			err := takeLocksWithin(locks.TakeLocksAgain, lockWait)
			devices.Resume()
			plugins.Reopen()
			return err
		},
	}
}

func freeAfterStop(stopped bool, free func() error, logf func(string, ...any)) {
	if !stopped {
		logf("a device did not stop: the locks stay until this Commander is gone")
		return
	}
	if err := free(); err != nil {
		logf("giving back the locks: %v", err)
	}
}
