// SPDX-License-Identifier: GPL-2.0-or-later

package picture

import (
	"image"
	"image/color"
	"math"
	"testing"

	"golang.org/x/image/math/fixed"
)

func TestMovedTextKeepsTheEarlierDrawing(t *testing.T) {
	at := Place{X: 0.3, Y: 0.4, Set: true}
	for name, c := range map[string]struct {
		s    Style
		want Shape
	}{
		"moved before":              {Style{Title: "Gear", TitleAt: at}, Keyboard},
		"moved on the key":          {Style{Title: "Gear", TitleAt: at, TitleOnKey: true}, DisplayPad},
		"moved on it under an icon": {Style{Title: "Gear", HasSymbol: true, TitleAt: at, TitleOnKey: true}, DisplayPad},
		"in its own place":          {Style{Title: "Gear"}, DisplayPad},
	} {
		if got := c.s.OnPad().Shape; got != c.want {
			t.Errorf("%s: shape %v, want %v", name, got, c.want)
		}
	}
}

func pixels(v fixed.Int26_6) float64 { return float64(v) / (64 * ss) }

var placedTitles = []string{"Files", "41%", "Quantum Jump", "Speed\n163 m/s", "Altitude above ground\n12,480.5 km"}

func eachKeyLook(run func(Style)) {
	for _, title := range placedTitles {
		for _, size := range []string{"", SizeSmall, SizeLarge} {
			for _, icon := range []bool{false, true} {
				for _, noFrame := range []bool{false, true} {
					s := Style{Title: title, TitleSize: size, HasSymbol: icon, NoFrame: noFrame}.OnPad()
					s.Title, s.TitleSize = FitTitle(s)
					run(s)
				}
			}
		}
	}
}

func keyLinesOf(t *testing.T, s Style) []titleLine {
	t.Helper()
	lines, err := titleLines(s)
	if err != nil || len(lines) == 0 {
		t.Fatalf("%+v: %d lines, %v", s, len(lines), err)
	}
	return lines
}

func TestMovedTextStandsAtItsPlace(t *testing.T) {
	eachKeyLook(func(s Style) {
		still := keyLinesOf(t, s)
		for _, at := range []Place{{0.5, 0.5, true}, {0.52, 0.45, true}, {0.5, 0.55, true}} {
			moved := s
			moved.TitleAt, moved.TitleOnKey = at, true
			lines := keyLinesOf(t, moved)
			if len(lines) != len(still) {
				t.Fatalf("%q: %d lines when moved, %d when not", s.Title, len(lines), len(still))
			}
			for i, l := range lines {
				if l.text != still[i].text || capHeight(l.face) != capHeight(still[i].face) {
					t.Errorf("%q: line %d is %q of %v when moved, %q of %v when not", s.Title, i, l.text, capHeight(l.face), still[i].text, capHeight(still[i].face))
				}
			}
			ink := linesInk(lines)
			x, y := pixels(ink.Min.X+ink.Max.X)/2, pixels(ink.Min.Y+ink.Max.Y)/2
			atEdge := pixels(ink.Min.X) < 3.1 || KeySide-pixels(ink.Max.X) < 3.1
			if math.Abs(x-at.X*KeySide) > 0.6 && !atEdge || math.Abs(y-at.Y*KeySide) > 1.5 {
				t.Errorf("%q, icon %t, no frame %t, size %q: the middle is at %.1f, %.1f, want %.1f, %.1f", s.Title, s.HasSymbol, s.NoFrame, s.TitleSize, x, y, at.X*KeySide, at.Y*KeySide)
			}
		}
	})
}

func TestMovedTextStaysClearOfTheEdge(t *testing.T) {
	eachKeyLook(func(s Style) {
		for _, at := range []Place{{0, 0, true}, {1, 0, true}, {0, 1, true}, {1, 1, true}} {
			s.TitleAt, s.TitleOnKey = at, true
			ink := linesInk(keyLinesOf(t, s))
			for _, room := range []float64{pixels(ink.Min.X), pixels(ink.Min.Y), KeySide - pixels(ink.Max.X), KeySide - pixels(ink.Max.Y)} {
				if room < 2.9 {
					t.Errorf("%q at %v: %.2f px of room to an edge", s.Title, at, room)
				}
			}
		}
	})
}

