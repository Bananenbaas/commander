// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"bytes"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	paths "github.com/Bananenbaas/commander/screen/internal/folder"
	"github.com/Bananenbaas/commander/screen/internal/picture"
)

func pngBytes(t *testing.T, c color.NRGBA) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for i := 0; i < 4; i++ {
		img.SetNRGBA(i, i, c)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func writeSrc(t *testing.T, name string, data []byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestImportPicture(t *testing.T) {
	dir := t.TempDir()
	a := pngBytes(t, color.NRGBA{R: 255, A: 255})
	b := pngBytes(t, color.NRGBA{B: 255, A: 255})

	rel, err := ImportPicture(dir, writeSrc(t, "Landing Gear!.PNG", a), "picture")
	if err != nil || rel != "media/pictures/landing-gear-.png" {
		t.Fatalf("first: %q, %v", rel, err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "media", "pictures", "landing-gear-.png"))
	if err != nil || !bytes.Equal(got, a) {
		t.Fatalf("copy: %v", err)
	}
	// The same bytes under the same name are reused.
	if rel, err = ImportPicture(dir, writeSrc(t, "landing-gear-.png", a), "picture"); err != nil || rel != "media/pictures/landing-gear-.png" {
		t.Fatalf("reuse: %q, %v", rel, err)
	}
	// Other bytes under the same name get a number.
	if rel, err = ImportPicture(dir, writeSrc(t, "landing-gear-.png", b), "picture"); err != nil || rel != "media/pictures/landing-gear--2.png" {
		t.Fatalf("second: %q, %v", rel, err)
	}
	c := pngBytes(t, color.NRGBA{G: 255, A: 255})
	if rel, err = ImportPicture(dir, writeSrc(t, "landing-gear-.png", c), "picture"); err != nil || rel != "media/pictures/landing-gear--3.png" {
		t.Fatalf("third: %q, %v", rel, err)
	}
	if rel, err = ImportPicture(dir, writeSrc(t, "star.png", a), "symbol"); err != nil || rel != "media/symbols/star.png" {
		t.Fatalf("symbol: %q, %v", rel, err)
	}
	entries, _ := os.ReadDir(filepath.Join(dir, "media", "pictures"))
	if len(entries) != 3 {
		t.Errorf("media/pictures/ holds %d files, want 3", len(entries))
	}
}

// TestImportFont copies a font file into media/fonts/ as pictures are copied, and
// refuses anything that is not a font with the approved text.
func TestImportFont(t *testing.T) {
	dir := t.TempDir()
	font, err := os.ReadFile(filepath.Join("..", "picture", "fonts", "ShareTechMono-Regular.ttf"))
	if err != nil {
		t.Fatal(err)
	}
	rel, err := ImportFont(dir, writeSrc(t, "Share Tech Mono.TTF", font))
	if err != nil || rel != "media/fonts/share-tech-mono.ttf" {
		t.Fatalf("first: %q, %v", rel, err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "media", "fonts", "share-tech-mono.ttf"))
	if err != nil || !bytes.Equal(got, font) {
		t.Fatalf("copy: %v", err)
	}
	if rel, err = ImportFont(dir, writeSrc(t, "share-tech-mono.ttf", font)); err != nil || rel != "media/fonts/share-tech-mono.ttf" {
		t.Fatalf("reuse: %q, %v", rel, err)
	}
	other, err := os.ReadFile(filepath.Join("..", "picture", "fonts", "Rajdhani-SemiBold.ttf"))
	if err != nil {
		t.Fatal(err)
	}
	if rel, err = ImportFont(dir, writeSrc(t, "share-tech-mono.ttf", other)); err != nil || rel != "media/fonts/share-tech-mono-2.ttf" {
		t.Fatalf("second: %q, %v", rel, err)
	}
	if rel, err = ImportFont(dir, writeSrc(t, "Mine.otf", font)); err != nil || rel != "media/fonts/mine.otf" {
		t.Fatalf("otf: %q, %v", rel, err)
	}

	empty := t.TempDir()
	for name, path := range map[string]string{
		"text":      writeSrc(t, "x.ttf", []byte("not a font")),
		"cut":       writeSrc(t, "cut.ttf", font[:len(font)/4]),
		"png":       writeSrc(t, "x.png", pngBytes(t, color.NRGBA{A: 255})),
		"extension": writeSrc(t, "x.woff", font),
		"missing":   filepath.Join(empty, "missing.ttf"),
		"folder":    empty,
		"too large": writeSrc(t, "big.ttf", make([]byte, picture.MaxFontSize+1)),
	} {
		_, err := ImportFont(empty, path)
		if !errors.Is(err, picture.ErrBadFont) || err.Error() != "Could not use this font file." {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	if _, err := os.Stat(filepath.Join(empty, "media")); err == nil {
		t.Error("a refused import left a folder behind")
	}
}

func TestImportBesideTheOldPlaces(t *testing.T) {
	a := pngBytes(t, color.NRGBA{R: 255, A: 255})
	b := pngBytes(t, color.NRGBA{B: 255, A: 255})
	font, err := os.ReadFile(filepath.Join("..", "picture", "fonts", "ShareTechMono-Regular.ttf"))
	if err != nil {
		t.Fatal(err)
	}
	other, err := os.ReadFile(filepath.Join("..", "picture", "fonts", "Rajdhani-SemiBold.ttf"))
	if err != nil {
		t.Fatal(err)
	}
	picture := func(kind string) func(dir, path string) (string, error) {
		return func(dir, path string) (string, error) { return ImportPicture(dir, path, kind) }
	}
	for _, c := range []struct {
		name      string
		old       string
		there     []byte
		imported  []byte
		do        func(dir, path string) (string, error)
		want      string
		copyThere bool
	}{
		{"other picture", "pictures/x.png", a, b, picture("picture"), "media/pictures/x-2.png", true},
		{"same picture", "pictures/x.png", a, a, picture("picture"), "media/pictures/x.png", false},
		{"other symbol", "symbols/x.png", a, b, picture("symbol"), "media/symbols/x-2.png", true},
		{"other lock picture", "displaypad/x.png", a, b, picture("lock"), "media/pictures/x-2.png", true},
		{"same lock picture", "displaypad/x.png", a, a, picture("lock"), "media/pictures/x.png", true},
		{"picture beside the DisplayPad's", "displaypad/x.png", a, b, picture("picture"), "media/pictures/x-2.png", true},
		{"other font", "fonts/x.ttf", font, other, ImportFont, "media/fonts/x-2.ttf", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			old := paths.Path(dir, c.old)
			if err := os.MkdirAll(filepath.Dir(old), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(old, c.there, 0o600); err != nil {
				t.Fatal(err)
			}
			rel, err := c.do(dir, writeSrc(t, filepath.Base(old), c.imported))
			if err != nil || rel != c.want {
				t.Fatalf("import: %q, %v, want %q", rel, err, c.want)
			}
			if got, err := os.ReadFile(paths.Find(dir, rel)); err != nil || !bytes.Equal(got, c.imported) {
				t.Errorf("%s is not the imported file: %v", rel, err)
			}
			if got, err := os.ReadFile(paths.Find(dir, c.old)); err != nil || !bytes.Equal(got, c.there) {
				t.Errorf("%s now gives another file: %v", c.old, err)
			}
			if _, err := os.Stat(paths.Path(dir, rel)); (err == nil) != c.copyThere {
				t.Errorf("copy in media: %v, want %v", err == nil, c.copyThere)
			}
		})
	}
}

func TestImportPictureRefuses(t *testing.T) {
	dir := t.TempDir()
	if _, err := ImportPicture(dir, writeSrc(t, "x.png", []byte("not a picture")), "picture"); err == nil {
		t.Error("a text file was accepted")
	}
	if _, err := ImportPicture(dir, writeSrc(t, "x.png", pngBytes(t, color.NRGBA{A: 255})), "other"); err == nil {
		t.Error("an unknown kind was accepted")
	}
	if _, err := ImportPicture(dir, filepath.Join(dir, "missing.png"), "picture"); err == nil {
		t.Error("a missing file was accepted")
	}
	big := writeSrc(t, "big.png", make([]byte, picture.MaxFileSize+1))
	if _, err := ImportPicture(dir, big, "picture"); err == nil {
		t.Error("a file over 20 MiB was accepted")
	}
	if _, err := os.Stat(filepath.Join(dir, "media")); err == nil {
		t.Error("a refused import left a folder behind")
	}
}

func TestImportPictureTooLarge(t *testing.T) {
	// A PNG header claiming 100000 x 100000 pixels, with no pixel data.
	var b bytes.Buffer
	b.WriteString("\x89PNG\r\n\x1a\n")
	chunk := func(kind string, data []byte) {
		n := len(data)
		b.Write([]byte{byte(n >> 24), byte(n >> 16), byte(n >> 8), byte(n)})
		b.WriteString(kind)
		b.Write(data)
		sum := crc32.NewIEEE()
		sum.Write([]byte(kind))
		sum.Write(data)
		c := sum.Sum32()
		b.Write([]byte{byte(c >> 24), byte(c >> 16), byte(c >> 8), byte(c)})
	}
	w := 100000
	hdr := []byte{byte(w >> 24), byte(w >> 16), byte(w >> 8), byte(w), byte(w >> 24), byte(w >> 16), byte(w >> 8), byte(w), 8, 6, 0, 0, 0}
	chunk("IHDR", hdr)
	chunk("IEND", nil)
	dir := t.TempDir()
	_, err := ImportPicture(dir, writeSrc(t, "huge.png", b.Bytes()), "picture")
	if err == nil || !strings.Contains(err.Error(), "too large") {
		t.Fatalf("err = %v, want the too large sentence", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "media")); err == nil {
		t.Error("a refused import left a folder behind")
	}
}
