// SPDX-License-Identifier: GPL-2.0-or-later

package mouse_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/g703"
	"github.com/Bananenbaas/commander/screen/internal/hidpp"
	"github.com/Bananenbaas/commander/screen/internal/mouse"
	"github.com/Bananenbaas/commander/screen/internal/mouse/mousetest"
)

// failFrom gives every request of fm from the first one when says yes on,
// that one included, a HID++ 2.0 error with code.
func failFrom(o *mouse.Owner, fm *hidpp.FakeMouse, when func(req []byte) bool, code byte) {
	failing := false
	openWith(o, fm, func(req []byte) {
		if !failing && when(req) {
			failing = true
		}
		if failing {
			fm.Fail = map[int]byte{len(fm.Requests()): code}
		}
	})
}

// TestSaveSaysTheMouseDidNotLoadIt: a sector written and read back that the
// mouse does not select is ErrNotLoaded, with the outcome saying it was
// written.
func TestSaveSaysTheMouseDidNotLoadIt(t *testing.T) {
	fm := measured(t)
	o := mousetest.Owner(t, fm)
	e := readEdit(t, o)
	e.Buttons[g703.ButtonBack] = scrollLock
	onboard := onboardIndex(fm)
	failFrom(o, fm, func(req []byte) bool { return req[2] == onboard && req[3]>>4 == fnSelect }, 0x05)
	out, err := o.Save(e)
	if !errors.Is(err, mouse.ErrNotLoaded) || errors.Is(err, mouse.ErrReadBack) {
		t.Fatalf("error %v, want ErrNotLoaded", err)
	}
	if !out.Written || sum(fm.Sectors[1]) != hashScrollOnBack {
		t.Fatalf("written %v; the sector is not the one saved", out.Written)
	}
}

// TestSaveErrorReportBeforeTheWrite: an error report of the mouse before
// anything is written comes up as the mouse's *hidpp.Error, and nothing is
// written.
func TestSaveErrorReportBeforeTheWrite(t *testing.T) {
	fm := measured(t)
	o := mousetest.Owner(t, fm)
	e := readEdit(t, o)
	e.Buttons[g703.ButtonBack] = scrollLock
	onboard := onboardIndex(fm)
	failFrom(o, fm, func(req []byte) bool { return readOf(req, onboard, 0) }, 0x05)
	_, err := o.Save(e)
	var he *hidpp.Error
	if !errors.As(err, &he) || he.Legacy {
		t.Fatalf("error %v, want a HID++ 2.0 error", err)
	}
	for _, s := range []error{mouse.ErrNotFound, mouse.ErrReadBack, mouse.ErrNotLoaded, mouse.ErrDefaultsNotSaved} {
		if errors.Is(err, s) {
			t.Errorf("error %v is %v", err, s)
		}
	}
	if w := fm.Writes(); len(w) != 0 {
		t.Fatalf("%d write requests", len(w))
	}
}

// TestRestoreSaysTheDefaultsCannotBeRead: saved default settings that are
// damaged are ErrDefaultsUnreadable, and nothing is written.
func TestRestoreSaysTheDefaultsCannotBeRead(t *testing.T) {
	for name, damage := range map[string]func(dir string) error{
		"a short sector file": func(dir string) error {
			return os.WriteFile(filepath.Join(dir, "sector-0001.bin"), []byte{1, 2, 3}, 0o644)
		},
		"a sector file gone": func(dir string) error { return os.Remove(filepath.Join(dir, "sector-0001.bin")) },
		"defaults.toml broken": func(dir string) error {
			return os.WriteFile(filepath.Join(dir, "defaults.toml"), []byte("taken = \n"), 0o644)
		},
	} {
		t.Run(name, func(t *testing.T) {
			fm := measured(t)
			o := mousetest.Owner(t, fm)
			e := readEdit(t, o)
			e.Buttons[g703.ButtonBack] = scrollLock
			if _, err := o.Save(e); err != nil {
				t.Fatal(err)
			}
			if err := damage(mouse.DefaultsDir(o.Dir)); err != nil {
				t.Fatal(err)
			}
			before := len(fm.Writes())
			_, err := o.RestoreDefaults()
			if !errors.Is(err, mouse.ErrDefaultsUnreadable) {
				t.Fatalf("error %v, want ErrDefaultsUnreadable", err)
			}
			if w := fm.Writes(); len(w) != before {
				t.Fatalf("%d write requests", len(w)-before)
			}
		})
	}
}

// TestRestoreSaysTheMouseDidNotLoadIt: default settings written back that
// the mouse does not select are ErrNotLoaded.
func TestRestoreSaysTheMouseDidNotLoadIt(t *testing.T) {
	fm := measured(t)
	o := mousetest.Owner(t, fm)
	e := readEdit(t, o)
	e.Buttons[g703.ButtonBack] = scrollLock
	if _, err := o.Save(e); err != nil {
		t.Fatal(err)
	}
	onboard := onboardIndex(fm)
	failFrom(o, fm, func(req []byte) bool { return req[2] == onboard && req[3]>>4 == fnSelect }, 0x05)
	res, err := o.RestoreDefaults()
	if !errors.Is(err, mouse.ErrNotLoaded) || len(res.Written) != 1 {
		t.Fatalf("error %v, written %v; want ErrNotLoaded after sector 1", err, res.Written)
	}
	if !bytes.Equal(fm.Sectors[1], file(t, "sector-0001.bin")) {
		t.Fatal("the default settings are not in the mouse")
	}
}
