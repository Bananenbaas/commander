// SPDX-License-Identifier: GPL-2.0-or-later

package lighttest

import (
	"slices"

	"github.com/Bananenbaas/commander/screen/internal/gigabyte"
)

func Devices(board string) []Device {
	return slices.Concat(gigabyteDevices(board), nzxtDevices(), razerDevices(), lianLiDevices(), asrockDevices())
}

func AllDevices() []Device {
	return Devices(gigabyte.BoardName)
}
