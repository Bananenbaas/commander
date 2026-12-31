// SPDX-License-Identifier: GPL-2.0-or-later

//go:build !pretend

package main

import (
	"path/filepath"
	"testing"
)

func TestAReleaseHasNoPretendDevices(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "commander.exe")
	write(t, beside(exe, "commander-devices-pretend.exe"), "MZ")
	for _, portable := range []bool{true, false} {
		if p, ok := pretendProgram(exe, portable); ok || p.program != nil {
			t.Errorf("portable %v: %+v", portable, p)
		}
	}
}
