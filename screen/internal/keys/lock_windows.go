// SPDX-License-Identifier: GPL-2.0-or-later

package keys

import "time"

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

func SystemHeld(logf func(string, ...any)) *Held { return NewHeld(logf, time.Now, keyDown) }
