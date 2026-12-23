// SPDX-License-Identifier: GPL-2.0-or-later

//go:build !windows

package plugin

import (
	"os"
	"syscall"
	"testing"
)

// TestNoWindowsRefusals: away from Windows, a program that may not be run
// or is not a program keeps StatusFailed: the sentence about a refusal
// names Windows.
func TestNoWindowsRefusals(t *testing.T) {
	for _, errno := range []syscall.Errno{syscall.EACCES, syscall.EPERM, syscall.ENOEXEC} {
		err := &os.PathError{Op: "fork/exec", Path: "p", Err: errno}
		if got := startCause(err); got != "" {
			t.Errorf("%v: %q", errno, got)
		}
	}
}
