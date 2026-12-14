// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/g703"
	"github.com/Bananenbaas/commander/screen/internal/hidpp"
	"github.com/Bananenbaas/commander/screen/internal/mouse"
)

// TestMouseRefusalReasons: what a save or a restore of the G703 that
// failed says, per cause, with the product's name and with a name the user
// gave. A cause Commander cannot name keeps the text it always had.
func TestMouseRefusalReasons(t *testing.T) {
	report := &hidpp.Error{Feature: 15, Function: 5, Code: 5}
	pulled := fmt.Errorf("mouse: the default settings could not be saved, nothing was written: %w",
		fmt.Errorf("%w: hidpp: read sector 0002: device: keyboard disconnected", mouse.ErrNotFound))
	for _, c := range []struct {
		name          string
		restore       bool
		err           error
		code          string
		product, mine string
	}{
		{"save, the mouse went while its default settings were read", false, pulled, "notFound",
			"G703 not connected. Switch it on, or plug in its receiver.",
			"My board not connected. Switch it on, or plug in its receiver."},
		{"save, no answer while the default settings were read, found again after it", false,
			fmt.Errorf("mouse: the default settings could not be saved, nothing was written: %w", fmt.Errorf("hidpp: read sector 0002 at 0: %w", hidpp.ErrTimeout)), "failed",
			"Could not save. The reason is in the log.", "Could not save. The reason is in the log."},
		{"save, the default settings files cannot be written", false,
			fmt.Errorf("mouse: the default settings could not be saved, nothing was written: %w", fmt.Errorf("%w: directory.bin: %w", mouse.ErrDefaultsNotSaved, os.ErrPermission)), "defaultsNotSaved",
			"Could not save. Commander can't store the G703's default settings. Nothing has been changed.",
			"Could not save. Commander can't store My board's default settings. Nothing has been changed."},
		{"save, an error report before anything was written", false, report, "readBack",
			"Could not save. The G703 did not accept the changes. Nothing has been changed.",
			"Could not save. My board did not accept the changes. Nothing has been changed."},
		{"save, written but not selected", false, fmt.Errorf("%w: sector 0001: %w", mouse.ErrNotLoaded, report), "notLoaded",
			"The changes are saved on the G703, but the G703 isn't using them.",
			"The changes are saved on My board, but My board isn't using them."},
		{"save, a base of the wrong size", false, fmt.Errorf("mouse: what the edit started from: %w", g703.ErrSize), "failed",
			"Could not save. The reason is in the log.", "Could not save. The reason is in the log."},
		{"save, the mouse cannot be opened", false, fmt.Errorf("mouse: %w", os.ErrPermission), "failed",
			"Could not save. The reason is in the log.", "Could not save. The reason is in the log."},
		{"restore, the saved default settings cannot be read", true, fmt.Errorf("%w: sector-0001.bin has 3 bytes, not 255", mouse.ErrDefaultsUnreadable), "defaultsUnreadable",
			"Could not restore the default settings. Commander can't read the G703's saved default settings.",
			"Could not restore the default settings. Commander can't read My board's saved default settings."},
		{"restore, written but not selected", true, fmt.Errorf("%w: the mouse defaults were written: %w", mouse.ErrNotLoaded, report), "notLoaded",
			"The default settings are saved on the G703, but the G703 isn't using them.",
			"The default settings are saved on My board, but My board isn't using them."},
		{"restore, an error report", true, report, "failed",
			"Could not restore the default settings. The reason is in the log.", "Could not restore the default settings. The reason is in the log."},
		{"restore, unknown", true, errors.New("mouse: something else"), "failed",
			"Could not restore the default settings. The reason is in the log.", "Could not restore the default settings. The reason is in the log."},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, reg := mouseModuleService(t, writeFolder(t), false)
			answer := func() map[string]any {
				if c.restore {
					return s.refusal("restoreMouseDefaults", c.err, restoreRefusals, nil)
				}
				return s.refusalOf("saveMouse", saveRefusalCode(c.err), nil, nil)
			}
			m := answer()
			if m["refused"] != c.code || m["error"] != c.product {
				t.Errorf("product's name: %v %q, want %v %q", m["refused"], m["error"], c.code, c.product)
			}
			if err := reg.Rename("g703", "My board"); err != nil {
				t.Fatal(err)
			}
			if m = answer(); m["error"] != c.mine {
				t.Errorf("given name: %q, want %q", m["error"], c.mine)
			}
		})
	}
	// A given name in lower case stays as typed, also where the sentence
	// starts with it.
	s, reg := mouseModuleService(t, writeFolder(t), false)
	if err := reg.Rename("g703", "keys"); err != nil {
		t.Fatal(err)
	}
	if got := s.refusalOf("saveMouse", saveRefusalCode(mouse.ErrNotLoaded), nil, nil)["error"]; got != "The changes are saved on keys, but keys isn't using them." {
		t.Errorf("keys: %q", got)
	}
	if got := s.refusalOf("saveMouse", saveRefusalCode(mouse.ErrDefaultsNotSaved), nil, nil)["error"]; got != "Could not save. Commander can't store keys's default settings. Nothing has been changed." {
		t.Errorf("keys: %q", got)
	}
}

