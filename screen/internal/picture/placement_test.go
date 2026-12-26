// SPDX-License-Identifier: GPL-2.0-or-later

package picture

import (
	"bytes"
	"image"
	"image/color"
	"testing"
)

func TestButtonPlacement(t *testing.T) {
	for _, c := range []struct {
		free, hidden bool
		size         int
		frame        image.Rectangle
		center, side int
	}{
		{false, false, 0, image.Rect(12, 3, 130, 111), 57, 84 * ss},
		{false, false, 100, image.Rect(12, 3, 130, 111), 57, 398},
		{false, true, 0, image.Rect(4, 7, 138, 141), 74, 398},
		{false, true, 90, image.Rect(4, 7, 138, 141), 74, 454},
		{true, false, 0, image.Rectangle{}, 54, 398},
		{true, false, 85, image.Rectangle{}, 54, 426},
		{true, true, 0, image.Rectangle{}, 74, 511},
		{true, true, 100, image.Rectangle{}, 74, 568},
	} {
		s := Style{Title: "Gear", Symbol: image.White, NoFrame: c.free, HideTitle: c.hidden, SymbolSize: c.size}
		got := placementOf(s)
		if got.frame != c.frame || got.symbol.Dy() != c.side || got.symbol.Min.Y != c.center*ss-c.side/2 || got.symbol.Min.X+got.symbol.Dx()/2 != W*ss/2 {
			t.Errorf("%+v: %+v", c, got)
		}
	}
}

func TestSymbolSizeStopsAtTheLimit(t *testing.T) {
	for _, c := range []struct {
		free, hidden bool
		limit        int
	}{{false, false, 70}, {false, true, 80}, {true, false, 75}, {true, true, 100}} {
		s := Style{
			NoFrame: c.free, HideTitle: c.hidden, Title: "Gear",
			Symbol: solid(24, 24, color.NRGBA{A: 255}), Color: color.NRGBA{R: 255, A: 255},
		}
		pixels := func(size int) []byte {
			s.SymbolSize = size
			img, err := Render(s)
			if err != nil {
				t.Fatal(err)
			}
			return img.Pix
		}
		at := pixels(c.limit)
		if bytes.Equal(at, pixels(c.limit-1)) || !bytes.Equal(at, pixels(100)) {
			t.Errorf("frame %v, hidden %v: expected a limit of %d", !c.free, c.hidden, c.limit)
		}
	}
}

func TestInkContrast(t *testing.T) {
	for _, c := range []struct{ ink, edge color.NRGBA }{
		{color.NRGBA{}, color.NRGBA{A: 255}},
		{color.NRGBA{A: 255}, color.NRGBA{255, 255, 255, 255}},
		{color.NRGBA{255, 154, 60, 255}, color.NRGBA{A: 255}},
	} {
		_, edge := titleInk(c.ink)
		if edge != c.edge {
			t.Errorf("%v: outline %v", c.ink, edge)
		}
	}
}

func TestFreeTitleRoom(t *testing.T) {
	s := Style{Title: "Gear\nWWWWWWWWWW", TitleAt: Place{Set: true, X: 0.5, Y: 0.25}}
	old, err := CutTitle(s)
	if err != nil || old == s.Title {
		t.Fatalf("framed: %q, %v", old, err)
	}
	s.NoFrame = true
	got, err := CutTitle(s)
	if err != nil || got != s.Title {
		t.Errorf("without a frame: %q, %v", got, err)
	}
	if got, _ := FitTitle(s); got != s.Title {
		t.Errorf("FitTitle: %q", got)
	}
	if got, _, err := FitName(s); err != nil || got != s.Title {
		t.Errorf("FitName: %q, %v", got, err)
	}
}
