// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/apply"
	"github.com/Bananenbaas/commander/screen/internal/displaypad"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/picture"
)

func TestPictureButtonWithoutText(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 9, 16))
	for i := range img.Pix {
		img.Pix[i] = byte(i)
	}
	var data bytes.Buffer
	if err := png.Encode(&data, img); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "sky.png")
	if err := os.WriteFile(path, data.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	for _, render := range []func(layout.Button) (*image.NRGBA, error){apply.RenderButton, apply.RenderLargeButton} {
		got, err := render(layout.Button{Picture: path, Title: "Hidden", NoFrame: true})
		if err != nil {
			t.Fatal(err)
		}
		want := picture.CropInto(img, got.Bounds().Dx(), got.Bounds().Dy(), picture.Crop{})
		if !bytes.Equal(got.Pix, want.Pix) {
			t.Error("changed an existing picture")
		}
	}
}

func TestTextOnPicture(t *testing.T) {
	for _, shade := range []byte{255, 0} {
		path := filepath.Join(t.TempDir(), "photo.png")
		src := image.NewNRGBA(image.Rect(0, 0, 20, 20))
		for i := 0; i < len(src.Pix); i += 4 {
			src.Pix[i], src.Pix[i+1], src.Pix[i+2], src.Pix[i+3] = shade, shade, shade, 255
		}
		var data bytes.Buffer
		if err := png.Encode(&data, src); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
		for _, pad := range []bool{false, true} {
			render := apply.RenderButton
			rim := 0
			if pad {
				rim = displaypad.Margin
				render = func(b layout.Button) (*image.NRGBA, error) { return displaypad.KeyPicture(&b) }
			}
			b := layout.Button{Picture: path, Title: "Gear\n42", Color: color.NRGBA{R: 255, A: 255}}
			plain, err := render(b)
			if err != nil {
				t.Fatal(err)
			}
			b.PictureText = true
			img, err := render(b)
			if err != nil {
				t.Fatal(err)
			}
			if bytes.Equal(img.Pix, plain.Pix) {
				t.Fatal("missing text")
			}
			area := img.Bounds().Inset(rim)
			changed := image.Rectangle{}
			edges := 0
			best := 0.0
			for y := range img.Bounds().Dy() {
				for x := range img.Bounds().Dx() {
					c := img.NRGBAAt(x, y)
					if c != plain.NRGBAAt(x, y) {
						changed = changed.Union(image.Rect(x, y, x+1, y+1))
					}
					if c.R == 255 && x > area.Min.X && y > area.Min.Y {
						edge := img.NRGBAAt(x-1, y).R
						light := math.Pow((float64(edge)/255+0.055)/1.055, 2.4)
						contrast := 1.05 / (light + 0.05)
						best = max(best, contrast)
						if contrast >= 4.5 {
							edges++
						}
					}
				}
			}
			t.Logf("pad %v, background %d, text area %v, best adjacent contrast %.2f:1, %d edges at 4.5:1 or higher", pad, shade, changed, best, edges)
			if edges < 4 || !changed.In(area) || changed.Max.Y < area.Max.Y-10 || changed.Min.Y < area.Min.Y+area.Dy()/3 {
				t.Fatalf("pad %v, shade %d: ink %v, %d contrasting edges", pad, shade, changed, edges)
			}
			b.TitleAt = picture.Place{X: 0.5, Y: 0.1, Set: true}
			b.TitleOnKey = pad
			moved, err := render(b)
			if err != nil || bytes.Equal(img.Pix, moved.Pix) {
				t.Errorf("moving the title: %v", err)
			}
			b.HideTitle = true
			hidden, err := render(b)
			if err != nil || !bytes.Equal(hidden.Pix, plain.Pix) {
				t.Errorf("hidden text: %v", err)
			}
		}
	}
}
