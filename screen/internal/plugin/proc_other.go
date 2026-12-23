// SPDX-License-Identifier: GPL-2.0-or-later

//go:build !windows

package plugin

import (
	"os"
	"os/exec"
)

// hide does nothing: a program started here opens no window of its own.
func hide(*exec.Cmd) {}

// refusedToRun is false: the sentence about a refusal names Windows, so
// elsewhere a program that cannot be started keeps the plain one.
func refusedToRun(error) bool { return false }

// openHeld opens path for reading. Unlike on Windows it does not keep the
// file from being changed while it is open.
func openHeld(path string) (*os.File, error) { return os.Open(path) }
