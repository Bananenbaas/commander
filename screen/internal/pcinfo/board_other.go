// SPDX-License-Identifier: GPL-2.0-or-later

//go:build !windows

package pcinfo

import "errors"

func Board() (string, error) {
	return "", errors.New("pcinfo: the motherboard's name is read on Windows only")
}
