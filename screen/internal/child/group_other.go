// SPDX-License-Identifier: GPL-2.0-or-later

//go:build !windows

package child

import (
	"os"
	"os/exec"
)

type group struct{ cmd *exec.Cmd }

func Refused(error) bool { return false }

func startGroup(cmd *exec.Cmd, _ Options) (*group, error) {
	return &group{cmd}, cmd.Start()
}

func StartChecked(program string, args []string, _ *os.File) (*os.Process, error) {
	cmd := exec.Command(program, args...)
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return cmd.Process, nil
}

func (g *group) terminate() { g.cmd.Process.Kill() }

func (g *group) close() { g.terminate() }
