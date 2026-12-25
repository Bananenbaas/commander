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
	if name == "" || name != filepath.Base(name) || strings.ContainsAny(name, `/\:`) || !strings.EqualFold(filepath.Ext(name), ".toml") {
		return "", fmt.Errorf("%q is not a file of %s/", name, layout.PadProfilesFolder)
	}
	return layout.PadProfilesFolder + "/" + strings.ToLower(name), nil
}

func PadFile(dir, name string) (*layout.PadFile, error) {
	rel, err := padRel(name)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
	if errors.Is(err, fs.ErrNotExist) {
		return &layout.PadFile{}, nil
	}
	if err != nil {
		return nil, err
	}
	f, err := layout.DecodePadFile(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", rel, err)
	}
	return f, nil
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
	f, err := PadFile(abs, name)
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
	return savePad(abs, rel, data, PadButtonsVersion(f))
}

type padTitle struct {
	text, size, font string
	placed           bool
}

func padTitleOf(b layout.PadButton) (title padTitle, shown bool) {
	return padTitle{b.Title, b.TitleSize, b.Font, b.TitleX != nil}, b.Picture == "" && b.Plugin == ""
}

func withPadButtons(dir string, f *layout.PadFile, buttons []layout.PadButton) ([]byte, error) {
	had := map[padTitle]bool{}
	for _, b := range f.Buttons {
		if title, shown := padTitleOf(b); shown {
			had[title] = true
		}
	}
	for _, b := range buttons {
		if title, shown := padTitleOf(b); !shown || had[title] {
			continue
		}
		built, err := layout.PreviewButton(dir, b.File())
		if err != nil {
			continue
		}
		if ok, err := picture.TitleFits(built.Style(nil)); err == nil && !ok {
			return nil, &ButtonError{Page: 1, Position: b.Position, Err: &layout.FieldError{Field: "title", Step: -1, Err: picture.ErrTitleTooLong}}
		}
	}
	f.Buttons = buttons
	return f.Encode()
}

func PadSettings(dir string) (*layout.PadSettings, error) {
	data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(layout.PadSettingsFile)))
	if errors.Is(err, fs.ErrNotExist) {
		return &layout.PadSettings{}, nil
	}
	if err != nil {
		return nil, err
	}
	f, err := layout.DecodePadSettings(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", layout.PadSettingsFile, err)
	}
	return f, nil
}

func SavePadSettings(dir string, brightness *int, lock PadLock) (Result, error) {
	if brightness != nil && (*brightness < 0 || *brightness > 100) {
		return Result{}, fmt.Errorf("the brightness is 0 to 100, not %d", *brightness)
	}
	saveMu.Lock()
	defer saveMu.Unlock()
	abs, err := filepath.Abs(dir)
	if err != nil {
		return Result{}, err
	}
	f, err := PadSettings(abs)
	if err != nil {
		return Result{}, otherFile(err)
	}
	f.Brightness = nil
	if brightness != nil {
		v := int64(*brightness)
		f.Brightness = &v
	}
	f.LockPicture = lock.Picture
	f.LockPictureZoom, f.LockPictureX, f.LockPictureY = lock.Zoom, lock.X, lock.Y
	data, err := f.Encode()
	if err != nil {
		return Result{}, err
	}
	return savePad(abs, layout.PadSettingsFile, data, Version(data))
}

type PadLock struct {
	Picture    string
	Zoom, X, Y *float64
}

func savePad(abs, rel string, data []byte, version string) (Result, error) {
	writes := []Write{{Rel: rel, Data: data}}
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
