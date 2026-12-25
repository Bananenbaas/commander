// SPDX-License-Identifier: GPL-2.0-or-later

package displaypad

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"os"
	"path/filepath"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/picture"
)

func KeyPicture(b *layout.Button) (*image.NRGBA, error) {
	return drawKey(b, 1, picture.Render)
}

func LargeKeyPicture(b *layout.Button) (*image.NRGBA, error) {
	return drawKey(b, picture.Large, picture.RenderLarge)
}

func drawKey(b *layout.Button, times int, render func(picture.Style) (*image.NRGBA, error)) (*image.NRGBA, error) {
	side := Side * times
	if b == nil {
		return onBlack(nil, side, side), nil
	}
	if b.Picture != "" {
		src, err := loadPNG(b.Picture)
		if err != nil {
			return nil, err
		}
		return onBlack(insetCrop(src, b.Crop, times), side, side), nil
	}
	var sym image.Image
	if b.Symbol != "" {
		s, err := loadPNG(b.Symbol)
		if err != nil {
			return nil, err
		}
		sym = s
	}
	img, err := render(b.Style(sym))
	if err != nil {
		return nil, err
	}
	return onBlack(insetCrop(img, picture.Crop{}, times), side, side), nil
}

type fileStamp struct {
	size, modified int64
	changed        int64
	id             uint64
}

var settledAfter = 2 * time.Second

func stampOf(path string) (stamp fileStamp, settled bool) {
	fi, err := os.Stat(path)
	if err != nil {
		return fileStamp{}, false
	}
	changed, id, err := changeOf(path)
	if err != nil || changed.IsZero() {
		return fileStamp{}, false
	}
	stamp = fileStamp{fi.Size(), fi.ModTime().UnixNano(), changed.UnixNano(), id}
	return stamp, time.Since(changed) >= settledAfter
}

type keyLook struct {
	button      bool
	picture     string
	crop        picture.Crop
	pictureFile fileStamp
	symbol      string
	symbolFile  fileStamp
	style       picture.Style
	fontFile    fileStamp
}

func lookOf(b *layout.Button) (look keyLook, settled bool) {
	if b == nil {
		return keyLook{}, true
	}
	if b.Picture != "" {
		look = keyLook{button: true, picture: b.Picture, crop: b.Crop}
		look.pictureFile, settled = stampOf(b.Picture)
		return look, settled
	}
	look, settled = keyLook{button: true, symbol: b.Symbol, style: b.Style(nil)}, true
	if b.Symbol != "" {
		look.symbolFile, settled = stampOf(b.Symbol)
	}
	if b.Font != "" && !picture.IsBuiltinFont(b.Font) {
		stamp, ok := stampOf(b.Font)
		look.fontFile, settled = stamp, settled && ok
	}
	return look, settled
}

const Margin = 13

const Inner = Side - 2*Margin

func insetCrop(img image.Image, c picture.Crop, times int) *image.NRGBA {
	margin, inner := Margin*times, Inner*times
	fitted := picture.CropInto(img, inner, inner, c)
	out := image.NewNRGBA(image.Rect(0, 0, Side*times, Side*times))
	draw.Draw(out, image.Rect(margin, margin, margin+inner, margin+inner), fitted, image.Point{}, draw.Src)
	return out
}

func LockPicture(path string, c picture.Crop) (*image.NRGBA, error) {
	src, err := loadPNG(path)
	if err != nil {
		return nil, err
	}
	return onBlack(picture.CropInto(src, PanelW, PanelH, c), PanelW, PanelH), nil
}

func onBlack(img image.Image, w, h int) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(out, out.Bounds(), image.NewUniform(color.NRGBA{A: 0xff}), image.Point{}, draw.Src)
	if img != nil {
		draw.Draw(out, out.Bounds(), img, img.Bounds().Min, draw.Over)
	}
	return out
}

func loadPNG(path string) (image.Image, error) {
	img, err := picture.LoadPNG(path)
	if picture.IsOpenError(err) {
		return nil, err
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	return img, nil
}

func bgr(out []byte, at int, img *image.NRGBA, w, h int) {
	if img == nil {
		return
	}
	for y := 0; y < h; y++ {
		row := img.Pix[y*img.Stride:]
		for x := 0; x < w; x++ {
			p := row[x*4:]
			out[at], out[at+1], out[at+2] = p[2], p[1], p[0]
			at += 3
		}
	}
}

func keyData(img *image.NRGBA) []byte {
	out := make([]byte, keyImageLen)
	bgr(out, keyImageSkip, img, Side, Side)
	return out
}

func panelData(img *image.NRGBA) []byte {
	out := make([]byte, panelLen)
	bgr(out, 0, img, PanelW, PanelH)
	return out
}
