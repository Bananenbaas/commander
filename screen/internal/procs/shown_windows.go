// SPDX-License-Identifier: GPL-2.0-or-later

//go:build windows

package procs

import (
	"errors"
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

var system = lists{processes: snapshot, visible: visibleWindows, here: inThisSession}

var addVisible = windows.NewCallback(func(window windows.HWND, owners *map[uint32]bool) uintptr {
	var id uint32
	if windows.IsWindowVisible(window) {
		if _, err := windows.GetWindowThreadProcessId(window, &id); err == nil {
			(*owners)[id] = true
		}
	}
	return 1
})

func visibleWindows() (map[uint32]bool, error) {
	owners := map[uint32]bool{}
	if err := windows.EnumWindows(addVisible, unsafe.Pointer(&owners)); err != nil {
		return nil, fmt.Errorf("procs: listing the windows: %w", err)
	}
	return owners, nil
}

func inThisSession(id uint32) (bool, error) {
	var ours, its uint32
	if err := windows.ProcessIdToSessionId(windows.GetCurrentProcessId(), &ours); err != nil {
		return false, fmt.Errorf("procs: reading this program's session: %w", err)
	}
	err := windows.ProcessIdToSessionId(id, &its)
	if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
		return true, nil
	}
	if err != nil {
		return false, fmt.Errorf("procs: reading a program's session: %w", err)
	}
	return its == ours, nil
}
