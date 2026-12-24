// SPDX-License-Identifier: GPL-2.0-or-later

package plugin

import (
	"errors"
	"os"
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

const createNoWindow = 0x08000000

func hide(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}

func refusedToRun(err error) bool {
	for _, e := range []windows.Errno{
		windows.ERROR_ACCESS_DENIED,
		windows.ERROR_VIRUS_INFECTED,
		windows.ERROR_ELEVATION_REQUIRED,
		windows.ERROR_ACCESS_DISABLED_NO_SAFER_UI_BY_POLICY,
		windows.ERROR_ACCESS_DISABLED_BY_POLICY,
	} {
		if errors.Is(err, e) {
			return true
		}
	}
	return false
}

func openHeld(path string) (*os.File, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: path, Err: err}
	}
	h, err := windows.CreateFile(p, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil,
		windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: path, Err: err}
	}
	return os.NewFile(uintptr(h), path), nil
}
