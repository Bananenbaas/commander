// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/apply"
	"github.com/Bananenbaas/commander/screen/internal/displaypad"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/picture"
)

func TestPreviewMeasuresTheValueOnAPicture(t *testing.T) {
	s, _ := pluginService(t)
	const path = "media/pictures/sky.png"
	cropPicture(t, s.d.Dir, path)
	preview := func(b map[string]any) map[string]any {
		b["page"], b["picture"], b["pictureText"] = 1, path, true
		return call(t, s, "renderButton", js(t, map[string]any{"device": devicePad, "large": true, "button": b}))
	}
	got := preview(map[string]any{"plugin": "sc", "pluginValue": "shields", "pluginText": "Gear\n{value}"})
	want := preview(map[string]any{"title": "Gear\n74"})
	if got["png"] != want["png"] || !reflect.DeepEqual(got["text"], want["text"]) {
		t.Errorf("value at %v, want %v", got["text"], want["text"])
	}
}

func TestPreviewTextBoxOnAPicture(t *testing.T) {
	s, _ := padService(t)
	const path = "media/pictures/sky.png"
	cropPicture(t, s.d.Dir, path)
	for _, device := range []string{deviceKB7, devicePad} {
		for _, title := range []string{"Sky", "Gear\n42"} {
			for _, moved := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/%s/moved=%t", device, title, moved), func(t *testing.T) {
					b := map[string]any{"page": 1, "picture": path, "pictureText": true, "title": title}
					if moved {
						b["titleX"], b["titleY"] = 0.32, 0.25
						b["titleOnKey"] = device == devicePad
					}
					render := func() map[string]any {
						return call(t, s, "renderButton", js(t, map[string]any{"device": device, "large": true, "button": b}))
					}
					out := render()
					at, ok := out["text"].(map[string]any)
					if !ok || at["w"] == nil || at["h"] == nil {
						t.Fatalf("missing text box: %v", out["text"])
					}
					b = map[string]any{"page": 1, "picture": path}
					plain := render()
					if plain["text"] != nil {
						t.Fatalf("picture alone has text at %v", plain["text"])
					}
					img, background := decodeDataURL(t, out["png"]), decodeDataURL(t, plain["png"])
					var ink image.Rectangle
					for y := range img.Bounds().Dy() {
						for x := range img.Bounds().Dx() {
							if img.At(x, y) != background.At(x, y) {
								ink = ink.Union(image.Rect(x, y, x+1, y+1))
							}
						}
					}
					area := img.Bounds()
					if device == devicePad {
						area = area.Inset(displaypad.Margin * picture.Large)
					}
					check := func(center, size string, start, length, low, high int) {
						mid := float64(start) + at[center].(float64)*float64(length)
						half := at[size].(float64) * float64(length) / 2
						before, after := float64(low)-(mid-half), (mid+half)-float64(high)
						if ink.Empty() || min(before, after) < 0 || max(before, after) > 4*picture.Large {
							t.Errorf("%s: text box %v, ink %v in %v, spare pixels %.2f and %.2f", center, at, ink, area, before, after)
						}
					}
					check("x", "w", area.Min.X, area.Dx(), ink.Min.X, ink.Max.X)
					check("y", "h", area.Min.Y, area.Dy(), ink.Min.Y, ink.Max.Y)
				})
			}
		}
	}
}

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
