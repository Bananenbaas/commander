// SPDX-License-Identifier: GPL-2.0-or-later

package plugin

import (
	"errors"
	"os"
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

// createNoWindow is CREATE_NO_WINDOW: a console program gets no console
// window.
const createNoWindow = 0x08000000

// hide starts the program without a window.
func hide(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}

// refusedToRun reports whether err, from starting a program, says Windows
// refused to run the file: access denied, blocked by a policy or by the
// virus scanner, or elevation required. A file Windows cannot run, such as
// one that is not a program, is not a refusal.
func refusedToRun(err error) bool {
	for _, e := range []windows.Errno{
		windows.ERROR_ACCESS_DENIED,                         // 5
		windows.ERROR_VIRUS_INFECTED,                        // 225
		windows.ERROR_ELEVATION_REQUIRED,                    // 740
		windows.ERROR_ACCESS_DISABLED_NO_SAFER_UI_BY_POLICY, // 786
		windows.ERROR_ACCESS_DISABLED_BY_POLICY,             // 1260
	} {
		if errors.Is(err, e) {
			return true
		}
	}
	return false
}

// openHeld opens path for reading and shares it for reading only: while it
// is open, nobody can write, rename or remove the file, and it can still be
// started as a program.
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
