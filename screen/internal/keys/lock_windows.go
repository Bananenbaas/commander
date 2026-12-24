// SPDX-License-Identifier: GPL-2.0-or-later

package keys

const (
	vkCapital = 0x14
	vkNumLock = 0x90
	vkScroll  = 0x91
)

var procGetAsyncKeyState = user32.NewProc("GetAsyncKeyState")

func LockHeld() bool {
	for _, vk := range [...]uintptr{vkScroll, vkNumLock, vkCapital} {
		if r, _, _ := procGetAsyncKeyState.Call(vk); r&0x8000 != 0 {
			return true
		}
	}
	return false
}
