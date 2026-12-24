// SPDX-License-Identifier: GPL-2.0-or-later

package appdata

const (
	homeToken     = "%USERPROFILE%"
	homeFoldsCase = true
)

func isSep(c rune) bool { return c == '\\' || c == '/' }
