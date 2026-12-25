// SPDX-License-Identifier: GPL-2.0-or-later

package picture

import (
	"bytes"
	"errors"
	"hash/crc32"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func hugePNG(w, h int) []byte {
	var b bytes.Buffer
	b.Write([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'})
	be := func(v int) []byte { return []byte{byte(v >> 24), byte(v >> 16), byte(v >> 8), byte(v)} }
	chunk := func(kind string, data []byte) {
		b.Write(be(len(data)))
		b.WriteString(kind)
		b.Write(data)
		sum := crc32.NewIEEE()
		sum.Write([]byte(kind))
		sum.Write(data)
		b.Write(be(int(sum.Sum32())))
	}
	hdr := append(append(be(w), be(h)...), 8, 6, 0, 0, 0)
	chunk("IHDR", hdr)
	chunk("IEND", nil)
	return b.Bytes()
}
func normalPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewNRGBA(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestLoadPNGLimits(t *testing.T) {
	valid := normalPNG(t, 20, 10)
	cases := []struct {
		name string
		data []byte
		want error
	}{
		{"normal", valid, nil},
		{"width over", hugePNG(MaxSide+1, 10), ErrTooLarge},
		{"height over", hugePNG(10, MaxSide+1), ErrTooLarge},
		{"header claims 60000 x 60000", hugePNG(60000, 60000), ErrTooLarge},
		{"file over the byte limit", make([]byte, MaxFileSize+1), ErrFileTooLarge},
		{"truncated header", valid[:12], errAny},
		{"not a picture", []byte("hello"), errAny},
	}
	dir := t.TempDir()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			path := filepath.Join(dir, "p.png")
			if err := os.WriteFile(path, c.data, 0o644); err != nil {
				t.Fatal(err)
			}
			img, err := LoadPNG(path)
			switch {
			case c.want == nil:
				if err != nil || img == nil || img.Bounds().Dx() != 20 {
					t.Fatalf("err = %v, img = %v", err, img)
				}
			case c.want == errAny:
				if err == nil || errors.Is(err, ErrTooLarge) || errors.Is(err, ErrFileTooLarge) {
					t.Fatalf("err = %v, want a decode error", err)
				}
			default:
				if !errors.Is(err, c.want) {
					t.Fatalf("err = %v, want %v", err, c.want)
				}
			}
			if _, err := DecodePNG(c.data); c.want != ErrFileTooLarge && (err == nil) != (c.want == nil) {
				t.Errorf("DecodePNG err = %v", err)
			}
		})
	}
}

func TestDecodePNGWithinASmallerSide(t *testing.T) {
	if _, err := DecodePNGWithin(normalPNG(t, 20, 10), 20); err != nil {
		t.Errorf("on the limit: %v", err)
	}
	for _, data := range [][]byte{normalPNG(t, 21, 10), normalPNG(t, 10, 21), hugePNG(60000, 1)} {
		if _, err := DecodePNGWithin(data, 20); !errors.Is(err, ErrTooLarge) {
			t.Errorf("over the limit: %v, want ErrTooLarge", err)
		}
	}
}

var errAny = errors.New("any decode error")

func TestLoadPNGMissingFile(t *testing.T) {
	if _, err := LoadPNG(filepath.Join(t.TempDir(), "none.png")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("err = %v", err)
	}
}

func TestLoadImageRefusesHuge(t *testing.T) {
	path := filepath.Join(t.TempDir(), "p.png")
	if err := os.WriteFile(path, hugePNG(60000, 60000), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadImage(path); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("err = %v", err)
	}
}

func TestTooLargeNeverReachesTheDecoder(t *testing.T) {
	spy := func(io.Reader) (image.Image, error) {
		t.Error("the decoder was called for a picture over the limit")
		return nil, errors.New("called")
	}
	for name, data := range map[string][]byte{
		"60000 x 60000": hugePNG(60000, 60000),
		"width over":    hugePNG(MaxSide+1, 1),
		"height over":   hugePNG(1, MaxSide+1),
	} {
		if _, err := decode(data, MaxSide, png.DecodeConfig, spy); !errors.Is(err, ErrTooLarge) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	if _, err := DecodePNG(make([]byte, MaxFileSize+1)); !errors.Is(err, ErrFileTooLarge) {
		t.Errorf("err = %v", err)
	}
}

func TestTheCheckedBytesAreTheOnesDecoded(t *testing.T) {
	path := filepath.Join(t.TempDir(), "p.png")
	if err := os.WriteFile(path, normalPNG(t, 2, 2), 0o644); err != nil {
		t.Fatal(err)
	}
	checkThenRewrite := func(r io.Reader) (image.Config, error) {
		c, err := png.DecodeConfig(r)
		if werr := os.WriteFile(path, hugePNG(60000, 60000), 0o644); werr != nil {
			t.Fatal(werr)
		}
		return c, err
	}
	decoded := func(r io.Reader) (image.Image, error) {
		c, err := png.DecodeConfig(r)
		if err != nil || c.Width != 2 || c.Height != 2 {
			t.Errorf("the decoder got a picture of %d x %d, %v", c.Width, c.Height, err)
		}
		return nil, nil
	}
	if _, err := load(path, checkThenRewrite, decoded); err != nil {
		t.Fatal(err)
	}
}
