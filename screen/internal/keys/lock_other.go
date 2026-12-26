// SPDX-License-Identifier: GPL-2.0-or-later

//go:build !windows

package keys

func LockHeld() bool { return false }

func SystemHeld(logf func(string, ...any)) *Held { return nil }
