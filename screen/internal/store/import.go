// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	paths "github.com/Bananenbaas/commander/screen/internal/folder"
	"github.com/Bananenbaas/commander/screen/internal/picture"
)

// ImportPicture copies the PNG file at path into the configuration folder, to
// media/pictures/ (kind "picture", or "lock", the DisplayPad's picture while
// Windows is locked) or media/symbols/ (kind "symbol"), and returns its path
// relative to the folder, with slashes. The file keeps its base name in
// lower case with characters outside a-z, 0-9, "-", "_" and "." replaced by
// "-". A file already there with the same bytes is reused; with other bytes
// the copy gets -2, -3 and so on before ".png".
func ImportPicture(dir, path, kind string) (string, error) {
	var sub string
	switch kind {
	case "picture", "lock":
		sub = paths.Pictures
	case "symbol":
		sub = paths.Symbols
	default:
		return "", fmt.Errorf("unknown kind %q", kind)
	}
	fi, err := os.Stat(path)
	if err != nil {
		return "", errors.New("That file can't be read.")
	}
	if fi.IsDir() {
		return "", errors.New("That is a folder, not a picture.")
	}
	if fi.Size() > picture.MaxFileSize {
		return "", picture.ErrFileTooLarge
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", errors.New("That file can't be read.")
	}
	if _, err := picture.DecodePNG(data); err != nil {
		if errors.Is(err, picture.ErrTooLarge) {
			return "", err
		}
		return "", errors.New("That file is not a PNG picture.")
	}
	return copyIn(dir, sub, path, ".png", data)
}

// ImportFont copies the font file at path, a .ttf or .otf file, into the
// configuration folder, to media/fonts/, and returns its path relative to the
// folder, with slashes, named as ImportPicture names a picture. A file
// that cannot be read, is too large or is not a font a title can be drawn
// with gives picture.ErrBadFont, whose text the user reads.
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
const FontFolder = paths.Fonts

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
		existing, err := os.ReadFile(paths.Find(abs, rel))
		switch {
		case errors.Is(err, os.ErrNotExist):
			taken, err := takenInOldPlace(abs, rel, data)
			if err != nil {
				return "", err
			}
			if taken {
				continue
			}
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

func takenInOldPlace(abs, rel string, data []byte) (bool, error) {
	for _, old := range paths.OldMedia(rel) {
		existing, err := os.ReadFile(paths.Path(abs, old))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return false, err
		}
		if !bytes.Equal(existing, data) {
			return true, nil
		}
	}
	return false, nil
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
