// SPDX-License-Identifier: GPL-2.0-or-later

//go:build windows

package procs

import (
	"errors"
	"fmt"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

var system = lists{processes: snapshot, visible: visibleWindows, here: inThisSession}

var listing struct {
	sync.Mutex
	owners map[uint32]bool
}

var addVisible = windows.NewCallback(func(window windows.HWND, _ uintptr) uintptr {
	var id uint32
	if windows.IsWindowVisible(window) {
		if _, err := windows.GetWindowThreadProcessId(window, &id); err == nil {
			listing.owners[id] = true
		}
	}
	return 1
})

func visibleWindows() (map[uint32]bool, error) {
	listing.Lock()
	defer listing.Unlock()
	owners := map[uint32]bool{}
	listing.owners = owners
	if err := windows.EnumWindows(addVisible, nil); err != nil {
		return nil, fmt.Errorf("procs: listing the windows: %w", err)
	}
	return owners, nil
}

func inThisSession(id uint32) (bool, error) {
	var ours uint32
	if err := windows.ProcessIdToSessionId(windows.GetCurrentProcessId(), &ours); err != nil {
		return false, fmt.Errorf("procs: reading this program's session: %w", err)
	}
	all, err := sessions()
	if err != nil {
		return false, fmt.Errorf("procs: reading the sessions of the programs: %w", err)
	}
	its, runs := all[id]
	return !runs || its == ours, nil
}

func sessions() (map[uint32]uint32, error) {
	const entrySize = uint32(unsafe.Sizeof(windows.SYSTEM_PROCESS_INFORMATION{}))
	size := uint32(1 << 19)
	for range 10 {
		buf := make([]uint64, size/8)
		var used uint32
		err := windows.NtQuerySystemInformation(windows.SystemProcessInformation, unsafe.Pointer(&buf[0]), size, &used)
		if errors.Is(err, windows.STATUS_INFO_LENGTH_MISMATCH) {
			size = max(2*size, (used+7)&^7)
			continue
		}
		if err != nil {
			return nil, err
		}
		out := map[uint32]uint32{}
		for at := uint32(0); at+entrySize <= size; {
			p := (*windows.SYSTEM_PROCESS_INFORMATION)(unsafe.Add(unsafe.Pointer(&buf[0]), at))
			out[uint32(p.UniqueProcessID)] = p.SessionID
			if p.NextEntryOffset == 0 {
				return out, nil
			}
			at += p.NextEntryOffset
		}
		return nil, errors.New("the list is cut off")
	}
	return nil, windows.STATUS_INFO_LENGTH_MISMATCH
}
