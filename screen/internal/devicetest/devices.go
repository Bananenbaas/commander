// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import "slices"

func Devices(board string) []Device {
	return slices.Concat(gigabyteDevices(board), nzxtDevices(), razerDevices(), lianLiDevices(), asrockDevices(), streamDeckDevices())
}

func AllDevices() []Device {
	return Devices(x570Board)
}
