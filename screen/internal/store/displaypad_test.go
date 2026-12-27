// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"errors"
	"image/color"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/picture"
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
	data, err := os.ReadFile(filepath.Join(dir, "devices", "displaypad", "profiles", "sc.toml"))
	if err != nil || !strings.HasPrefix(string(data), layout.Header) {
		t.Fatalf("file %q, %v", data, err)
	}
	pad, err := layout.LoadPad(dir, nil)
	if err != nil || len(pad.Buttons["sc.toml"]) != 1 {
		t.Fatalf("loaded %+v, %v", pad, err)
	}
	if _, err := SavePadButtons(dir, "sc.toml", PadButtonsVersion(f), nil); !errors.Is(err, ErrChanged) {
		t.Fatalf("a save from an old version: %v, want ErrChanged", err)
	}
	saved, _ := PadFile(dir, "sc.toml")
	if _, err := SavePadButtons(dir, "sc.toml", PadButtonsVersion(saved), []layout.PadButton{{Position: 12, Action: []string{"N"}}}); err == nil {
		t.Fatal("position 12 was saved")
	}
	if again, _ := os.ReadFile(filepath.Join(dir, "devices", "displaypad", "profiles", "sc.toml")); string(again) != string(data) {
		t.Fatal("a refused save changed the file")
	}
}

func TestATitleThatDoesNotFitOnTheDisplayPad(t *testing.T) {
	const rel = "devices/displaypad/profiles/sc.toml"
	long, at := strings.Repeat("W", 40), 0.4
	button := func(position int, title string) layout.PadButton {
		return layout.PadButton{Position: position, Title: title, Action: []string{"N"}}
	}
	placed := button(1, "Speed\n"+strings.Repeat("W", 10))
	placed.TitleX, placed.TitleY = &at, &at
	value := button(3, long)
	value.Plugin, value.PluginValue = "sc", "speed"
	saves := map[string]func(dir, base string, buttons []layout.PadButton) error{
		"alone": func(dir, base string, buttons []layout.PadButton) error {
			_, err := SavePadButtons(dir, "sc.toml", base, buttons)
			return err
		},
		"together": func(dir, base string, buttons []layout.PadButton) error {
			_, err := SaveSides(dir, []Side{{Pad: "sc.toml", Base: base, PadButtons: buttons}})
			return err
		},
	}
	for how, save := range saves {
		for name, wrong := range map[string]layout.PadButton{"one line": button(1, long), "a value": button(1, "Speed\n"+long), "a name": button(1, long+"\n85%"), "two lines at a place": placed} {
			dir := t.TempDir()
			err := save(dir, PadButtonsVersion(&layout.PadFile{}), []layout.PadButton{button(0, "Gear"), wrong})
			var be *ButtonError
			if !errors.As(err, &be) || be.Page != 1 || be.Position != 1 || be.Err.Field != "title" || !errors.Is(err, picture.ErrTitleTooLong) {
				t.Errorf("%s, %s: %v", how, name, err)
			}
			if files := snapshot(t, dir); len(files) != 0 {
				t.Errorf("%s, %s: a refused save wrote %v", how, name, keys(files))
			}
		}

		dir := folder(t, map[string]string{rel: "[[button]]\nposition = 2\ntitle = \"" + long + "\"\naction = [\"N\"]\n"})
		f, err := PadFile(dir, "sc.toml")
		if err != nil {
			t.Fatal(err)
		}
		if err := save(dir, PadButtonsVersion(f), []layout.PadButton{button(0, "Gear"), button(5, long), button(6, "Speed\n163 m/s"), value}); err != nil {
			t.Errorf("%s: beside a title the file already had: %v", how, err)
		}

		hidden := folder(t, map[string]string{rel: "[[button]]\nposition = 3\ntitle = \"" + long + "\"\nplugin = \"sc\"\nplugin_value = \"speed\"\n"})
		if f, err = PadFile(hidden, "sc.toml"); err != nil {
			t.Fatal(err)
		}
		var be *ButtonError
		if err := save(hidden, PadButtonsVersion(f), []layout.PadButton{button(3, long)}); !errors.As(err, &be) || be.Position != 3 {
			t.Errorf("%s: a title that a value hid before: %v", how, err)
		}
	}
}

