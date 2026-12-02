// SPDX-License-Identifier: GPL-2.0-or-later

// Package mousetest helps the tests of the mouse and of what is built on
// it. Only tests import it.
package mousetest

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/hidpp"
	"github.com/Bananenbaas/commander/screen/internal/mouse"
)

// Measured is a fake mouse holding the sectors of testdata (the folder
// internal/g703/testdata): 0000, 0001 and 0101. Its battery, DPI list and
// report rates answer as measured on 2026-12-01, as every hidpp.FakeMouse.
func Measured(t testing.TB, testdata string) *hidpp.FakeMouse {
	t.Helper()
	fm := hidpp.NewFakeMouse()
	for sector, name := range map[uint16]string{
		0x0000: "sector-0000.bin",
		0x0001: "sector-0001.bin",
		0x0101: "sector-0101.bin",
	} {
		b, err := os.ReadFile(filepath.Join(testdata, name))
		if err != nil {
			t.Fatal(err)
		}
		fm.Sectors[sector] = b
	}
	return fm
}

// Owner is an Owner over fm, with a temporary folder and no process
// running. Its version is "test" and it logs to t.
func Owner(t testing.TB, fm *hidpp.FakeMouse) *mouse.Owner {
	t.Helper()
	return &mouse.Owner{
		Dir:     t.TempDir(),
		Version: "test",
		Open:    func() (*hidpp.Device, error) { return fm.Device(), nil },
		Running: func(names []string) (map[string]bool, error) {
			out := make(map[string]bool, len(names))
			for _, n := range names {
				out[n] = false
			}
			return out, nil
		},
		Logf:  t.Logf,
		Sleep: func(time.Duration) {},
	}
}
