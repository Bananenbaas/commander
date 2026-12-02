// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"bytes"
	"errors"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"

	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/picture"
)

// maxPictureSize is the largest file ImportPicture takes.
const maxPictureSize = 20 << 20

// maxPictureSide is the most pixels a picture may have in width or height.
const maxPictureSide = 4096

// ImportPicture copies the PNG file at path into the configuration folder, to
// pictures/ (kind "picture"), symbols/ (kind "symbol") or displaypad/ (kind
// "lock", the DisplayPad's picture while Windows is locked), and returns its
// path relative to the folder, with slashes. The file keeps its base name in
// lower case with characters outside a-z, 0-9, "-", "_" and "." replaced by
// "-". A file already there with the same bytes is reused; with other bytes
// the copy gets -2, -3 and so on before ".png".
func ImportPicture(dir, path, kind string) (string, error) {
	var sub string
	switch kind {
	case "picture":
		sub = "pictures"
	case "symbol":
		sub = "symbols"
	case "lock":
		// The DisplayPad's picture while Windows is locked.
		sub = layout.PadFolder
	default:
		return "", fmt.Errorf("unknown kind %q", kind)
	}
	fi, err := os.Stat(path)
	if err != nil {
		return "", errors.New("That file cannot be read.")
	}
	if fi.IsDir() {
		return "", errors.New("That is a folder, not a picture.")
	}
	if fi.Size() > maxPictureSize {
		return "", errors.New("That file is larger than 20 MB.")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", errors.New("That file cannot be read.")
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return "", errors.New("That file is not a PNG picture.")
	}
	if cfg.Width > maxPictureSide || cfg.Height > maxPictureSide {
		return "", errors.New("This picture is too large; use one of at most 4096 by 4096 pixels.")
	}
	if _, err := png.Decode(bytes.NewReader(data)); err != nil {
		return "", errors.New("That file is not a PNG picture.")
	}
	return copyIn(dir, sub, path, ".png", data)
}

// ImportFont copies the font file at path, a .ttf or .otf file, into the
// configuration folder, to fonts/, and returns its path relative to the
// folder, with slashes, named as ImportPicture names a picture. A file
// that cannot be read, is too large or is not a font a title can be drawn
// with gives picture.ErrBadFont, whose text the player reads.
func ImportFont(dir, path string) (string, error) {
	ext := strings.ToLower(filepath.Ext(path))
	if ext != ".ttf" && ext != ".otf" {
		return "", picture.ErrBadFont
	}
	fi, err := os.Stat(path)
	if err != nil || fi.IsDir() || fi.Size() > picture.MaxFontSize {
		return "", picture.ErrBadFont
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", picture.ErrBadFont
	}
	if _, err := picture.ParseFont(data); err != nil {
		return "", picture.ErrBadFont
	}
	return copyIn(dir, FontFolder, path, ext, data)
}

// FontFolder is where ImportFont puts font files in the configuration folder.
const FontFolder = "fonts"

// copyIn writes data to the folder sub of dir under the cleaned base name
// of path, with extension ext: reused when a file with the same bytes is
// there, else with -2, -3 and so on before ext.
func copyIn(dir, sub, path, ext string, data []byte) (string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}

	stem := cleanName(strings.TrimSuffix(strings.ToLower(filepath.Base(path)), ext))
	saveMu.Lock()
	defer saveMu.Unlock()
	for n := 1; ; n++ {
		name := stem + ext
		if n > 1 {
			name = fmt.Sprintf("%s-%d%s", stem, n, ext)
		}
		rel := sub + "/" + name
		existing, err := os.ReadFile(filepath.Join(abs, sub, name))
		switch {
		case errors.Is(err, os.ErrNotExist):
			if err := newWriter(abs).put(rel, data); err != nil {
				return "", err
			}
			return rel, nil
		case err != nil:
			return "", err
		case bytes.Equal(existing, data):
			return rel, nil
		}
	}
}

// cleanName keeps a-z, 0-9, "-", "_" and "." of a lower-case name and turns
// everything else into "-".
func cleanName(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-', r == '_', r == '.':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
	}
	if b.Len() == 0 {
		return "picture"
	}
	return b.String()
}
