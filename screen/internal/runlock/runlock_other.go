// SPDX-License-Identifier: GPL-2.0-or-later

//go:build !windows && !linux

package runlock

func Acquire(dir string) (release func() error, err error) {
	return func() error { return nil }, nil
}

func acquireUser() (release func() error, err error) {
	return func() error { return nil }, nil
}
