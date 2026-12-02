// SPDX-License-Identifier: GPL-2.0-or-later

//go:build !windows

package displaypad

import "errors"

// Open is for Windows only: on this system it gives an error.
func Open() (Transport, error) {
	return nil, errors.New("displaypad: the DisplayPad is supported on Windows only")
}
