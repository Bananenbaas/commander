// SPDX-License-Identifier: GPL-2.0-or-later

package picture

import (
	"bytes"
	"errors"
	"hash/crc32"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// hugePNG is a PNG signature, an IHDR chunk that claims w x h pixels and an
// IEND chunk: a few dozen bytes that would make a decoder allocate w*h*4.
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
		want error // nil: loads; errAny: some decode error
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
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			img, err := LoadPNG(path)
			runtime.ReadMemStats(&after)
			if grown := after.TotalAlloc - before.TotalAlloc; grown > 64<<20 {
				t.Errorf("allocated %d MiB", grown>>20)
			}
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
