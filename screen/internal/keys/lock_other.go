// SPDX-License-Identifier: GPL-2.0-or-later

//go:build !windows

package keys

// LockHeld reports whether a lock key is held down. It is not read on this
// system: always false.
func LockHeld() bool { return false }
