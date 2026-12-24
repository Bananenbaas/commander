// SPDX-License-Identifier: GPL-2.0-or-later

//go:build !windows

package appdata

const (
	homeToken     = "~"
	homeFoldsCase = false
)

func isSep(c rune) bool { return c == '/' }
