// SPDX-License-Identifier: GPL-2.0-or-later

//go:build !windows

package main

import (
	"errors"

	"github.com/Bananenbaas/commander/screen/internal/devicetest"
)

func realSystem() (devicetest.System, error) {
	return devicetest.System{}, errors.New(devicetest.TextWindowsOnly)
}
