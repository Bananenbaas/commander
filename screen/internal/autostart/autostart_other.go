// SPDX-License-Identifier: GPL-2.0-or-later

//go:build !windows

package autostart

import "errors"

var errOnlyWindows = errors.New("starting with Windows is only available on Windows")

func Enabled(exe string) (bool, error) { return false, errOnlyWindows }

func Enable(exe, dir string) error { return errOnlyWindows }

func Disable() error { return errOnlyWindows }