func TestATextIsMeasuredAgainWhenItMovesOntoTheKey(t *testing.T) {
	dir := folder(t, map[string]string{"devices/displaypad/profiles/sc.toml": "[[button]]\nposition = 1\ntitle = \"Countermeasures\"\ntitle_x = 0.4\ntitle_y = 0.4\naction = [\"N\"]\n"})
	f, err := PadFile(dir, "sc.toml")
	if err != nil {
		t.Fatal(err)
	}
	base, moved := PadButtonsVersion(f), f.Buttons[0]
	moved.TitleX = new(0.5)
	if _, err := SavePadButtons(dir, "sc.toml", base, []layout.PadButton{moved}); err != nil {
		t.Fatalf("in the earlier drawing: %v", err)
	}
	moved.TitleOnKey = true
	f.Buttons[0] = moved
	f.Buttons[0].TitleOnKey = false
	if _, err := SavePadButtons(dir, "sc.toml", PadButtonsVersion(f), []layout.PadButton{moved}); !errors.Is(err, picture.ErrTitleTooLong) {
		t.Errorf("on the key: %v", err)
	}
	moved.Title = "Flares"
	if _, err := SavePadButtons(dir, "sc.toml", PadButtonsVersion(f), []layout.PadButton{moved}); err != nil {
		t.Errorf("a short text on the key: %v", err)
	}
	if f, err = PadFile(dir, "sc.toml"); err != nil || !f.Buttons[0].TitleOnKey {
		t.Errorf("saved: %+v, %v", f, err)
	}
}

func TestSavePadButtonsRefusesOtherNames(t *testing.T) {
	for _, name := range []string{"", "../sc.toml", "a/b.toml", "sc.txt", `c:\x.toml`} {
		if _, err := SavePadButtons(t.TempDir(), name, "", nil); err == nil {
			t.Errorf("%q was taken as a file of devices/displaypad/profiles/", name)
		}
	}
}

func TestSavePadSettingsKeepsButtons(t *testing.T) {
	dir := t.TempDir()
	if _, err := SavePadButtons(dir, "settings.toml", PadButtonsVersion(&layout.PadFile{}), []layout.PadButton{{Position: 0, Action: []string{"A"}}}); err != nil {
		t.Fatal(err)
	}
	rel, err := ImportPicture(dir, writeSrc(t, "Lock.png", pngBytes(t, color.NRGBA{R: 9, A: 255})), "lock")
	if err != nil || rel != "media/pictures/lock.png" {
		t.Fatalf("import: %q, %v", rel, err)
	}
	pct := 70
	zoom, x, y := 2.5, 0.25, 0.75
	if _, err := SavePadSettings(dir, &pct, &PadLock{Picture: rel, Zoom: &zoom, X: &x, Y: &y}); err != nil {
		t.Fatal(err)
	}
	pad, err := layout.LoadPad(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if pad.Brightness != 70 || filepath.Base(pad.LockPicture) != "lock.png" || len(pad.Buttons["settings.toml"]) != 1 {
		t.Fatalf("pad %+v", pad)
	}
	if want := (picture.Crop{Zoom: 2.5, At: picture.Place{X: 0.25, Y: 0.75, Set: true}}); pad.LockCrop != want {
		t.Fatalf("lock crop %+v, want %+v", pad.LockCrop, want)
	}
	if _, err := SavePadSettings(dir, nil, &PadLock{}); err != nil {
		t.Fatal(err)
	}
	if pad, _ = layout.LoadPad(dir, nil); pad.Brightness != 70 || pad.LockPicture != "" || pad.LockCrop != (picture.Crop{}) {
		t.Fatalf("after removing the lock picture: %+v", pad)
	}
	bad := 101
	if _, err := SavePadSettings(dir, &bad, nil); err == nil {
		t.Fatal("brightness 101 was saved")
	}
	if _, err := SavePadSettings(dir, nil, &PadLock{Picture: "media/pictures/gone.png"}); err == nil {
		t.Fatal("a picture that is not there was saved")
	}
	for name, lock := range map[string]PadLock{
		"zoom below Fit":  {Picture: rel, Zoom: ptr(0.5)},
		"x alone":         {Picture: rel, X: ptr(0.5)},
		"without picture": {Zoom: ptr(2.0)},
	} {
		if _, err := SavePadSettings(dir, nil, &lock); err == nil {
			t.Errorf("%s was saved", name)
		}
	}
}

func ptr(v float64) *float64 { return &v }

func TestPadSettingsBesideAGameProfileCalledSettings(t *testing.T) {
	const settingsRel, buttonsRel = "devices/displaypad/settings.toml", "devices/displaypad/profiles/settings.toml"
	dir := gameFolder(t, map[string]string{"profiles/settings.toml": "name = \"Settings\"\nprogram = \"settings.exe\"\norder = 1\n"})
	pct := 40
	if _, err := SavePadSettings(dir, &pct, nil); err != nil {
		t.Fatal(err)
	}
	settings := snapshot(t, dir)[settingsRel]
	if !strings.Contains(settings, "brightness = 40") {
		t.Fatalf("%s = %q", settingsRel, settings)
	}
	buttons := []layout.PadButton{{Position: 0, Title: "Mine", Action: []string{"A"}}}
	if _, err := SavePadButtons(dir, "settings.toml", PadButtonsVersion(&layout.PadFile{}), buttons); err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, dir)
	saved := before[buttonsRel]
	if before[settingsRel] != settings || !strings.Contains(saved, "Mine") || strings.Contains(saved, "brightness") {
		t.Fatalf("after saving the buttons: settings %q, buttons %q", before[settingsRel], saved)
	}
	dark := 0
	if _, err := SavePadSettings(dir, &dark, nil); err != nil {
		t.Fatal(err)
	}
	if after := snapshot(t, dir); after[buttonsRel] != saved || !strings.Contains(after[settingsRel], "brightness = 0") {
		t.Fatalf("after saving the settings: settings %q, buttons %q", after[settingsRel], after[buttonsRel])
	}
	if _, err := SavePadSettings(dir, &pct, nil); err != nil {
		t.Fatal(err)
	}

	remove := func(o DeleteOpts) map[string]string {
		t.Helper()
		if _, err := DeleteGame(dir, "profiles/settings.toml", fileVersion(t, dir, "profiles/settings.toml"), o); err != nil {
			t.Fatal(err)
		}
		after := snapshot(t, dir)
		if _, there := after[buttonsRel]; there || after[settingsRel] != settings {
			t.Errorf("after the delete with %+v: settings %q, buttons there %v", o, after[settingsRel], there)
		}
		pad, err := layout.LoadPad(dir, nil)
		if err != nil || pad.Brightness != 40 || len(pad.Buttons["settings.toml"]) != 0 {
			t.Errorf("after the delete with %+v: %+v, %v", o, pad, err)
		}
		return after
	}
	if got := remove(DeleteOpts{})["backup/deleted/settings/"+buttonsRel]; got != saved {
		t.Errorf("kept buttons = %q, want %q", got, saved)
	}
	if _, _, err := LoadKept(dir, "settings", false); err != nil {
		t.Fatal(err)
	}
	if after := snapshot(t, dir); !reflect.DeepEqual(after, before) {
		t.Errorf("after the load: %v\nbefore the delete: %v", keys(after), keys(before))
	}
	remove(DeleteOpts{Files: true})
}

