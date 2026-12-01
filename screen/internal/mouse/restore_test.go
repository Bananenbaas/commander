// SPDX-License-Identifier: GPL-2.0-or-later

package mouse_test

import (
	"bytes"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/g703"
	"github.com/Bananenbaas/commander/screen/internal/hidpp"
	"github.com/Bananenbaas/commander/screen/internal/mouse"
	"github.com/Bananenbaas/commander/screen/internal/mouse/mousetest"
)

// saveMeasured saves the measured directory and sector 1 as the defaults
// of o's folder.
func saveMeasured(t *testing.T, o *mouse.Owner) {
	t.Helper()
	s := mouse.Snapshot{
		Directory: file(t, "sector-0000.bin"),
		Sectors:   map[uint16][]byte{1: file(t, "sector-0001.bin")},
	}
	if err := mouse.SaveDefaults(o.Dir, s, mouse.Info{Taken: time.Now(), Version: "test", Source: mouse.SourceMouse}); err != nil {
		t.Fatal(err)
	}
}

// scrollOnBack is sector 1 as the owner's mouse holds it since 2026-11-30.
func scrollOnBack(t *testing.T) []byte {
	t.Helper()
	p, err := g703.Parse(file(t, "sector-0001.bin"))
	if err != nil {
		t.Fatal(err)
	}
	if err := p.SetButton(g703.ButtonBack, scrollLock); err != nil {
		t.Fatal(err)
	}
	return p.Bytes()
}

func TestRestoreWritesWhatDiffers(t *testing.T) {
	fm := measured(t)
	o := mousetest.Owner(t, fm)
	e := readEdit(t, o)
	e.Buttons[g703.ButtonBack] = scrollLock
	if _, err := o.Save(e); err != nil {
		t.Fatal(err)
	}
	before := len(fm.Writes())
	lines := logs(o)
	got, err := o.RestoreDefaults()
	if err != nil {
		t.Fatal(err)
	}
	w := fm.Writes()[before:]
	if len(w) != 19 || count(w, fnStart) != 1 || w[18].Function != fnSelect {
		t.Fatalf("%d write requests, %d starts", len(w), count(w, fnStart))
	}
	if !bytes.Equal(fm.Sectors[1], file(t, "sector-0001.bin")) {
		t.Fatal("the mouse does not hold its defaults")
	}
	if !slices.Equal(got.Written, []uint16{1}) || len(got.Skipped) != 0 || got.DirectoryDiffers {
		t.Errorf("restored %+v", got)
	}
	if p := got.Reading.Profile; p == nil || p.Button(g703.ButtonBack).Button != g703.MouseBack {
		t.Error("the reading after the restore")
	}
	if !hasLine(lines(), "mouse: mouse defaults restored (sectors [1])") {
		t.Errorf("log %q", lines())
	}
	allClosed(t, fm)
}

func TestRestoreWritesNothingWhenEqual(t *testing.T) {
	fm := measured(t)
	o := mousetest.Owner(t, fm)
	saveMeasured(t, o)
	got, err := o.RestoreDefaults()
	if err != nil {
		t.Fatal(err)
	}
	w := fm.Writes()
	if len(w) != 1 || w[0].Function != fnSelect || w[0].Params[0] != 0x00 || w[0].Params[1] != 0x01 {
		t.Fatalf("write requests %+v, want the select of sector 1 alone", w)
	}
	if len(got.Written) != 0 {
		t.Errorf("written %v", got.Written)
	}
}

