// SPDX-License-Identifier: GPL-2.0-or-later

package streamdeck

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
)

// The two pictures of the test, drawn here: a field of one color with a
// number in white. The digits are not the same when mirrored or turned, so
// a tester can say whether a picture is upright.

// digits are the digits the pictures use, 5 by 7 cells, top row first.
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
	digitCell = 8 // pixels per cell of a digit
	digitW    = 5 * digitCell
	digitH    = 7 * digitCell
	digitGap  = digitCell // between two digits

	// jpegQuality is the quality the pictures are encoded with.
	jpegQuality = 90
)

// The colors of the pictures.
var (
	fieldRed   = color.RGBA{200, 0, 0, 255}
	fieldGreen = color.RGBA{0, 140, 0, 255}
	digitWhite = color.RGBA{255, 255, 255, 255}
)

// drawKey draws a key's picture as the tester should see it: 96 by 96
// pixels of the field color with the number in white in the middle.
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

// rotate180 is the picture turned half a turn, which the Stream Deck XL
// page asks for before a key picture is uploaded.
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

// keyPicture is a key's picture as it is uploaded: turned half a turn and
// encoded as a JPEG.
func keyPicture(field color.RGBA, number string) ([]byte, error) {
	var b bytes.Buffer
	if err := jpeg.Encode(&b, rotate180(drawKey(field, number)), &jpeg.Options{Quality: jpegQuality}); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// KeyPictures are the two pictures of the test: red with 1 for the
// top-left key, green with 32 for the bottom-right key.
func KeyPictures() (one, thirtyTwo []byte, err error) {
	if one, err = keyPicture(fieldRed, "1"); err != nil {
		return nil, nil, err
	}
	if thirtyTwo, err = keyPicture(fieldGreen, "32"); err != nil {
		return nil, nil, err
	}
	return one, thirtyTwo, nil
}