func TestSavePadSettingsKeepsWhatIsNotAsked(t *testing.T) {
	const file = "devices/displaypad/settings.toml"
	hand := "brightness = 10\nlock_picture = \"media/pictures/new.png\"\nlock_picture_zoom = 2.0\n"
	dir := folder(t, map[string]string{file: hand, "media/pictures/new.png": string(pngBytes(t, color.NRGBA{A: 255})), "media/pictures/other.png": string(pngBytes(t, color.NRGBA{A: 255}))})
	saved := func() string { return strings.ReplaceAll(snapshot(t, dir)[file], "\r", "") }
	pct := 33
	if _, err := SavePadSettings(dir, &pct, nil); err != nil {
		t.Fatal(err)
	}
	if got := saved(); !strings.Contains(got, "brightness = 33\n") || !strings.Contains(got, "lock_picture = \"media/pictures/new.png\"\n") || !strings.Contains(got, "lock_picture_zoom = 2.0\n") {
		t.Errorf("after the brightness alone:\n%s", got)
	}
	if _, err := SavePadSettings(dir, nil, &PadLock{Picture: "media/pictures/other.png"}); err != nil {
		t.Fatal(err)
	}
	if got := saved(); !strings.Contains(got, "brightness = 33\n") || !strings.Contains(got, "other.png") || strings.Contains(got, "zoom") {
		t.Errorf("after the lock picture alone:\n%s", got)
	}
}

func TestSavePadSettingsRefusesAnUnknownKey(t *testing.T) {
	hand := "brightness = 10\n[[button]]\nposition = 0\naction = [\"A\"]\n"
	dir := folder(t, map[string]string{"devices/displaypad/settings.toml": hand})
	if _, err := PadSettings(dir); err == nil || !strings.Contains(err.Error(), "devices/displaypad/settings.toml: unknown key(s): button") {
		t.Errorf("PadSettings: %v", err)
	}
	pct := 40
	if _, err := SavePadSettings(dir, &pct, nil); err == nil {
		t.Error("the settings were saved over a file with a button")
	}
	if got := snapshot(t, dir); len(got) != 1 || got["devices/displaypad/settings.toml"] != hand {
		t.Errorf("a refused save changed the folder: %v", got)
	}
}

func TestSavePadSettingsBacksUpAHandEdit(t *testing.T) {
	const hand = "# mine\nbrightness = 10\n"
	dir := folder(t, map[string]string{"devices/displaypad/settings.toml": hand})
	pct := 40
	res, err := SavePadSettings(dir, &pct, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Backups) != 1 || !strings.HasPrefix(res.Backups[0], "backup/changed/devices-displaypad-settings-") || snapshot(t, dir)[res.Backups[0]] != hand {
		t.Errorf("backups %v, want the file as it was", res.Backups)
	}
	if res, err = SavePadSettings(dir, nil, &PadLock{}); err != nil || len(res.Backups) != 0 {
		t.Errorf("a save over Commander's own file: %+v, %v", res, err)
	}
}
