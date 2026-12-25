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

func ImportPicture(dir, path, kind string) (string, error) {
	if _, err := folderOf(kind); err != nil {
		return "", err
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
	data, err := picture.ReadFile(path, picture.MaxFileSize)
	if errors.Is(err, picture.ErrFileTooLarge) {
		return "", err
	}
	if err != nil {
		return "", errors.New("That file can't be read.")
	}
	return ImportPictureData(dir, path, kind, data)
}

func folderOf(kind string) (string, error) {
	switch kind {
	case "picture", "lock":
		return paths.Pictures, nil
	case "symbol":
		return paths.Symbols, nil
	}
	return "", fmt.Errorf("unknown kind %q", kind)
}

func ImportPictureData(dir, name, kind string, data []byte) (string, error) {
	sub, err := folderOf(kind)
	if err != nil {
		return "", err
	}
	if _, err := picture.DecodePNG(data); err != nil {
		if errors.Is(err, picture.ErrTooLarge) {
			return "", err
		}
		return "", errors.New("That file is not a PNG picture.")
	}
	return copyIn(dir, sub, name, ".png", data)
}

func ImportFont(dir, path string) (string, error) {
	ext := strings.ToLower(filepath.Ext(path))
	if ext != ".ttf" && ext != ".otf" {
		return "", picture.ErrBadFont
	}
	fi, err := os.Stat(path)
	if err != nil || fi.IsDir() || fi.Size() > picture.MaxFontSize {
		return "", picture.ErrBadFont
	}
	data, err := picture.ReadFile(path, picture.MaxFontSize)
	if err != nil {
		return "", picture.ErrBadFont
	}
	if _, err := picture.ParseFont(data); err != nil {
		return "", picture.ErrBadFont
	}
	return copyIn(dir, FontFolder, path, ext, data)
}

const FontFolder = paths.Fonts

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
		same, err := isFile(paths.Find(abs, rel), data)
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
		case same:
			return rel, nil
		}
	}
}

func isFile(path string, data []byte) (bool, error) {
	existing, err := picture.ReadFile(path, int64(len(data)))
	if errors.Is(err, picture.ErrFileTooLarge) {
		return false, nil
	}
	return err == nil && bytes.Equal(existing, data), err
}

func takenInOldPlace(abs, rel string, data []byte) (bool, error) {
	for _, old := range paths.OldMedia(rel) {
		same, err := isFile(paths.Path(abs, old), data)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return false, err
		}
		if !same {
			return true, nil
		}
	}
	return false, nil
}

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
