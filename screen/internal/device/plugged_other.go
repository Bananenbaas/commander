// SPDX-License-Identifier: GPL-2.0-or-later

//go:build !windows

package device

func PluggedIn([]uint16) ([]Plugged, error) { return nil, nil }
