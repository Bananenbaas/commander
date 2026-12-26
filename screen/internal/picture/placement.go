// SPDX-License-Identifier: GPL-2.0-or-later

package picture

import (
	"image"
	"image/color"
	"math"
	"strings"
)

var titleSizes = map[string][2]int{
	SizeSmall:  {17, 13},
	SizeMedium: {maxTitle, minTitle},
	SizeLarge:  {30, minTitle},
}

var nameSizes = map[string][2]int{
	SizeSmall:  {12, 11},
	SizeMedium: {16, 12},
	SizeLarge:  {21, 12},
}

type placement struct {
	frame, symbol                  image.Rectangle
	titleY, twoTop, wide, freeSize int
	sizes, over                    [2]int
	at                             Place
	middle                         bool
}

func placementOf(s Style) placement {
	size := s.TitleSize
	if size == "" {
		size = SizeMedium
	}
	p := placement{
		titleY: (bandTop + bandBot) / 2, twoTop: 111, wide: titleMaxW, at: s.TitleAt,
		sizes: titleSizes[size], over: nameSizes[size],
	}
	icon := s.Symbol != nil || s.HasSymbol
	if s.NoFrame && !icon && p.at.X == 0.5 && p.at.Y == 0.5 {
		p.at = Place{}
	}
	if p.at.Set && !s.NoFrame {
		p.wide = 106
	}
	words := !s.HideTitle && strings.TrimSpace(s.Title) != ""
	original := !s.NoFrame && !s.HideTitle && s.SymbolSize == 0 && s.TitleColor.A == 0
	var own, limit, y int
	switch {
	case original || !s.NoFrame && (words || !icon):
		p.frame = image.Rect(12, 3, 130, p.twoTop)
		own, limit, y = 60, 70, 57
	case !s.NoFrame:
		p.frame = image.Rect(4, 7, 138, 141)
		own, limit, y = 70, 80, H/2
	case words:
		own, limit, y = 70, 75, 54
	default:
		own, limit, y = 90, 100, H/2
	}
	if s.NoFrame {
		p.titleY, p.twoTop, p.middle = 124, 105, !icon
		free, center := 32, 44
		switch size {
		case SizeSmall:
			free, center = 24, 32
		case SizeLarge:
			free, center = 40, 56
		}
		p.sizes[0], p.freeSize = free, free
		if p.middle {
			p.titleY = H / 2
			p.sizes[0] = center
			p.over = p.sizes
		} else if name, _ := splitTitle(s.Title); name != "" {
			p.sizes = [2]int{int(math.Round(float64(free) * 0.82)), minTitle}
			p.over = [2]int{int(math.Round(float64(free) * 0.56)), 12}
		}
	}
	if original || !s.NoFrame && words && s.SymbolSize == 0 {
		p.symbol = image.Rect(24*ss, 15*ss, 118*ss, 99*ss)
		return p
	}
	sizePercent := s.SymbolSize
	if sizePercent == 0 {
		sizePercent = own
	}
	side := int(math.Round(float64(min(sizePercent, limit)*W*ss) / 100))
	top := image.Pt(W*ss/2, y*ss).Sub(image.Pt(side/2, side/2))
	p.symbol = image.Rectangle{Min: top, Max: top.Add(image.Pt(side, side))}
	return p
}

func titleInk(ink color.NRGBA) (color.NRGBA, color.NRGBA) {
	black, white := color.NRGBA{A: 255}, color.NRGBA{255, 255, 255, 255}
	if ink.A == 0 {
		return white, black
	}
	linear := func(c uint8) float64 {
		v := float64(c) / 255
		if v <= 0.04045 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	light := 0.2126*linear(ink.R) + 0.7152*linear(ink.G) + 0.0722*linear(ink.B)
	if light+0.05 >= 0.23 {
		return ink, black
	}
	return ink, white
}
