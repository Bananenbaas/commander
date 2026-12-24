// SPDX-License-Identifier: GPL-2.0-or-later

package streamdeck

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
)

var digits = map[rune][7]string{
	'1': {
		"..#..",
		".##..",
		"..#..",
		"..#..",
		"..#..",
		"..#..",
		".###.",
	},
	'2': {
		".###.",
		"#...#",
		"....#",
		"...#.",
		"..#..",
		".#...",
		"#####",
	},
	'3': {
		"####.",
		"....#",
		"....#",
		".###.",
		"....#",
		"....#",
		"####.",
	},
}

const (
	digitCell = 8
	digitW    = 5 * digitCell
	digitH    = 7 * digitCell
	digitGap  = digitCell

	jpegQuality = 90
)

var (
	fieldRed   = color.RGBA{200, 0, 0, 255}
	fieldGreen = color.RGBA{0, 140, 0, 255}
	digitWhite = color.RGBA{255, 255, 255, 255}
)

func drawKey(field color.RGBA, number string) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, KeySize, KeySize))
	draw.Draw(img, img.Bounds(), image.NewUniform(field), image.Point{}, draw.Src)
	width := len(number)*digitW + (len(number)-1)*digitGap
	x0, y0 := (KeySize-width)/2, (KeySize-digitH)/2
	for i, d := range number {
		left := x0 + i*(digitW+digitGap)
		for row, line := range digits[d] {
			for col, c := range line {
				if c != '#' {
					continue
				}
				cell := image.Rect(left+col*digitCell, y0+row*digitCell, left+(col+1)*digitCell, y0+(row+1)*digitCell)
				draw.Draw(img, cell, image.NewUniform(digitWhite), image.Point{}, draw.Src)
			}
		}
	}
	return img
}

func rotate180(src *image.RGBA) *image.RGBA {
	b := src.Bounds()
	dst := image.NewRGBA(b)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			dst.SetRGBA(b.Max.X-1-(x-b.Min.X), b.Max.Y-1-(y-b.Min.Y), src.RGBAAt(x, y))
		}
	}
	return dst
}

func keyPicture(field color.RGBA, number string) ([]byte, error) {
	var b bytes.Buffer
	if err := jpeg.Encode(&b, rotate180(drawKey(field, number)), &jpeg.Options{Quality: jpegQuality}); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func KeyPictures() (one, thirtyTwo []byte, err error) {
	if one, err = keyPicture(fieldRed, "1"); err != nil {
		return nil, nil, err
	}
	if thirtyTwo, err = keyPicture(fieldGreen, "32"); err != nil {
		return nil, nil, err
	}
	return one, thirtyTwo, nil
}
