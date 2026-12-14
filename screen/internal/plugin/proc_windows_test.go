// SPDX-License-Identifier: GPL-2.0-or-later

package plugin

import (
	"os"
	"testing"

	"golang.org/x/sys/windows"
)

// TestWindowsRefusals: Windows refusing to run a program says so; a file
// Windows cannot run keeps StatusFailed.
func TestWindowsRefusals(t *testing.T) {
	for errno, want := range map[windows.Errno]string{
		windows.ERROR_ACCESS_DENIED:                         StatusRefused,
		windows.ERROR_VIRUS_INFECTED:                        StatusRefused,
		windows.ERROR_ELEVATION_REQUIRED:                    StatusRefused,
		windows.ERROR_ACCESS_DISABLED_NO_SAFER_UI_BY_POLICY: StatusRefused,
		windows.ERROR_ACCESS_DISABLED_BY_POLICY:             StatusRefused,
		windows.ERROR_BAD_EXE_FORMAT:                        "",
		windows.ERROR_EXE_MACHINE_TYPE_MISMATCH:             "",
		windows.ERROR_SHARING_VIOLATION:                     "",
	} {
		err := &os.PathError{Op: "fork/exec", Path: "p.exe", Err: errno}
		if got := startCause(err); got != want {
			t.Errorf("%d: %q, want %q", errno, got, want)
		}
	}
}
