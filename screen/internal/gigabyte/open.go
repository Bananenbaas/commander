// SPDX-License-Identifier: GPL-2.0-or-later

package gigabyte

import (
	"errors"

	"github.com/Bananenbaas/commander/screen/internal/device"
)

func present(list func() ([]device.HIDCollection, error)) (bool, error) {
	cs, err := list()
	if err != nil {
		return false, err
	}
	_, err = Find(cs)
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}
