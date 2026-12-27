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

type Shape int

const (
	Keyboard Shape = iota
	DisplayPad
	KeySide = 76
)

func (device Shape) bounds() image.Rectangle {
	if device == DisplayPad {
		return image.Rect(0, 0, KeySide, KeySide)
	}
	return image.Rect(0, 0, W, H)
}

func (s Style) OnPad() Style {
	at := s.TitleAt
	if s.PictureText || !at.Set || s.TitleOnKey || at.X == 0.5 && at.Y == 0.5 && (!s.HasSymbol && s.Symbol == nil || s.HideTitle) {
		s.Shape = DisplayPad
	}
	return s
}

type placement struct {
	frame, symbol, room            image.Rectangle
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
	if s.NoFrame && !s.PictureText && !icon && p.at.X == 0.5 && p.at.Y == 0.5 {
		p.at = Place{}
	}
	if p.at.Set && !s.NoFrame {
		p.wide = 106
	}
	words := !s.HideTitle && strings.TrimSpace(s.Title) != ""
	if s.Shape == DisplayPad {
		return keyPlacement(s, size, icon, words)
	}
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
		p.titleY, p.twoTop, p.middle = 124, 105, !icon && !s.PictureText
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
	return withSymbol(p, s.SymbolSize, own, limit, W, y)
}

func withSymbol(p placement, sizePercent, own, limit, width, y int) placement {
	if sizePercent == 0 {
		sizePercent = own
	}
	side := int(math.Round(float64(min(sizePercent, limit)*width*ss) / 100))
	top := image.Pt(width*ss/2, y*ss).Sub(image.Pt(side/2, side/2))
	p.symbol = image.Rectangle{Min: top, Max: top.Add(image.Pt(side, side))}
	return p
}

func keyPlacement(s Style, size string, icon, words bool) placement {
	p := placement{room: image.Rect(4, 4, 72, 72), wide: 62, sizes: [2]int{26, 12}, over: [2]int{16, 10}}
	if !s.NoFrame {
		p.frame = DisplayPad.bounds()
	}
	if s.PictureText && !s.TitleAt.Set {
		p.at = Place{X: 0.5, Y: 1, Set: true}
	} else if s.TitleOnKey || s.PictureText {
		p.at = s.TitleAt
	}
	own, limit, y := 70, 73, 38
	name, _ := splitTitle(s.Title)
	switch {
	case !icon:
		if name != "" {
			p.sizes[0] = 22
		}
	case !words:
		if s.NoFrame {
			own, limit = 90, 100
		}
	case name != "":
		own, limit, y = 34, 36, 20
		p.room.Min.Y = 34
		p.sizes, p.over = [2]int{19, 11}, [2]int{13, 8}
	default:
		own, limit, y = 50, 54, 27
		p.room.Min.Y = 44
		p.sizes[0] = 21
	}
	if s.NoFrame {
		p.room.Min.X, p.room.Max.X, p.wide = 3, 73, 70
		p.sizes[0] += 4
		if icon && words {
			own, limit, y = 48, 55, 23
			if name != "" {
				own, limit, y = 35, 38, 17
			}
		}
	}
	switch size {
	case SizeSmall:
		p.sizes = [2]int{p.sizes[0] * 4 / 5, 10}
		p.over = [2]int{p.over[0] * 4 / 5, 8}
	case SizeLarge:
		p.sizes[0] += 6
		p.over[0] += 3
	}
	if !icon && name == "" && len([]rune(s.Title)) <= 3 {
		p.sizes[0] += 8
	}
	p = withSymbol(p, s.SymbolSize, own, limit, KeySide, y)
	if icon && words {
		p.room.Min.Y = max(p.room.Min.Y, (p.symbol.Max.Y+ss-1)/ss+1)
	}
	return p
}

const keySafeSum = 132

func (p placement) lineRooms(count int) []image.Rectangle {
	room := p.room
	band := func(top, bottom int) image.Rectangle { return image.Rect(room.Min.X, top, room.Max.X, bottom) }
	if room.Min.Y == 4 {
		switch count {
		case 2:
			return []image.Rectangle{band(9, 34), band(37, 58)}
		case 3:
			return []image.Rectangle{band(15, 29), band(29, 42), band(44, 61)}
		}
	}
	switch count {
	case 2:
		split := room.Min.Y + room.Dy()*2/5
		return []image.Rectangle{band(room.Min.Y, split), band(split+1, room.Max.Y)}
	case 3:
		height := room.Dy() * 3 / 10
		return []image.Rectangle{band(room.Min.Y, room.Min.Y+height), band(room.Min.Y+height, room.Min.Y+height*2), band(room.Min.Y+height*2+1, room.Max.Y)}
	}
	return []image.Rectangle{room}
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
