// SPDX-License-Identifier: GPL-2.0-or-later

//go:build !windows

package everest

import "errors"

func open() (Transport, error) {
	return nil, errors.New("everest: supported on Windows only")
}
