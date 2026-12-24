// SPDX-License-Identifier: GPL-2.0-or-later

//go:build !windows

package displaypad

import "errors"

func Open() (Transport, error) {
	return nil, errors.New("displaypad: the DisplayPad is supported on Windows only")
}
