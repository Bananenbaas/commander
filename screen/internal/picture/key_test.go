// SPDX-License-Identifier: GPL-2.0-or-later

package picture

import (
	"image"
	"image/color"
	"strings"
	"testing"
)

func TestSquarePlacement(t *testing.T) {
	for _, c := range []struct {
		noFrame, hidden  bool
		title            string
		percent, side, y int
	}{
		{false, false, "Gear", 0, 152, 27},
		{false, false, "Gear", 100, 164, 27},
		{false, false, "Gear\nDown", 0, 103, 20},
		{false, false, "Gear\nDown", 100, 109, 20},
		{false, true, "Gear", 0, 213, 38},
		{false, false, "", 100, 222, 38},
		{true, false, "Gear", 10, 30, 23},
		{true, false, "Gear", 100, 167, 23},
		{true, false, "Gear\nDown", 100, 116, 17},
		{true, true, "Gear", 0, 274, 38},
		{true, true, "Gear", 100, 304, 38},
	} {
		s := Style{Title: c.title, HasSymbol: true, HideTitle: c.hidden, NoFrame: c.noFrame, SymbolSize: c.percent}.OnPad()
		p := placementOf(s)
		if p.frame.Empty() != c.noFrame || !c.noFrame && p.frame != image.Rect(0, 0, 76, 76) {
			t.Errorf("%+v: frame %v", c, p.frame)
		}
		if p.symbol.Dx() != c.side || p.symbol.Dy() != c.side || p.symbol.Min.X+c.side/2 != 38*ss || p.symbol.Min.Y+c.side/2 != c.y*ss {
			t.Errorf("%+v: symbol %v", c, p.symbol)
		}
	}
}

func TestKeyContentInsideFrame(t *testing.T) {
	symbol := solid(8, 8, color.NRGBA{A: 255})
	ink := color.NRGBA{R: 255, A: 255}
	frame := image.NewRGBA(image.Rect(0, 0, KeySide*ss, KeySide*ss))
	drawFrame(frame, DisplayPad.bounds(), ink)
	var outside []image.Point
	for y := range KeySide * ss {
		for x := range KeySide * ss {
			if frame.RGBAAt(x, y) != frame.RGBAAt(38*ss, 38*ss) {
				outside = append(outside, image.Pt(x, y))
			}
		}
	}
	for _, font := range Fonts() {
		for _, size := range []string{SizeSmall, SizeMedium, SizeLarge} {
			for _, icon := range []bool{false, true} {
				for _, value := range []string{"", "\n163 m/s"} {
					s := Style{Color: ink, Font: font, TitleSize: size, SymbolSize: 100}
					if icon {
						s.Symbol = symbol
					}
					for n := 1; n <= 40; n++ {
						s.Title = strings.Repeat("WgjA", 10)[:n] + value
						testKeyInk(t, s.OnPad(), frame, outside)
					}
				}
			}
		}
	}
}

func testKeyInk(t *testing.T, s Style, frame *image.RGBA, outside []image.Point) {
	t.Helper()
	original := s.Title
	s.Title, s.TitleSize = FitTitle(s)
	if s.Title == "" {
		t.Fatalf("%s %q lost the entire title", s.Font, original)
	}
	s.Color.G = 255
	dst := image.NewRGBA(frame.Bounds())
	copy(dst.Pix, frame.Pix)
	if s.Symbol != nil {
		drawSymbol(dst, s, placementOf(s).symbol)
	}
	if err := drawTitle(dst, s); err != nil {
		t.Fatalf("%s %q size %s icon %t fitted to %q: %v", s.Font, original, s.TitleSize, s.Symbol != nil, s.Title, err)
	}

	for _, at := range outside {
		if dst.RGBAAt(at.X, at.Y) != frame.RGBAAt(at.X, at.Y) {
			t.Fatalf("%s %q at %v touches the frame", s.Font, s.Title, at)
		}
	}
}

func TestKeyLinesAndSizes(t *testing.T) {
	for _, c := range []struct {
		title   string
		icon    bool
		heights []int
	}{
		{"Files", true, []int{15}},
		{"Discord", false, []int{16}},
		{"Eject", false, []int{18}},
		{"Speed\n163 m/s", true, []int{9, 13}},
		{"Speed\n163 m/s", false, []int{11, 15}},
		{"163 m/s", true, []int{14}},
		{"163 m/s", false, []int{15}},
		{"41%", false, []int{24}},
		{"Altitude above ground\n12,480.5 km", false, []int{9, 8, 10}},
		{"Quantum Jump", false, []int{13, 16}},
	} {
		s := Style{Title: c.title, HasSymbol: c.icon}.OnPad()
		lines, err := titleLines(s)
		if err != nil || len(lines) != len(c.heights) {
			t.Errorf("%s: %d lines, %v", s.Title, len(lines), err)
			continue
		}
		for i, line := range lines {
			height := float64(capHeight(line.face)) / (64 * ss)
			if want := float64(c.heights[i]); height < want-1 || height > want+1 {
				t.Errorf("%q, line %q: %.2f px, want about %.0f", s.Title, line.text, height, want)
			}
			line.face.Close()
		}
	}
}
