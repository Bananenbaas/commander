// SPDX-License-Identifier: GPL-2.0-or-later

package everest

import "github.com/Bananenbaas/commander/screen/internal/device"

func open() (Transport, error) {
	list, err := keyboardLayout.List()
	if err != nil {
		return nil, err
	}
	c, err := Find(list)
	if err != nil {
		return nil, err
	}
	return device.OpenInOut(c.Path, c.InputLen, c.OutputLen)
}
