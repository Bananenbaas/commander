// SPDX-License-Identifier: GPL-2.0-or-later

//go:build !windows

package plugin

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
)

func watchChildren(t *testing.T, dir string, lg *logs) func() {
	t.Helper()
	return func() {
		waitFor(t, "both children to leave", lg, func() bool {
			files, err := filepath.Glob(filepath.Join(dir, "*.done"))
			return err == nil && len(files) == 2
		})
	}
}

func TestNoWindowsRefusals(t *testing.T) {
	for _, errno := range []syscall.Errno{syscall.EACCES, syscall.EPERM, syscall.ENOEXEC} {
		err := &os.PathError{Op: "fork/exec", Path: "p", Err: errno}
		if got := startCause(err); got != "" {
			t.Errorf("%v: %q", errno, got)
		}
	}
}

func ownProgram(*exec.Cmd) {}
