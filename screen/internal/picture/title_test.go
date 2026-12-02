// SPDX-License-Identifier: GPL-2.0-or-later

package picture

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func pixHash(img *image.NRGBA) string {
	sum := sha256.Sum256(img.Pix)
	return hex.EncodeToString(sum[:])
}

// TestDefaultPicturesUnchanged pins the pixels of pictures drawn with the
// default title: the same bytes as before the title could be moved, sized
// or set in another font (hashes taken from that code), so no button that
// does not use them is sent again. Naming the default size or font
// explicitly changes nothing either.
func TestDefaultPicturesUnchanged(t *testing.T) {
	for _, c := range []struct {
		s    Style
		want string
	}{
		{Style{Color: color.NRGBA{0x00, 0xAA, 0xFF, 0xFF}, Title: "Power On/Off"}, "2644d69bc63af5e6f5c12427ae11bc9fdbd406cfd573bb3e292cfcc0da30823c"},
		{Style{Color: color.NRGBA{0xFF, 0x9A, 0x3D, 0xFF}, Title: "Quantum Jump"}, "59468c04338a6845a777d2bc6ce10c5c6682893e316959a10cac3b69b2c83f86"},
		{Style{Color: color.NRGBA{0x3D, 0xDC, 0x84, 0xFF}, Title: "Mute microphone now"}, "c967dcf29aa982de214fbea95555e3605e651d2433747c1982183f17a74845f1"},
		{Style{Color: color.NRGBA{0xB3, 0x88, 0xFF, 0xFF}, Title: "gyp Ég"}, "0e485b06aa8cbda983ce1fdca1d1e6841f9bee15fed432965eefe7df43a4967b"},
		{Style{Color: color.NRGBA{0x10, 0x17, 0x2A, 0xFF}}, "a1bafec199fa75475e7b145fc0349f2fb311b0ac67e7d004e2f97df03ea8e998"},
	} {
		for _, s := range []Style{c.s, withNamedDefaults(c.s)} {
			img, err := Render(s)
			if err != nil {
				t.Fatal(err)
			}
			if got := pixHash(img); got != c.want {
				t.Errorf("%q (size %q, font %q): pixels changed: %s", s.Title, s.TitleSize, s.Font, got)
			}
		}
	}
}

func withNamedDefaults(s Style) Style {
	s.TitleSize = SizeMedium
	s.Font = DefaultFont
	return s
}

// whites returns the number of white title pixels and their centre.
func whites(img *image.NRGBA) (n int, cx, cy float64) {
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if c := img.NRGBAAt(x, y); c.A > 250 && c.R > 250 && c.G > 250 && c.B > 250 {
				n++
				cx += float64(x)
				cy += float64(y)
			}
		}
	}
	if n > 0 {
		cx /= float64(n)
		cy /= float64(n)
	}
	return n, cx, cy
}

