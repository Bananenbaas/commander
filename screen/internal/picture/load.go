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
	if len(data) > MaxFileSize {
		return nil, ErrFileTooLarge
	}
	return decode(data, png.DecodeConfig, png.Decode)
}

// IsOpenError reports whether err is a picture file that could not be
// opened. Callers that wrap a decode error with the file's name leave this
// one as the operating system words it, which already names the path.
func IsOpenError(err error) bool {
	var pe *fs.PathError
	return errors.As(err, &pe) && pe.Op == "open"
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
	// Read the file once and check and decode the same bytes, so a file
	// rewritten meanwhile is not decoded unchecked.
	data, err := io.ReadAll(io.LimitReader(f, MaxFileSize+1))
	if err != nil {
		return nil, err
	}
	if len(data) > MaxFileSize {
		return nil, ErrFileTooLarge
	}
	return decode(data, cfg, dec)
}

func decode(data []byte, cfg func(io.Reader) (image.Config, error), dec func(io.Reader) (image.Image, error)) (image.Image, error) {
	c, err := cfg(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if c.Width > MaxSide || c.Height > MaxSide {
		return nil, ErrTooLarge
	}
	return dec(bytes.NewReader(data))
}
