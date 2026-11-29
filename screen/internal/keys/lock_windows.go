// SPDX-License-Identifier: GPL-2.0-or-later

package keys

// The virtual keys of the lock keys.
const (
	vkCapital = 0x14
	vkNumLock = 0x90
	vkScroll  = 0x91
)

var procGetAsyncKeyState = user32.NewProc("GetAsyncKeyState")

// LockHeld reports whether Scroll Lock, Num Lock or Caps Lock is held down
// right now, on any keyboard or on a mouse button that sends one. It asks
// Windows for the state of those three keys only and keeps nothing. Windows
// does not tell it while the window in front belongs to a program that runs
// with higher rights; it reports false then.
func LockHeld() bool {
	for _, vk := range [...]uintptr{vkScroll, vkNumLock, vkCapital} {
		if r, _, _ := procGetAsyncKeyState.Call(vk); r&0x8000 != 0 {
			return true
		}
	}
	return false
}
