// SPDX-License-Identifier: GPL-2.0-or-later

package appdata

// On Windows a path is matched ignoring case, with \ and / as separators.
const (
	homeToken     = "%USERPROFILE%"
	homeFoldsCase = true
)

func isSep(c rune) bool { return c == '\\' || c == '/' }
