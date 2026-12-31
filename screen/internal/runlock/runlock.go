// SPDX-License-Identifier: GPL-2.0-or-later

package runlock

import "errors"

var ErrHeld = errors.New("the run lock is held by another process")

var ErrUserHeld = errors.New("the user lock is held by another process")

const FileName = ".kb7screen-run.lock"

func Acquire(dir string) (release func() error, err error) { return AcquireNamed(dir, FileName) }

func Held(dir string) (bool, error) {
	release, err := Acquire(dir)
	if errors.Is(err, ErrHeld) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	return false, release()
}

func AcquireUser() (release func() error, err error) { return acquireUser() }

func UserHeld() (bool, error) {
	release, err := AcquireUser()
	if errors.Is(err, ErrUserHeld) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	return false, release()
}
