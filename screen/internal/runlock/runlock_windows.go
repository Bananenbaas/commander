// SPDX-License-Identifier: GPL-2.0-or-later

//go:build windows

package runlock

import (
	"errors"
	"fmt"
	"path/filepath"
	"sync"

	"golang.org/x/sys/windows"
)

func AcquireNamed(dir, file string) (release func() error, err error) {
	path := filepath.Join(dir, file)
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(name,
		windows.GENERIC_READ|windows.GENERIC_WRITE,
		0, nil, windows.OPEN_ALWAYS,
		windows.FILE_ATTRIBUTE_NORMAL|windows.FILE_FLAG_DELETE_ON_CLOSE|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return nil, mapCreateError(path, err)
	}
	return releaseOnce(func() error { return windows.CloseHandle(h) }), nil
}

func mapCreateError(path string, err error) error {
	if errors.Is(err, windows.ERROR_SHARING_VIOLATION) {
		return ErrHeld
	}
	return fmt.Errorf("cannot create the lock file %s: %w (is the folder writable?)", path, err)
}

const userMutexName = `Local\Commander-KB7`

func acquireUser() (release func() error, err error) { return AcquireUserAs(userMutexName) }

func AcquireUserAs(mutex string) (release func() error, err error) {
	name, err := windows.UTF16PtrFromString(mutex)
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateMutex(nil, false, name)
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		if h != 0 {
			windows.CloseHandle(h)
		}
		return nil, ErrUserHeld
	}
	if err != nil {
		return nil, fmt.Errorf("cannot create the user lock: %w", err)
	}
	return releaseOnce(func() error { return windows.CloseHandle(h) }), nil
}

func releaseOnce(release func() error) func() error {
	var mu sync.Mutex
	done := false
	return func() error {
		mu.Lock()
		defer mu.Unlock()
		if done {
			return nil
		}
		if err := release(); err != nil {
			return err
		}
		done = true
		return nil
	}
}
