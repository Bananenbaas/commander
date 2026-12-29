// SPDX-License-Identifier: GPL-2.0-or-later

//go:build !windows

package plugin

import (
	"os"
	"os/exec"
)

func hide(*exec.Cmd) {}

func refusedToRun(error) bool { return false }

func OpenHeld(path string) (*os.File, error) { return os.Open(path) }

func checkMove(string) error { return nil }

func startProcess(cmd *exec.Cmd) (func(), error) {
	return func() {}, cmd.Start()
}
