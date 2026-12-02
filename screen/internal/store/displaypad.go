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
)

// padRel is the path of the file name of displaypad/, relative to the
// configuration folder. The name must be a plain file name ending in .toml.
func padRel(name string) (string, error) {
	if name == "" || name != filepath.Base(name) || strings.ContainsAny(name, `/\:`) || !strings.EqualFold(filepath.Ext(name), ".toml") {
		return "", fmt.Errorf("%q is not a file of %s/", name, layout.PadFolder)
	}
	return layout.PadFolder + "/" + strings.ToLower(name), nil
}

// PadFile reads the file name of displaypad/ in dir; a file that is not
// there reads as an empty one.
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

// PadButtonsVersion is the version of the buttons of a file of displaypad/.
func PadButtonsVersion(f *layout.PadFile) string {
	data, err := (&layout.PadFile{Buttons: f.Buttons}).Encode()
	if err != nil {
		return Version([]byte("unencodable: " + err.Error()))
	}
	return Version(data)
}

// SavePadButtons replaces the buttons of the file name of displaypad/ (the
// file of one game profile) with buttons, after checking they still have
// version base (PadButtonsVersion; ErrChanged when not). The settings of
// displaypad/settings.toml stay. Nothing is written unless displaypad/
// with the new file loads. The change is a Reload: the DisplayPad's loop
// sends the pictures that changed.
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
	f.Buttons = buttons
	return savePad(abs, rel, f, func(saved *layout.PadFile) string { return PadButtonsVersion(saved) })
}

// SavePadSettings writes the DisplayPad's settings to displaypad/settings.toml:
// the brightness in percent, 0 to 100 (nil: none saved), and the picture
// shown while Windows is locked with the part of it that shows. Buttons in
// that file stay. The change is a Reload.
func SavePadSettings(dir string, brightness *int, lock PadLock) (Result, error) {
	if brightness != nil && (*brightness < 0 || *brightness > 100) {
		return Result{}, fmt.Errorf("the brightness is 0 to 100, not %d", *brightness)
	}
	rel, _ := padRel(layout.PadSettings)
	saveMu.Lock()
	defer saveMu.Unlock()
	abs, err := filepath.Abs(dir)
	if err != nil {
		return Result{}, err
	}
	f, err := PadFile(abs, layout.PadSettings)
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
	return savePad(abs, rel, f, func(saved *layout.PadFile) string {
		data, _ := saved.Encode()
		return Version(data)
	})
}

// PadLock is the DisplayPad's lock picture as SavePadSettings writes it.
type PadLock struct {
	// Picture is relative to the folder, with slashes; "" for none.
	Picture string
	// Zoom, X and Y are lock_picture_zoom, lock_picture_x and
	// lock_picture_y; nil leaves the key out (Fit, the centre).
	Zoom, X, Y *float64
}

// savePad writes f to rel once displaypad/ loads with it.
func savePad(abs, rel string, f *layout.PadFile, version func(*layout.PadFile) string) (Result, error) {
	data, err := f.Encode()
	if err != nil {
		return Result{}, err
	}
	writes := []Write{{Rel: rel, Data: data}}
	if _, err := layout.LoadPad(abs, asFiles(writes)); err != nil {
		return Result{}, otherFile(err)
	}
	res := Result{Change: Reload}
	if err := commit(abs, writes, &res); err != nil {
		return res, err
	}
	res.Version = version(f)
	return res, nil
}

// padLossless is layoutLossless for a file of displaypad/.
func padLossless(data []byte) bool {
	f, err := layout.DecodePadFile(data)
	if err != nil {
		return false
	}
	out, err := f.Encode()
	return err == nil && string(out) == string(data)
}