// failMouseFrom makes the fake mouse fm of o answer every request from the first
// one when says yes on, that one included, with a HID++ 2.0 error.
func failMouseFrom(o *mouse.Owner, fm *hidpp.FakeMouse, when func(req []byte) bool) {
	failing := false
	o.Open = func() (*hidpp.Device, error) {
		tr := fm.Transport()
		answer := tr.Answer
		tr.Answer = func(req []byte) [][]byte {
			if !failing && when(req) {
				failing = true
			}
			if failing {
				fm.Fail = map[int]byte{len(fm.Requests()): 0x05}
			}
			return answer(req)
		}
		return hidpp.New(tr, hidpp.MouseIndex), nil
	}
}

// onboardRequest reports whether req asks function fn of the onboard
// profiles of fm, for sector when it is not -1.
func onboardRequest(fm *hidpp.FakeMouse, req []byte, fn byte, sector int) bool {
	index := byte(slices.Index(fm.Features, hidpp.FeatureOnboardProfiles) + 1)
	return req[2] == index && req[3]>>4 == fn && (sector < 0 || int(req[4])<<8|int(req[5]) == sector)
}

// TestMouseCallsSayWhy: the saveMouse and restoreMouseDefaults calls answer
// the reasons of TestMouseRefusalReasons for a mouse that fails that way.
func TestMouseCallsSayWhy(t *testing.T) {
	const (
		fnSelect = 3
		fnRead   = 5
	)
	saveBack := func(t *testing.T, s *Service) map[string]any {
		p := profileOf(t, call(t, s, "mouse", `{"device":"g703"}`))
		setButton(p, 3, map[string]any{"kind": "key", "key": "ScrollLock"})
		return call(t, s, "saveMouse", saveMouseArgs(t, p))
	}

	t.Run("an error report before the write", func(t *testing.T) {
		s, fm, o := mouseService(t)
		p := profileOf(t, call(t, s, "mouse", `{"device":"g703"}`))
		setButton(p, 3, map[string]any{"kind": "key", "key": "ScrollLock"})
		failMouseFrom(o, fm, func(req []byte) bool { return onboardRequest(fm, req, fnRead, 0) })
		m := call(t, s, "saveMouse", saveMouseArgs(t, p))
		if m["refused"] != "readBack" || m["error"] != "Could not save. The G703 did not accept the changes. Nothing has been changed." {
			t.Fatalf("answer %v", m)
		}
		if w := fm.Writes(); len(w) != 0 {
			t.Fatalf("%d write requests", len(w))
		}
	})
	t.Run("written but not selected", func(t *testing.T) {
		s, fm, o := mouseService(t)
		p := profileOf(t, call(t, s, "mouse", `{"device":"g703"}`))
		setButton(p, 3, map[string]any{"kind": "key", "key": "ScrollLock"})
		failMouseFrom(o, fm, func(req []byte) bool { return onboardRequest(fm, req, fnSelect, -1) })
		m := call(t, s, "saveMouse", saveMouseArgs(t, p))
		if m["refused"] != "notLoaded" || m["error"] != "The changes are saved on the G703, but the G703 isn't using them." {
			t.Fatalf("answer %v", m)
		}
		if sum := sha256.Sum256(fm.Sectors[1]); hex.EncodeToString(sum[:]) != hashScrollOnBack {
			t.Fatal("sector 1 is not the one saved")
		}
	})
	t.Run("restore, the saved default settings damaged", func(t *testing.T) {
		s, fm, o := mouseService(t)
		if m := saveBack(t, s); m["ok"] != true {
			t.Fatalf("save %v", m)
		}
		if err := os.WriteFile(filepath.Join(mouse.DefaultsDir(o.Dir), "sector-0001.bin"), []byte{1, 2, 3}, 0o644); err != nil {
			t.Fatal(err)
		}
		before := len(fm.Writes())
		m := call(t, s, "restoreMouseDefaults", `{"device":"g703"}`)
		if m["refused"] != "defaultsUnreadable" || m["error"] != "Could not restore the default settings. Commander can't read the G703's saved default settings." {
			t.Fatalf("answer %v", m)
		}
		if len(fm.Writes()) != before {
			t.Fatal("the restore wrote to the mouse")
		}
	})
	t.Run("restore, written but not selected", func(t *testing.T) {
		s, fm, o := mouseService(t)
		if m := saveBack(t, s); m["ok"] != true {
			t.Fatalf("save %v", m)
		}
		failMouseFrom(o, fm, func(req []byte) bool { return onboardRequest(fm, req, fnSelect, -1) })
		m := call(t, s, "restoreMouseDefaults", `{"device":"g703"}`)
		if m["refused"] != "notLoaded" || m["error"] != "The default settings are saved on the G703, but the G703 isn't using them." {
			t.Fatalf("answer %v", m)
		}
	})
}
