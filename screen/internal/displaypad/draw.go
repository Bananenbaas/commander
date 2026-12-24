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

// KeyPicture draws a button as its key shows it, 102 x 102 and opaque: the
// part of its own picture its crop chooses, or the KB7's built-in style
// with its color, symbol and title, fitted. Both go into the part of the
// key inside its rim. The screens show no transparency, so what is not
// drawn is black. A nil button is a black key.
func KeyPicture(b *layout.Button) (*image.NRGBA, error) {
	if b == nil {
		return onBlack(nil, Side, Side), nil
	}
	if b.Picture != "" {
		src, err := loadPNG(b.Picture)
		if err != nil {
			return nil, err
		}
		return onBlack(insetCrop(src, b.Crop), Side, Side), nil
	}
	var sym image.Image
	if b.Symbol != "" {
		s, err := loadPNG(b.Symbol)
		if err != nil {
			return nil, err
		}
		sym = s
	}
	img, err := picture.Render(b.Style(sym))
	if err != nil {
		return nil, err
	}
	return onBlack(inset(img), Side, Side), nil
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

// Margin is how far a button's picture stays from each edge of its key. The
// rim of a key hides its outer pixels at a normal viewing angle (seen on our
// DisplayPad on 2026-12-02: a title drawn over the full 102 x 102 was not
// visible); Base Camp's own buttons keep 12 to 14 pixels clear on every side
// (decoded from capture 60).
const Margin = 13

// inset fits img into the part of a key that can be seen: Side minus Margin
// on every side, centered, on a Side x Side transparent image.
func inset(img image.Image) *image.NRGBA {
	return insetCrop(img, picture.Crop{})
}

// Inner is the side of the part of a key that can be seen: the space an
// own picture is cropped into.
const Inner = Side - 2*Margin

// insetCrop is inset with the part of img that c chooses: Fit for the
// zero Crop.
func insetCrop(img image.Image, c picture.Crop) *image.NRGBA {
	fitted := picture.CropInto(img, Inner, Inner, c)
	out := image.NewNRGBA(image.Rect(0, 0, Side, Side))
	draw.Draw(out, image.Rect(Margin, Margin, Margin+Inner, Margin+Inner), fitted, image.Point{}, draw.Src)
	return out
}

// LockPicture draws the part of the picture at path that c chooses (the
// zero Crop: all of it, fitted) over the whole panel, 800 x 240, on black.
func LockPicture(path string, c picture.Crop) (*image.NRGBA, error) {
	src, err := loadPNG(path)
	if err != nil {
		return nil, err
	}
	return onBlack(picture.CropInto(src, PanelW, PanelH, c), PanelW, PanelH), nil
}

// onBlack lays img over black, w x h; nil gives black.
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

// bgr writes the pixels of img, w x h, row by row from the top as blue,
// green, red into out from offset at.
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

// keyData is the data of one key image (nil: black).
func keyData(img *image.NRGBA) []byte {
	out := make([]byte, keyImageLen)
	bgr(out, keyImageSkip, img, Side, Side)
	return out
}

// panelData is the data of the whole panel (nil: black).
func panelData(img *image.NRGBA) []byte {
	out := make([]byte, panelLen)
	bgr(out, 0, img, PanelW, PanelH)
	return out
}