// whiteBox is the smallest rectangle holding the white title pixels.
func whiteBox(img *image.NRGBA) image.Rectangle {
	var r image.Rectangle
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if c := img.NRGBAAt(x, y); c.A > 128 && c.R > 200 && c.G > 200 && c.B > 200 {
				r = r.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return r
}

func TestTitleAtPlace(t *testing.T) {
	col := color.NRGBA{0x00, 0xAA, 0xFF, 0xFF}
	img, err := Render(Style{Color: col, Title: "HOME", TitleAt: Place{X: 0.4, Y: 0.3, Set: true}})
	if err != nil {
		t.Fatal(err)
	}
	n, cx, cy := whites(img)
	if n < 50 {
		t.Fatalf("only %d white title pixels", n)
	}
	if wantX, wantY := 0.4*W, 0.3*H; cx < wantX-4 || cx > wantX+4 || cy < wantY-4 || cy > wantY+4 {
		t.Errorf("title centre at %.1f, %.1f; want about %.1f, %.1f", cx, cy, wantX, wantY)
	}
	// The band at the bottom holds no title now.
	for y := bandTop; y < bandBot; y++ {
		for x := 0; x < W; x++ {
			if c := img.NRGBAAt(x, y); c.A > 250 && c.R > 250 && c.G > 250 && c.B > 250 {
				t.Fatalf("white pixel at %d, %d in the band", x, y)
			}
		}
	}
}

// TestTitleStaysInside: a title placed at a corner is moved in until all of
// it, with its outline, is in the picture.
func TestTitleStaysInside(t *testing.T) {
	col := color.NRGBA{0x00, 0xAA, 0xFF, 0xFF}
	for _, at := range []Place{{X: 0, Y: 0, Set: true}, {X: 1, Y: 1, Set: true}, {X: 0, Y: 1, Set: true}, {X: 1, Y: 0, Set: true}} {
		for _, size := range []string{SizeSmall, SizeMedium, SizeLarge} {
			centre, err := Render(Style{Color: col, Title: "Quantum", TitleAt: Place{X: 0.5, Y: 0.5, Set: true}, TitleSize: size})
			if err != nil {
				t.Fatal(err)
			}
			img, err := Render(Style{Color: col, Title: "Quantum", TitleAt: at, TitleSize: size})
			if err != nil {
				t.Fatal(err)
			}
			// The whole title: its white pixels span as much as at the centre.
			if got, want := whiteBox(img), whiteBox(centre); got.Dx() < want.Dx()-1 || got.Dy() < want.Dy()-1 {
				t.Errorf("at %v size %s: the title spans %v, at the centre %v: it is cut", at, size, got.Size(), want.Size())
			}
			// No title pixel on the outermost rows and columns but the outline's.
			for i := 0; i < W; i++ {
				for _, p := range []image.Point{{i, 0}, {i, H - 1}} {
					if c := img.NRGBAAt(p.X, p.Y); c.A > 250 && c.R > 250 {
						t.Errorf("at %v size %s: white pixel on the edge at %v", at, size, p)
					}
				}
			}
			for i := 0; i < H; i++ {
				for _, p := range []image.Point{{0, i}, {W - 1, i}} {
					if c := img.NRGBAAt(p.X, p.Y); c.A > 250 && c.R > 250 {
						t.Errorf("at %v size %s: white pixel on the edge at %v", at, size, p)
					}
				}
			}
		}
	}
}

func TestTitleSizes(t *testing.T) {
	col := color.NRGBA{0x00, 0xAA, 0xFF, 0xFF}
	count := map[string]int{}
	for _, size := range []string{SizeSmall, SizeMedium, SizeLarge} {
		img, err := Render(Style{Color: col, Title: "Jump", TitleSize: size, TitleAt: Place{X: 0.5, Y: 0.5, Set: true}})
		if err != nil {
			t.Fatal(err)
		}
		count[size], _, _ = whites(img)
	}
	if !(count[SizeSmall] < count[SizeMedium] && count[SizeMedium] < count[SizeLarge]) {
		t.Errorf("white pixels small %d, medium %d, large %d: not growing", count[SizeSmall], count[SizeMedium], count[SizeLarge])
	}
	if _, err := Render(Style{Color: col, Title: "Jump", TitleSize: "huge"}); err == nil {
		t.Error("an unknown title size was drawn")
	}
	for _, s := range []string{"", SizeSmall, SizeMedium, SizeLarge} {
		if !ValidSize(s) {
			t.Errorf("ValidSize(%q) = false", s)
		}
	}
	if ValidSize("Medium") {
		t.Error("ValidSize takes Medium")
	}
}

// TestBuiltinFontsRender: every built-in font draws a title, each its own.
func TestBuiltinFontsRender(t *testing.T) {
	names := Fonts()
	if len(names) != 4 || names[0] != DefaultFont {
		t.Fatalf("Fonts() = %q", names)
	}
	seen := map[string]string{}
	for _, name := range names {
		if !IsBuiltinFont(name) {
			t.Errorf("IsBuiltinFont(%q) = false", name)
		}
		img, err := Render(Style{Color: color.NRGBA{0xFF, 0x9A, 0x3D, 0xFF}, Title: "Jump", Font: name})
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if n, _, _ := whites(img); n < 50 {
			t.Errorf("%s: only %d white title pixels", name, n)
		}
		h := pixHash(img)
		if other, ok := seen[h]; ok {
			t.Errorf("%s draws as %s", name, other)
		}
		seen[h] = name
	}
	if IsBuiltinFont("fonts/orbitron.ttf") || IsBuiltinFont("") {
		t.Error("IsBuiltinFont takes what is not a name")
	}
}

// TestFontFile: a font file draws as the same font built in does; one that
// is not a font, or not there, gives the approved error.
func TestFontFile(t *testing.T) {
	dir := t.TempDir()
	data, err := fontFiles.ReadFile("fonts/Rajdhani-SemiBold.ttf")
	if err != nil {
		t.Fatal(err)
	}
	good := filepath.Join(dir, "rajdhani.ttf")
	if err := os.WriteFile(good, data, 0o644); err != nil {
		t.Fatal(err)
	}
	col := color.NRGBA{0x3D, 0xDC, 0x84, 0xFF}
	fromFile, err := Render(Style{Color: col, Title: "Mute", Font: good})
	if err != nil {
		t.Fatal(err)
	}
	builtin, err := Render(Style{Color: col, Title: "Mute", Font: "Rajdhani SemiBold"})
	if err != nil {
		t.Fatal(err)
	}
	if pixHash(fromFile) != pixHash(builtin) {
		t.Error("the font file draws other pixels than the same font built in")
	}

	bad := filepath.Join(dir, "bad.ttf")
	if err := os.WriteFile(bad, []byte("this is not a font file at all, only text"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{bad, filepath.Join(dir, "missing.ttf"), dir} {
		_, err := Render(Style{Color: col, Title: "Mute", Font: path})
		if !errors.Is(err, ErrBadFont) {
			t.Errorf("%s: err = %v, want ErrBadFont", filepath.Base(path), err)
		}
	}
	if got, want := ErrBadFont.Error(), "Could not use this font file."; got != want {
		t.Errorf("ErrBadFont says %q, want %q", got, want)
	}
	if _, err := ParseFont(data[:len(data)/3]); !errors.Is(err, ErrBadFont) {
		t.Errorf("a cut font file: err = %v", err)
	}
	// A file that changes is read again.
	if err := os.WriteFile(good, []byte("no longer a font"), 0o644); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(time.Hour)
	if err := os.Chtimes(good, future, future); err != nil {
		t.Fatal(err)
	}
	if _, err := Render(Style{Color: col, Title: "Mute", Font: good}); !errors.Is(err, ErrBadFont) {
		t.Errorf("a font file that changed: err = %v", err)
	}
}