func TestRestoreRefusals(t *testing.T) {
	cases := []struct {
		name     string
		defaults bool
		set      func(fm *hidpp.FakeMouse, o *mouse.Owner)
		want     error
	}{
		{"no defaults", false, func(fm *hidpp.FakeMouse, o *mouse.Owner) {}, mouse.ErrNoDefaults},
		{"mode 2", true, func(fm *hidpp.FakeMouse, o *mouse.Owner) { fm.Mode = hidpp.ModeHost }, mouse.ErrGHub},
		{"lghub running", true, func(fm *hidpp.FakeMouse, o *mouse.Owner) {
			o.Running = func([]string) (map[string]bool, error) { return map[string]bool{"lghub.exe": true}, nil }
		}, mouse.ErrGHub},
		{"off", true, func(fm *hidpp.FakeMouse, o *mouse.Owner) { fm.Off = true }, mouse.ErrNotFound},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fm := measured(t)
			fm.Sectors[1] = scrollOnBack(t)
			o := mousetest.Owner(t, fm)
			if c.defaults {
				saveMeasured(t, o)
			}
			c.set(fm, o)
			if _, err := o.RestoreDefaults(); !errors.Is(err, c.want) {
				t.Fatalf("%v, want %v", err, c.want)
			}
			if w := fm.Writes(); len(w) != 0 {
				t.Fatalf("%d write requests", len(w))
			}
		})
	}
}

func TestRestoreOverAnUnreadableSector(t *testing.T) {
	fm := measured(t)
	o := mousetest.Owner(t, fm)
	saveMeasured(t, o)
	fm.Sectors[1][100] ^= 0x01
	if r, _ := o.Read(); r.Readable {
		t.Fatal("the damaged sector reads")
	}
	got, err := o.RestoreDefaults()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got.Written, []uint16{1}) || !bytes.Equal(fm.Sectors[1], file(t, "sector-0001.bin")) {
		t.Fatalf("written %v", got.Written)
	}
	if !got.Reading.Readable {
		t.Error("not readable after the restore")
	}
}

func TestRestoreLeavesTheDirectoryAlone(t *testing.T) {
	fm := measured(t)
	o := mousetest.Owner(t, fm)
	saveMeasured(t, o)
	fm.Sectors[0] = withSector(fm.Sectors[0], 6, 0x01) // sector 2 enabled
	fm.Sectors[2] = bytes.Clone(fm.Sectors[1])
	fm.Sectors[1] = scrollOnBack(t)
	dir := bytes.Clone(fm.Sectors[0])
	got, err := o.RestoreDefaults()
	if err != nil {
		t.Fatal(err)
	}
	if !got.DirectoryDiffers {
		t.Error("the changed directory was not noticed")
	}
	for _, r := range fm.Writes() {
		if r.Function == fnStart && r.Params[0] == 0x00 && r.Params[1] == 0x00 {
			t.Fatal("a write of sector 0000")
		}
	}
	if !bytes.Equal(fm.Sectors[0], dir) {
		t.Fatal("the directory changed")
	}
	if !bytes.Equal(fm.Sectors[1], file(t, "sector-0001.bin")) {
		t.Fatal("sector 1 was not restored")
	}
}

func TestRestoreSkipsADamagedSavedSector(t *testing.T) {
	fm := measured(t)
	fm.Sectors[1] = scrollOnBack(t)
	o := mousetest.Owner(t, fm)
	damaged := file(t, "sector-0001.bin")
	damaged[100] ^= 0x01
	s := mouse.Snapshot{Directory: file(t, "sector-0000.bin"), Sectors: map[uint16][]byte{1: damaged}}
	if err := mouse.SaveDefaults(o.Dir, s, mouse.Info{Taken: time.Now(), Source: mouse.SourceMouse}); err != nil {
		t.Fatal(err)
	}
	got, err := o.RestoreDefaults()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got.Skipped, []uint16{1}) || len(got.Written) != 0 {
		t.Fatalf("restored %+v", got)
	}
	if count(fm.Writes(), fnStart) != 0 {
		t.Fatal("a damaged sector was written")
	}
}

func TestRestoreReadBackDiffers(t *testing.T) {
	fm := measured(t)
	fm.Sectors[1] = scrollOnBack(t)
	o := mousetest.Owner(t, fm)
	saveMeasured(t, o)
	fm.Stored = func(sector uint16, data []byte) []byte {
		data[100] ^= 0x01
		return data
	}
	_, err := o.RestoreDefaults()
	if !errors.Is(err, mouse.ErrReadBack) {
		t.Fatalf("%v, want ErrReadBack", err)
	}
	if w := fm.Writes(); count(w, fnStart) != 2 || count(w, fnEnd) != 2 {
		t.Fatalf("%d starts, %d ends; want two write sequences", count(w, fnStart), count(w, fnEnd))
	}
}
