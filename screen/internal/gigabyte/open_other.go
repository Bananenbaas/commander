// SPDX-License-Identifier: GPL-2.0-or-later

//go:build !windows

package gigabyte

import "errors"

var errWindowsOnly = errors.New("gigabyte: motherboard lighting is supported on Windows only")

func Present() (bool, error) { return false, errWindowsOnly }

func Open() (Device, error) { return nil, errWindowsOnly }
