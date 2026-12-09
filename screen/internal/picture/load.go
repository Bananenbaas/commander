// SPDX-License-Identifier: GPL-2.0-or-later

package picture

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"io"
	"os"
)

// MaxFileSize is the largest picture file Commander reads, in bytes.
const MaxFileSize = 20 << 20

// MaxSide is the most pixels a picture may have in width or in height.
const MaxSide = 4096

// ErrFileTooLarge and ErrTooLarge are what a picture over MaxFileSize bytes
// or over MaxSide pixels gives. Their text is what the user reads.
var (
	ErrFileTooLarge = errors.New("That file is larger than 20 MB.")
	ErrTooLarge     = errors.New("This picture is too large; use one of at most 4096 by 4096 pixels.")
)

// LoadPNG reads and decodes the PNG file at path. Every picture that comes
// from a file goes through here (or LoadImage, DecodePNG): the size is read
// from the header and checked before any pixel is allocated, so a small file
// that claims a huge picture cannot exhaust memory. A picture over the limits
// gives ErrFileTooLarge or ErrTooLarge; any other error is the file's or the
// decoder's own, as before.
func LoadPNG(path string) (image.Image, error) {
	return load(path, png.DecodeConfig, png.Decode)
}

// LoadImage is LoadPNG for every format the program has registered with
// package image.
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

// DecodePNG decodes PNG bytes after the same checks as LoadPNG, except the
// byte limit, which the caller has applied to the file before reading it.
func DecodePNG(data []byte) (image.Image, error) {
	return decode(bytes.NewReader(data), png.DecodeConfig, png.Decode)
}

func load(path string, cfg func(io.Reader) (image.Config, error), dec func(io.Reader) (image.Image, error)) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if fi.Size() > MaxFileSize {
		return nil, ErrFileTooLarge
	}
	return decode(f, cfg, dec)
}

func decode(r io.ReadSeeker, cfg func(io.Reader) (image.Config, error), dec func(io.Reader) (image.Image, error)) (image.Image, error) {
	c, err := cfg(r)
	if err != nil {
		return nil, err
	}
	if c.Width > MaxSide || c.Height > MaxSide {
		return nil, ErrTooLarge
	}
	if _, err := r.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	return dec(r)
}
