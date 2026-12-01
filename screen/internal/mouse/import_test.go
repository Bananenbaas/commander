// SPDX-License-Identifier: GPL-2.0-or-later

package mouse_test

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/g703"
	"github.com/Bananenbaas/commander/screen/internal/hidpp"
	"github.com/Bananenbaas/commander/screen/internal/mouse"
	"github.com/Bananenbaas/commander/screen/internal/mouse/mousetest"
)

// todaysMouse is the fake as the owner's mouse is since 2026-11-30.
func todaysMouse(t *testing.T) *hidpp.FakeMouse {
	t.Helper()
	fm := measured(t)
	fm.Sectors[1] = scrollOnBack(t)
	if !bytes.Equal(fm.Sectors[1][253:], []byte{0x79, 0x37}) {
		t.Fatalf("CRC % x", fm.Sectors[1][253:])
	}
	return fm
}

var backupTaken = time.Date(2026, 11, 30, 0, 0, 0, 0, time.Local)

func TestImportTheBackup(t *testing.T) {
	fm := todaysMouse(t)
	o := mousetest.Owner(t, fm)
	n, err := o.ImportDefaults(file(t, "sector-0001.bin"), 0, backupTaken)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Errorf("sector %04x, want 0001", n)
	}
	s, info, err := mouse.LoadDefaults(o.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Sectors) != 1 || !bytes.Equal(s.Sectors[1], file(t, "sector-0001.bin")) {
		t.Fatal("the defaults do not hold the backup as sector 1")
	}
	if !bytes.Equal(s.Directory, file(t, "sector-0000.bin")) {
		t.Fatal("the directory is not the one read")
	}
	if info.Source != mouse.SourceFile || !info.Taken.Equal(backupTaken) {
		t.Errorf("info %+v", info)
	}
	if w := fm.Writes(); len(w) != 0 {
		t.Fatalf("%d write requests", len(w))
	}
	allClosed(t, fm)
}

func TestImportThenSaveKeepsTheImport(t *testing.T) {
	fm := todaysMouse(t)
	o := mousetest.Owner(t, fm)
	if _, err := o.ImportDefaults(file(t, "sector-0001.bin"), 1, backupTaken); err != nil {
		t.Fatal(err)
	}
	e := readEdit(t, o)
	e.Buttons[g703.ButtonForward] = g703.Binding{Kind: g703.KindNone}
	out, err := o.Save(e)
	if err != nil {
		t.Fatal(err)
	}
	if !out.Written || out.DefaultsSaved {
		t.Errorf("written %v, defaults saved %v", out.Written, out.DefaultsSaved)
	}
	s, _, err := mouse.LoadDefaults(o.Dir)
	if err != nil || !bytes.Equal(s.Sectors[1], file(t, "sector-0001.bin")) {
		t.Fatalf("the defaults are no longer the backup: %v", err)
	}
}

func TestImportRefusals(t *testing.T) {
	cases := []struct {
		name   string
		set    func(t *testing.T, fm *hidpp.FakeMouse, o *mouse.Owner) ([]byte, uint16)
		want   error
		saying string
	}{
		{"defaults exist", func(t *testing.T, fm *hidpp.FakeMouse, o *mouse.Owner) ([]byte, uint16) {
			saveMeasured(t, o)
			return file(t, "sector-0001.bin"), 0
		}, nil, "defaults"},
		{"a bad CRC", func(t *testing.T, fm *hidpp.FakeMouse, o *mouse.Owner) ([]byte, uint16) {
			b := file(t, "sector-0001.bin")
			b[50] ^= 0x01
			return b, 0
		}, g703.ErrCRC, ""},
		{"254 bytes", func(t *testing.T, fm *hidpp.FakeMouse, o *mouse.Owner) ([]byte, uint16) {
			return file(t, "sector-0001.bin")[:254], 0
		}, g703.ErrSize, ""},
		{"a DPI byte differs", func(t *testing.T, fm *hidpp.FakeMouse, o *mouse.Owner) ([]byte, uint16) {
			return withSector(file(t, "sector-0001.bin"), 3, 0xc2), 0
		}, nil, "offset 3"},
		{"a sector not enabled", func(t *testing.T, fm *hidpp.FakeMouse, o *mouse.Owner) ([]byte, uint16) {
			fm.Sectors[2] = bytes.Clone(fm.Sectors[1])
			return file(t, "sector-0001.bin"), 2
		}, nil, "0002"},
		{"off", func(t *testing.T, fm *hidpp.FakeMouse, o *mouse.Owner) ([]byte, uint16) {
			fm.Off = true
			return file(t, "sector-0001.bin"), 0
		}, mouse.ErrNotFound, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fm := todaysMouse(t)
			o := mousetest.Owner(t, fm)
			b, n := c.set(t, fm, o)
			_, before, _ := mouse.LoadDefaults(o.Dir)
			_, err := o.ImportDefaults(b, n, backupTaken)
			if err == nil {
				t.Fatal("no error")
			}
			if c.want != nil && !errors.Is(err, c.want) {
				t.Fatalf("%v, want %v", err, c.want)
			}
			if !strings.Contains(err.Error(), c.saying) {
				t.Fatalf("%v does not say %q", err, c.saying)
			}
			if _, after, _ := mouse.LoadDefaults(o.Dir); after != before {
				t.Fatal("the defaults changed")
			}
			if w := fm.Writes(); len(w) != 0 {
				t.Fatalf("%d write requests", len(w))
			}
		})
	}
}
