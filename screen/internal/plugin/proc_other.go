// SPDX-License-Identifier: GPL-2.0-or-later

//go:build !windows

package plugin

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
)

// hide does nothing: a program started here opens no window of its own.
func hide(*exec.Cmd) {}

// badProgram reports whether err, from starting a program, says the file is
// not a program the system can run.
func badProgram(err error) bool { return errors.Is(err, syscall.ENOEXEC) }

// openHeld opens path for reading. Unlike on Windows it does not keep the
// file from being changed while it is open.
func openHeld(path string) (*os.File, error) { return os.Open(path) }
