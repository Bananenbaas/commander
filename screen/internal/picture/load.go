// SPDX-License-Identifier: GPL-2.0-or-later

package picture

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"io"
	"io/fs"
	"os"
)

const MaxFileSize = 20 << 20

const MaxSide = 4096

var (
	ErrFileTooLarge = errors.New("That file is larger than 20 MB.")
	ErrTooLarge     = errors.New("This picture is too large. Use one of 4096 by 4096 pixels or smaller.")
)

func LoadPNG(path string) (image.Image, error) {
	return load(path, png.DecodeConfig, png.Decode)
}

func LoadImage(path string) (image.Image, error) {
	return load(path, anyConfig, anyImage)
}

func anyConfig(r io.Reader) (image.Config, error) {
	c, _, err := image.DecodeConfig(r)
	return c, err
}

func anyImage(r io.Reader) (image.Image, error) {
	i, _, err := image.Decode(r)
	return i, err
}

func DecodePNG(data []byte) (image.Image, error) {
	if len(data) > MaxFileSize {
		return nil, ErrFileTooLarge
	}
	return DecodePNGWithin(data, MaxSide)
}

func DecodePNGWithin(data []byte, side int) (image.Image, error) {
	return decode(data, side, png.DecodeConfig, png.Decode)
}

func IsOpenError(err error) bool {
	var pe *fs.PathError
	return errors.As(err, &pe) && pe.Op == "open"
}

func load(path string, cfg func(io.Reader) (image.Config, error), dec func(io.Reader) (image.Image, error)) (image.Image, error) {
	data, err := ReadFile(path, MaxFileSize)
	if err != nil {
		return nil, err
	}
	return decode(data, MaxSide, cfg, dec)
}

func ReadFile(path string, most int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if fi.Size() > most {
		return nil, ErrFileTooLarge
	}
	return readAll(f, most)
}

func readAll(r io.Reader, most int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, most+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > most {
		return nil, ErrFileTooLarge
	}
	return data, nil
}

func decode(data []byte, side int, cfg func(io.Reader) (image.Config, error), dec func(io.Reader) (image.Image, error)) (image.Image, error) {
	c, err := cfg(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if c.Width > side || c.Height > side {
		return nil, ErrTooLarge
	}
	return dec(bytes.NewReader(data))
}
