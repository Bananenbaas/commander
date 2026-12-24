// SPDX-License-Identifier: GPL-2.0-or-later

//go:build linux

package procs

import "errors"

var system = lists{
	processes: func() ([]process, error) { return nil, errors.ErrUnsupported },
	visible:   func() (map[uint32]bool, error) { return nil, errors.ErrUnsupported },
	here:      func(uint32) (bool, error) { return false, errors.ErrUnsupported },
}