func TestNameStaysWhileTheValueChanges(t *testing.T) {
	s := Style{HasSymbol: true, TitleAt: Place{0.4, 0.4, true}, TitleOnKey: true}.OnPad()
	var first titleLine
	for i, value := range []string{"163 m/s", "12", "1,204", "-"} {
		s.Title = "Speed\n" + value
		name := keyLinesOf(t, s)[0]
		if i == 0 {
			first = name
		}
		if name.y != first.y || name.x != first.x {
			t.Errorf("with %s the name stands at %v, %v, was %v, %v", value, name.x, name.y, first.x, first.y)
		}
	}
}

func TestTextPlace(t *testing.T) {
	eachKeyLook(func(s Style) {
		at, ok := TextPlace(s)
		if !ok {
			t.Fatalf("%q has no place", s.Title)
		}
		moved := s
		moved.TitleAt, moved.TitleOnKey = at.Place, true
		before, after := linesInk(keyLinesOf(t, s)), linesInk(keyLinesOf(t, moved))
		for _, off := range []fixed.Int26_6{before.Min.X - after.Min.X, before.Min.Y - after.Min.Y, before.Max.X - after.Max.X, before.Max.Y - after.Max.Y} {
			if math.Abs(pixels(off)) > 3.5 || math.Abs(pixels(off)) > 0.1 && len(keyLinesOf(t, s)) == 1 {
				t.Errorf("%q, icon %t, no frame %t, size %q: picked up at %v it jumps %.2f px", s.Title, s.HasSymbol, s.NoFrame, s.TitleSize, at, pixels(off))
			}
		}
		if again, _ := TextPlace(moved); math.Abs(again.X-at.X) > 0.002 || math.Abs(again.Y-at.Y) > 0.002 {
			t.Errorf("%q is put at %v and says it stands at %v", s.Title, at, again)
		}
	})
	for name, s := range map[string]Style{"no text": {}, "a hidden text": {Title: "Gear", HideTitle: true}, "a font that is gone": {Title: "Gear", Font: "gone.ttf"}} {
		if at, ok := TextPlace(s.OnPad()); ok {
			t.Errorf("%s stands at %v", name, at)
		}
	}
	old := Style{Title: "Gear", HasSymbol: true, TitleAt: Place{0.4, 0.3, true}}.OnPad()
	if at, ok := TextPlace(old); !ok || math.Abs(at.X-0.4) > 0.01 || math.Abs(at.Y-0.3) > 0.02 {
		t.Errorf("a text moved before stands at %v, %t", at, ok)
	}
}

func TestMovedTextOverTheIconHasAnOutline(t *testing.T) {
	ink := color.NRGBA{R: 255, A: 255}
	s := Style{Title: "IIII", Color: ink, Symbol: solid(8, 8, color.NRGBA{A: 255}), TitleAt: Place{0.5, 0.35, true}, TitleOnKey: true}.OnPad()
	img, err := RenderLarge(s)
	if err != nil {
		t.Fatal(err)
	}
	icon := placementOf(s).symbol
	text := linesInk(keyLinesOf(t, s))
	at := image.Pt((text.Min.X - fixed.I(ss)).Round(), ((text.Min.Y + text.Max.Y) / 2).Round())
	if !at.In(icon) {
		t.Fatalf("%v is beside the icon at %v", at, icon)
	}
	if c := img.NRGBAAt(at.X, at.Y); c.R > 60 {
		t.Errorf("beside the letters the icon is %v, want black", c)
	}
	still := s
	still.TitleAt, still.TitleOnKey = Place{}, false
	if placementOf(still).symbol != icon {
		t.Error("the icon moves with the text")
	}
}
