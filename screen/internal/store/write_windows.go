// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"errors"
	"io/fs"

	"golang.org/x/sys/windows"
)

func fileInUse(err error) bool {
	return errors.Is(err, windows.ERROR_SHARING_VIOLATION) ||
		errors.Is(err, windows.ERROR_LOCK_VIOLATION) ||
		errors.Is(err, windows.ERROR_ACCESS_DENIED)
}

func notReplaced(target string, err error) error {
	if errors.Is(err, windows.ERROR_ACCESS_DENIED) && isOpenElsewhere(target) {
		return &fs.PathError{Op: "rename", Path: target, Err: windows.ERROR_SHARING_VIOLATION}
	}
	return pathError(err)
}

func isOpenElsewhere(path string) bool {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return false
	}
	h, err := windows.CreateFile(name, windows.DELETE, 0, nil, windows.OPEN_EXISTING, 0, 0)
	if err == nil {
		windows.CloseHandle(h)
	}
	return errors.Is(err, windows.ERROR_SHARING_VIOLATION)
}
