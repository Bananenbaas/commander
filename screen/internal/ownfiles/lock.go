// SPDX-License-Identifier: GPL-2.0-or-later

package ownfiles

import (
	"errors"
	"io/fs"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/runlock"
)

const lockName = ".commander-update.lock"

var ErrLocked = runlock.ErrHeld

func Lock(dir string, wait time.Duration) (release func() error, err error) {
	deadline := time.Now().Add(wait)
	for {
		release, err = runlock.AcquireNamed(dir, lockName)
		if err == nil || !errors.Is(err, ErrLocked) && !errors.Is(err, fs.ErrPermission) || !time.Now().Before(deadline) {
			return release, err
		}
		time.Sleep(50 * time.Millisecond)
	}
}
