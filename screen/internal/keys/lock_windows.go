// SPDX-License-Identifier: GPL-2.0-or-later

package keys

import (
	"strconv"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	vkCapital = 0x14
	vkNumLock = 0x90
	vkScroll  = 0x91
)

var procGetAsyncKeyState = user32.NewProc("GetAsyncKeyState")

func LockHeld() bool {
	return keyDown(vkScroll) || keyDown(vkNumLock) || keyDown(vkCapital)
}

func keyDown(vk uint16) bool {
	r, _, _ := procGetAsyncKeyState.Call(uintptr(vk))
	return r&0x8000 != 0
}

func integrity(token windows.Token) (uint32, error) {
	const maxSIDSize = 68
	var info struct {
		label windows.Tokenmandatorylabel
		sid   [maxSIDSize]byte
	}
	var size uint32
	err := windows.GetTokenInformation(token, windows.TokenIntegrityLevel, (*byte)(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info)), &size)
	if err != nil {
		return 0, err
	}
	sid := info.label.Label.Sid.String()
	level, err := strconv.ParseUint(sid[strings.LastIndexByte(sid, '-')+1:], 10, 32)
	return uint32(level), err
}

func higherInFront() bool {
	window := windows.GetForegroundWindow()
	if window == 0 {
		return false
	}
	var pid uint32
	if _, err := windows.GetWindowThreadProcessId(window, &pid); err != nil || pid == 0 {
		return false
	}
	process, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return err == windows.ERROR_ACCESS_DENIED
	}
	defer windows.CloseHandle(process)
	var token windows.Token
	if err := windows.OpenProcessToken(process, windows.TOKEN_QUERY, &token); err != nil {
		return err == windows.ERROR_ACCESS_DENIED
	}
	defer token.Close()
	level, err := integrity(token)
	if err != nil {
		return err == windows.ERROR_ACCESS_DENIED
	}
	own, err := integrity(windows.GetCurrentProcessToken())
	return err == nil && level > own
}

func SystemHeld(logf func(string, ...any)) *Held {
	return NewHeld(logf, time.Now, keyDown, higherInFront)
}
