// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/layout"
)

const padRelSC = "devices/displaypad/profiles/sc.toml"

type severalOn struct {
	rel  string
	open func(t *testing.T, dir string) (save func(color string) (Result, error))
}

func severalDevices() map[string]severalOn {
	return map[string]severalOn{
		"KB7": {scRel, func(t *testing.T, dir string) func(string) (Result, error) {
			buttons, base := buttonsOf(t, dir, scRel)
			return func(color string) (Result, error) {
				for i := range buttons {
					buttons[i].Color = color
				}
				return SaveButtons(dir, 1, base, buttons)
			}
		}},
		"DisplayPad": {padRelSC, func(t *testing.T, dir string) func(string) (Result, error) {
			f, err := PadFile(dir, "sc.toml")
			if err != nil {
				t.Fatal(err)
			}
			base, buttons := PadButtonsVersion(f), append([]layout.PadButton(nil), f.Buttons...)
			return func(color string) (Result, error) {
				for i := range buttons {
					buttons[i].Color = color
				}
				return SavePadButtons(dir, "sc.toml", base, buttons)
			}
		}},
	}
}

func severalFolder(t *testing.T) string {
	t.Helper()
	files := perGame(map[string]string{"kb7-desk.toml": handDesk, "kb7-sc.toml": handSC})
	files[padRelSC] = "[[button]]\nposition = 0\ntitle = \"Gear\"\naction = [\"N\"]\n\n[[button]]\nposition = 1\ntitle = \"Boost\"\naction = [\"B\"]\n\n[[button]]\nposition = 4\ntitle = \"Hail\"\naction = [\"H\"]\n"
	return folder(t, files)
}

func TestSaveSeveralButtonsAtOnce(t *testing.T) {
	for name, on := range severalDevices() {
		dir := severalFolder(t)
		save := on.open(t, dir)
		written := 0
		orig := newSaveWriter
		t.Cleanup(func() { newSaveWriter = orig })
		newSaveWriter = func(dir string) *writer {
			w := newWriter(dir)
			next := w.writeFile
			w.writeFile = func(path string, data []byte) error {
				if filepath.Dir(path) == filepath.Dir(filepath.Join(dir, filepath.FromSlash(on.rel))) {
					written++
				}
				return next(path, data)
			}
			return w
		}
		if _, err := save("#3DDC84"); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		newSaveWriter = orig
		data := snapshot(t, dir)[on.rel]
		if got := strings.Count(data, `color = "#3DDC84"`); got != 3 || written != 1 {
			t.Errorf("%s: %d buttons have the color after %d writes, want 3 after 1:\n%s", name, got, written, data)
		}
	}
}

func TestSaveSeveralButtonsIsAllOrNone(t *testing.T) {
	broken := errors.New("disk full")
	edit := func(old, now string) func(*testing.T, string) {
		return func(t *testing.T, path string) {
			t.Helper()
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(data), old) {
				t.Fatalf("no %q in %s", old, data)
			}
			if err := os.WriteFile(path, []byte(strings.Replace(string(data), old, now, 1)), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	gone := func(t *testing.T, path string) {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		at := strings.LastIndex(string(data), "[[button]]")
		if err := os.WriteFile(path, data[:at], 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for how, c := range map[string]struct {
		meanwhile func(*testing.T, string)
		fails     bool
		color     string
		want      func(error) bool
	}{
		"one changed outside":           {edit(`"Boost"`, `"Afterburner"`), false, "#3DDC84", func(err error) bool { return errors.Is(err, ErrChanged) }},
		"one is gone":                   {gone, false, "#3DDC84", func(err error) bool { return errors.Is(err, ErrChanged) }},
		"the file can't be written":     {nil, true, "#3DDC84", func(err error) bool { return errors.Is(err, broken) }},
		"a color that isn't one at all": {nil, false, "red", func(err error) bool { var be *ButtonError; return errors.As(err, &be) }},
	} {
		for name, on := range severalDevices() {
			t.Run(how+", "+name, func(t *testing.T) {
				dir := severalFolder(t)
				save := on.open(t, dir)
				if c.meanwhile != nil {
					c.meanwhile(t, filepath.Join(dir, filepath.FromSlash(on.rel)))
				}
				if c.fails {
					orig := newSaveWriter
					t.Cleanup(func() { newSaveWriter = orig })
					newSaveWriter = func(dir string) *writer {
						w := newWriter(dir)
						w.writeFile = func(string, []byte) error { return broken }
						return w
					}
				}
				before := snapshot(t, dir)
				res, err := save(c.color)
				if !c.want(err) || res.Written {
					t.Errorf("err = %v, written %v", err, res.Written)
				}
				after := snapshot(t, dir)
				for rel, data := range before {
					if after[rel] != data {
						t.Errorf("a refused save changed %s:\n%s", rel, after[rel])
					}
				}
			})
		}
	}
}
