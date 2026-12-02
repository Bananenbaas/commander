// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"errors"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/layout"
)

func TestSavePadButtons(t *testing.T) {
	dir := t.TempDir()
	f, err := PadFile(dir, "sc.toml")
	if err != nil || len(f.Buttons) != 0 {
		t.Fatalf("a file that is not there: %+v, %v", f, err)
	}
	buttons := []layout.PadButton{{Position: 6, Title: "Gear", Action: []string{"N"}}}
	res, err := SavePadButtons(dir, "sc.toml", PadButtonsVersion(f), buttons)
	if err != nil {
		t.Fatal(err)
	}
	if res.Change != Reload || !res.Written || res.Version == "" {
		t.Fatalf("result %+v", res)
	}
	data, err := os.ReadFile(filepath.Join(dir, "displaypad", "sc.toml"))
	if err != nil || !strings.HasPrefix(string(data), layout.Header) {
		t.Fatalf("file %q, %v", data, err)
	}
	pad, err := layout.LoadPad(dir, nil)
	if err != nil || len(pad.Buttons["sc.toml"]) != 1 {
		t.Fatalf("loaded %+v, %v", pad, err)
	}
	// An old version is refused.
	if _, err := SavePadButtons(dir, "sc.toml", PadButtonsVersion(f), nil); !errors.Is(err, ErrChanged) {
		t.Fatalf("a save from an old version: %v, want ErrChanged", err)
	}
	// A button that does not load writes nothing.
	saved, _ := PadFile(dir, "sc.toml")
	if _, err := SavePadButtons(dir, "sc.toml", PadButtonsVersion(saved), []layout.PadButton{{Position: 12, Action: []string{"N"}}}); err == nil {
		t.Fatal("position 12 was saved")
	}
	if again, _ := os.ReadFile(filepath.Join(dir, "displaypad", "sc.toml")); string(again) != string(data) {
		t.Fatal("a refused save changed the file")
	}
}

func TestSavePadButtonsRefusesOtherNames(t *testing.T) {
	for _, name := range []string{"", "../sc.toml", "a/b.toml", "sc.txt", `c:\x.toml`} {
		if _, err := SavePadButtons(t.TempDir(), name, "", nil); err == nil {
			t.Errorf("%q was taken as a file of displaypad/", name)
		}
	}
}

func TestSavePadSettingsKeepsButtons(t *testing.T) {
	dir := t.TempDir()
	if _, err := SavePadButtons(dir, "settings.toml", PadButtonsVersion(&layout.PadFile{}), []layout.PadButton{{Position: 0, Action: []string{"A"}}}); err != nil {
		t.Fatal(err)
	}
	rel, err := ImportPicture(dir, writeSrc(t, "Lock.png", pngBytes(t, color.NRGBA{R: 9, A: 255})), "lock")
	if err != nil || rel != "displaypad/lock.png" {
		t.Fatalf("import: %q, %v", rel, err)
	}
	pct := 70
	if _, err := SavePadSettings(dir, &pct, rel); err != nil {
		t.Fatal(err)
	}
	pad, err := layout.LoadPad(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if pad.Brightness != 70 || filepath.Base(pad.LockPicture) != "lock.png" || len(pad.Buttons["settings.toml"]) != 1 {
		t.Fatalf("pad %+v", pad)
	}
	if _, err := SavePadSettings(dir, nil, ""); err != nil {
		t.Fatal(err)
	}
	if pad, _ = layout.LoadPad(dir, nil); pad.Brightness != -1 || pad.LockPicture != "" {
		t.Fatalf("after removing the settings: %+v", pad)
	}
	bad := 101
	if _, err := SavePadSettings(dir, &bad, ""); err == nil {
		t.Fatal("brightness 101 was saved")
	}
	if _, err := SavePadSettings(dir, nil, "displaypad/gone.png"); err == nil {
		t.Fatal("a picture that is not there was saved")
	}
}
