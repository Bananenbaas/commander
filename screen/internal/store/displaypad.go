// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/picture"
)

func padRel(name string) (string, error) {
	return profileRel(layout.PadProfilesFolder, name)
}

func profileRel(folder, name string) (string, error) {
	if name == "" || name != filepath.Base(name) || strings.ContainsAny(name, `/\:`) || !strings.EqualFold(filepath.Ext(name), ".toml") {
		return "", fmt.Errorf("%q is not a file of %s/", name, folder)
	}
	return folder + "/" + strings.ToLower(name), nil
}

func PadFile(dir, name string) (*layout.PadFile, error) {
	rel, err := padRel(name)
	if err != nil {
		return nil, err
	}
	f, _, err := readPad(dir, rel)
	return f, err
}

func readPad(dir, rel string) (*layout.PadFile, []byte, error) {
	data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
	if errors.Is(err, fs.ErrNotExist) {
		return &layout.PadFile{}, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	f, err := layout.DecodePadFile(data)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", rel, err)
	}
	return f, data, nil
}

func PadButtonsVersion(f *layout.PadFile) string {
	data, err := (&layout.PadFile{Buttons: f.Buttons}).Encode()
	if err != nil {
		return Version([]byte("unencodable: " + err.Error()))
	}
	return Version(data)
}

func SavePadButtons(dir, name, base string, buttons []layout.PadButton) (Result, error) {
	rel, err := padRel(name)
	if err != nil {
		return Result{}, err
	}
	saveMu.Lock()
	defer saveMu.Unlock()
	abs, err := filepath.Abs(dir)
	if err != nil {
		return Result{}, err
	}
	f, old, err := readPad(abs, rel)
	if err != nil {
		return Result{}, otherFile(err)
	}
	if PadButtonsVersion(f) != base {
		return Result{}, ErrChanged
	}
	data, err := withPadButtons(abs, f, buttons)
	if err != nil {
		return Result{}, err
	}
	return savePad(abs, Write{Rel: rel, Data: data, had: had(old)}, PadButtonsVersion(f))
}

type padTitle struct {
	text, size, font                         string
	placed, onKey, free, symbol, pictureText bool
}

func padTitleOf(b layout.PadButton) (title padTitle, shown bool) {
	title = padTitle{
		pictureText: b.PictureText, text: b.Title, size: b.TitleSize, font: b.Font, placed: b.TitleX != nil, onKey: b.TitleOnKey,
		free: b.Frame != nil && !*b.Frame, symbol: b.Symbol != "",
	}
	return title, (b.Picture == "" || b.PictureText) && b.Plugin == "" && !b.HideTitle
}

func checkPadButtons(dir string, had []layout.FileButton, buttons []layout.PadButton) error {
	for _, b := range buttons {
		err := layout.CheckFiles(b.File(), had...)
		if err == nil {
			err = layout.CheckPadButton(dir, b)
		}
		if err != nil {
			return buttonError(b.File(), err)
		}
	}
	return nil
}

func withPadButtons(dir string, f *layout.PadFile, buttons []layout.PadButton) ([]byte, error) {
	saved := make([]layout.FileButton, len(f.Buttons))
	for i, b := range f.Buttons {
		saved[i] = b.File()
	}
	if err := checkPadButtons(dir, saved, buttons); err != nil {
		return nil, err
	}
	before, had := map[int]padTitle{}, map[padTitle]int{}
	for _, b := range f.Buttons {
		if title, shown := padTitleOf(b); shown {
			before[b.Position] = title
			had[title]++
		}
	}
	stays := func(b layout.PadButton, title padTitle) bool {
		was, there := before[b.Position]
		return there && was == title
	}
	for _, b := range buttons {
		if title, shown := padTitleOf(b); shown && stays(b, title) {
			had[title]--
		}
	}
	for _, b := range buttons {
		title, shown := padTitleOf(b)
		if !shown || stays(b, title) {
			continue
		}
		if had[title] > 0 {
			had[title]--
			continue
		}
		built, err := layout.PreviewButton(dir, b.File(), saved...)
		if err != nil {
			continue
		}
		if ok, err := picture.TitleFits(built.Style(nil).OnPad()); err == nil && !ok {
			return nil, &ButtonError{Page: 1, Position: b.Position, Err: &layout.FieldError{Field: "title", Step: -1, Err: picture.ErrTitleTooLong}}
		}
	}
	f.Buttons = buttons
	return f.Encode()
}

func PadSettings(dir string) (*layout.PadSettings, error) {
	f, _, err := readPadSettings(dir)
	return f, err
}

func readPadSettings(dir string) (*layout.PadSettings, []byte, error) {
	data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(layout.PadSettingsFile)))
	if errors.Is(err, fs.ErrNotExist) {
		return &layout.PadSettings{}, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	f, err := layout.DecodePadSettings(data)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", layout.PadSettingsFile, err)
	}
	return f, data, nil
}

const padSettingsTries = 3

func SavePadSettings(dir string, brightness *int, lock *PadLock) (Result, error) {
	if brightness != nil && (*brightness < 0 || *brightness > 100) {
		return Result{}, fmt.Errorf("the brightness is 0 to 100, not %d", *brightness)
	}
	saveMu.Lock()
	defer saveMu.Unlock()
	abs, err := filepath.Abs(dir)
	if err != nil {
		return Result{}, err
	}
	for try := 1; ; try++ {
		res, err := changePadSettings(abs, brightness, lock)
		if !errors.Is(err, ErrChanged) || try == padSettingsTries {
			return res, err
		}
	}
}

func changePadSettings(abs string, brightness *int, lock *PadLock) (Result, error) {
	f, old, err := readPadSettings(abs)
	if err != nil {
		return Result{}, otherFile(err)
	}
	if brightness != nil {
		v := int64(*brightness)
		f.Brightness = &v
	}
	if lock != nil {
		if lock.Picture != f.LockPicture {
			if err := layout.CheckInside("picture", lock.Picture); err != nil {
				return Result{}, err
			}
		}
		f.LockPicture = lock.Picture
		f.LockPictureZoom, f.LockPictureX, f.LockPictureY = lock.Zoom, lock.X, lock.Y
	}
	data, err := f.Encode()
	if err != nil {
		return Result{}, err
	}
	return savePad(abs, Write{Rel: layout.PadSettingsFile, Data: data, had: had(old)}, Version(data))
}

type PadLock struct {
	Picture    string
	Zoom, X, Y *float64
}

func savePad(abs string, wr Write, version string) (Result, error) {
	writes := []Write{wr}
	if _, err := layout.LoadPad(abs, asFiles(writes)); err != nil {
		return Result{}, otherFile(err)
	}
	res := Result{Change: Reload}
	if err := commit(abs, writes, &res); err != nil {
		return res, err
	}
	res.Version = version
	return res, nil
}

func padLossless(data []byte) bool {
	f, err := layout.DecodePadFile(data)
	if err != nil {
		return false
	}
	out, err := f.Encode()
	return err == nil && string(out) == string(data)
}

func padSettingsLossless(data []byte) bool {
	f, err := layout.DecodePadSettings(data)
	if err != nil {
		return false
	}
	out, err := f.Encode()
	return err == nil && string(out) == string(data)
}
