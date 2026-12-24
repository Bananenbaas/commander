// SPDX-License-Identifier: GPL-2.0-or-later

//go:build !windows

package main

import (
	"errors"

	"github.com/Bananenbaas/commander/screen/internal/lighttest"
)

func realSystem() (lighttest.System, error) {
	return lighttest.System{}, errors.New(lighttest.TextWindowsOnly)
}
