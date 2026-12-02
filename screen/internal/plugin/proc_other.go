// SPDX-License-Identifier: GPL-2.0-or-later

//go:build !windows

package plugin

import "os/exec"

// hide does nothing: a program started here opens no window of its own.
func hide(*exec.Cmd) {}
