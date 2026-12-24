// SPDX-License-Identifier: GPL-2.0-or-later

package mousetest

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/hidpp"
	"github.com/Bananenbaas/commander/screen/internal/mouse"
)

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
		Logf: t.Logf,
	}
}
