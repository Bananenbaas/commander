// SPDX-License-Identifier: GPL-2.0-or-later

package lighttest

import "github.com/Bananenbaas/commander/screen/internal/gigabyte"

func Devices(board string) []Device {
	return gigabyteDevices(board)
}

func AllDevices() []Device {
	return Devices(gigabyte.BoardName)
}
