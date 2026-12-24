// SPDX-License-Identifier: GPL-2.0-or-later

package gigabyte

import (
	"fmt"

	"github.com/Bananenbaas/commander/screen/internal/device"
)

func Present() (bool, error) { return present(device.ListHID) }

func Open() (Device, error) {
	cs, err := device.ListHID()
	if err != nil {
		return nil, fmt.Errorf("gigabyte: %w", err)
	}
	c, err := Find(cs)
	if err != nil {
		return nil, err
	}
	f, err := device.OpenFeature(c.Path)
	if err != nil {
		return nil, fmt.Errorf("gigabyte: %w", err)
	}
	return f, nil
}
