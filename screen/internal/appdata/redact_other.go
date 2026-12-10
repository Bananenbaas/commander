// SPDX-License-Identifier: GPL-2.0-or-later

//go:build !windows

package appdata

// Elsewhere a path is matched exactly, with / as its only separator.
const (
	homeToken     = "~"
	homeFoldsCase = false
)

func isSep(c rune) bool { return c == '/' }
