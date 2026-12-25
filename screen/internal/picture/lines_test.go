// SPDX-License-Identifier: GPL-2.0-or-later

package picture

import (
	"errors"
	"image"
	"image/color"
	"strings"
	"testing"
)

func TestTitlesOnOneLineUnchanged(t *testing.T) {
	blue := color.NRGBA{0x00, 0xAA, 0xFF, 0xFF}
	at := func(x, y float64) Place { return Place{X: x, Y: y, Set: true} }
	for _, c := range []struct {
		s    Style
		want string
	}{
		{Style{Title: "Jump", TitleSize: SizeSmall}, "f6391709ad0dbfe35e9ac2f8247dc6c6c26add522927507a4f2b92bd3a0bf66f"},
		{Style{Title: "Jump", TitleSize: SizeLarge}, "2c4606b07eaca53d37d1720669f6ceac7f6e2539bd89aded575bb727ca8a0692"},
		{Style{Title: "Gyroscope Ég", TitleSize: SizeLarge}, "032787c2a01d10ef2aceece8af7ee5171901a88d06ca6b65c370cce1afba63d7"},
		{Style{Title: "Jump", TitleAt: at(0.5, 0.5)}, "5f803874c4748370a1dedf933b6fc73e767643af013401846f7473554866f568"},
		{Style{Title: "Quantum", TitleAt: at(0, 1), TitleSize: SizeLarge}, "e5e08f4e0792c81f7b7b738b6902faf0332d9ab1265955a0e4bad28cfac62a68"},
		{Style{Title: "163 m/s", TitleAt: at(0.4, 0.3), TitleSize: SizeSmall}, "8098ddf902dd51a27a7f95c8e12e1616a08388f3ec8cc328f03c7b458e50cbf4"},
		{Style{Title: "Jump", Font: "Orbitron"}, "ea069cd84116cc603117bb09e00f33011c0b0242da870c2f133f024600622e87"},
		{Style{Title: "Shields 74%", Font: "Rajdhani SemiBold", TitleAt: at(1, 0)}, "8f95443d1b1254d035db0b8dd08d271216f4d134545becdf05b34475500d7ca2"},
		{Style{Title: "Fuel 72%", Font: "Share Tech Mono", TitleSize: SizeSmall}, "9640654431a5fcb396d6fb215ab0bd3f7fd6ab70bc8133140fcdda15f506e03f"},
		{Style{Title: "  Two  spaces "}, "04609c8f8214cd1466d23754ab0de19842f27480fdf78bc51e05781dc1277756"},
	} {
		c.s.Color = blue
		img, err := Render(c.s)
		if err != nil {
			t.Fatal(err)
		}
		if got := pixHash(img); got != c.want {
			t.Errorf("%q (size %q, font %q, at %v): the picture changed: %s", c.s.Title, c.s.TitleSize, c.s.Font, c.s.TitleAt, got)
		}
	}
}

var (
	titleBlue = color.NRGBA{0x00, 0xAA, 0xFF, 0xFF}
	allSizes  = []string{"", SizeSmall, SizeMedium, SizeLarge}
	inFrame   = Place{X: 0.5, Y: 0.385, Set: true}
	frameArea = image.Rect(16, 7, 126, 107)
)

func drawTitled(t *testing.T, s Style) *image.NRGBA {
	t.Helper()
	s.Color = titleBlue
	img, err := Render(s)
	if err != nil {
		t.Fatalf("%q (size %q, font %q): %v", s.Title, s.TitleSize, s.Font, err)
	}
	return img
}

func whiteRows(img *image.NRGBA) []image.Rectangle {
	var out []image.Rectangle
	all := whiteBox(img)
	for y := all.Min.Y; y < all.Max.Y; y++ {
		row := whiteBox(img.SubImage(image.Rect(0, y, W, y+1)).(*image.NRGBA))
		if n := len(out); row.Empty() {
			continue
		} else if n > 0 && out[n-1].Max.Y == y {
			out[n-1] = out[n-1].Union(row)
		} else {
			out = append(out, row)
		}
	}
	return out
}

func TestANameAboveItsValue(t *testing.T) {
	for _, font := range Fonts() {
		for _, size := range allSizes {
			s := Style{Title: "163 kmh\n163 kmh", TitleSize: size, Font: font, TitleAt: inFrame}
			img := drawTitled(t, s)
			rows := whiteRows(img)
			if len(rows) != 2 {
				t.Errorf("size %q, font %q: %d lines, want 2", size, font, len(rows))
				continue
			}
			if name, value := rows[0], rows[1]; name.Dx() >= value.Dx() || name.Dy() >= value.Dy() {
				t.Errorf("size %q, font %q: the name is %v and the value %v", size, font, name.Size(), value.Size())
			}
			s.Title = "Speed\n163 m/s"
			if got := whiteBox(drawTitled(t, s)); !got.In(frameArea) {
				t.Errorf("size %q, font %q: the text at %v is outside the frame %v", size, font, got, frameArea)
			}
		}
	}
}

func TestTheValueGrowsWithTheTitleSize(t *testing.T) {
	last := 0
	for _, size := range []string{SizeSmall, SizeMedium, SizeLarge} {
		two := whiteRows(drawTitled(t, Style{Title: "Fuel\n85%", TitleSize: size, TitleAt: inFrame}))
		one := whiteBox(drawTitled(t, Style{Title: "85%", TitleSize: size, TitleAt: inFrame}))
		if len(two) != 2 || two[1].Dx() != one.Dx() || one.Dx() <= last {
			t.Errorf("%s: the value is %v with a name and %v alone", size, two, one)
		}
		last = one.Dx()
	}
}

func TestOnlyANameOrOnlyAValue(t *testing.T) {
	for _, size := range allSizes {
		for _, at := range []Place{{}, inFrame} {
			for title, alone := range map[string]string{"Speed\n": "Speed", "\nSpeed": "Speed", " \r\n Speed \n ": "Speed", "\n": "", " \n\n": ""} {
				s := Style{Title: title, TitleSize: size, TitleAt: at}
				got := pixHash(drawTitled(t, s))
				s.Title = alone
				if got != pixHash(drawTitled(t, s)) {
					t.Errorf("%q (size %q, at %v) isn't drawn as %q", title, size, at, alone)
				}
			}
		}
	}
}

func TestTheRestOfTheLinesIsTheValue(t *testing.T) {
	a := drawTitled(t, Style{Title: "Speed\n163\nm/s", TitleAt: inFrame})
	b := drawTitled(t, Style{Title: "Speed\n163 m/s", TitleAt: inFrame})
	if pixHash(a) != pixHash(b) {
		t.Error("a third line isn't a part of the value")
	}
}

func TestTwoLinesUnderTheFrame(t *testing.T) {
	for _, font := range Fonts() {
		for _, size := range allSizes {
			for _, title := range []string{"Speed\n163 m/s", "Gyrojag\ngyp jq", "\u00c9g \u00c5\n\u00c9g \u00c5"} {
				got := whiteBox(drawTitled(t, Style{Title: title, TitleSize: size, Font: font}))
				if !got.In(image.Rect(0, 111, W, H-1)) {
					t.Errorf("%q (size %q, font %q) is at %v", title, size, font, got)
				}
			}
		}
	}
}

func TestTheNameStaysWhereItIs(t *testing.T) {
	for _, at := range []Place{{}, inFrame, {X: 0.5, Y: 1, Set: true}, {X: 0.5, Y: 0, Set: true}} {
		for _, size := range allSizes {
			var first image.Rectangle
			for _, value := range []string{"163", "gyp", "...", "\u00c9g"} {
				rows := whiteRows(drawTitled(t, Style{Title: "Fuel\n" + value, TitleSize: size, TitleAt: at}))
				if first.Empty() {
					first = rows[0]
				}
				if rows[0].Min != first.Min {
					t.Errorf("size %q, at %v: the name is at %v with %q, and at %v with the first value", size, at, rows[0], value, first)
				}
			}
		}
	}
}

func TestTwoLinesStayInside(t *testing.T) {
	for _, size := range allSizes {
		const title = "Quantum fuel\n64 %"
		whole := whiteBox(drawTitled(t, Style{Title: title, TitleSize: size, TitleAt: Place{X: 0.5, Y: 0.5, Set: true}}))
		for _, at := range []Place{{X: 0, Y: 0, Set: true}, {X: 1, Y: 1, Set: true}, {X: 0, Y: 1, Set: true}, {X: 1, Y: 0, Set: true}} {
			got := whiteBox(drawTitled(t, Style{Title: title, TitleSize: size, TitleAt: at}))
			if got.Dx() < whole.Dx()-1 || got.Dy() < whole.Dy()-1 || !got.In(image.Rect(1, 1, W-1, H-1)) {
				t.Errorf("size %q, at %v: the text is at %v, in the middle it is %v", size, at, got, whole.Size())
			}
		}
	}
}

func TestTwoLinesThatDoNotFit(t *testing.T) {
	long := strings.Repeat("W", 40)
	for _, at := range []Place{{}, inFrame} {
		for _, title := range []string{"Speed\n163 m/s", long + "\n85%", "Fuel\n" + long, long + "\n" + long, long + "\n", "\n"} {
			s := Style{Title: title, TitleAt: at}
			fits, err := TitleFits(s)
			if err != nil {
				t.Fatal(err)
			}
			_, err = Render(s)
			if fits != (err == nil) || err != nil && !errors.Is(err, ErrTitleTooLong) || fits == strings.Contains(title, long) {
				t.Errorf("%.12q at %v: fits %v, drawn %v", title, at, fits, err)
			}
		}
	}
}

func TestALongNameAndValueAreCutAtTheEnd(t *testing.T) {
	for _, c := range []struct {
		name, value       string
		cutName, cutValue bool
	}{
		{"Speed", "163 m/s", false, false},
		{"Speed, or time left in quantum", "163 m/s", true, false},
		{"Plugin connection to the game", "Deliver 3/5 boxes to Area18", true, true},
		{"Speed", "Deliver 3/5 boxes to Area18 and take the empty ones back", false, true},
	} {
		for _, at := range []Place{{}, inFrame} {
			s := Style{Title: c.name + "\n" + c.value, TitleAt: at}
			title, size := FitTitle(s)
			name, value, _ := strings.Cut(title, "\n")
			if !strings.HasPrefix(c.name, name) || !strings.HasPrefix(c.value, value) || len(name) < 8 && c.cutName || len(value) < 8 && c.cutValue {
				t.Errorf("%q became %q", s.Title, title)
			}
			if inside := at.Set; inside && ((name != c.name) != c.cutName || (value != c.value) != c.cutValue) {
				t.Errorf("%q became %q; the name is cut: %v, the value: %v", s.Title, title, c.cutName, c.cutValue)
			}
			if want := (value != c.value); want && size != SizeSmall || !c.cutValue && size != "" {
				t.Errorf("%q is drawn at size %q", s.Title, size)
			}
			s.Title, s.TitleSize = title, size
			got := whiteBox(drawTitled(t, s))
			if at.Set && !got.In(frameArea) {
				t.Errorf("%q is at %v, outside the frame", title, got)
			}
		}
	}
}

func TestALongNameIsCutAtAWord(t *testing.T) {
	for title, want := range map[string]string{
		"Incoming missile warning\n-":             "Incoming missile\n-",
		"Speed, or time left in quantum\n163 m/s": "Speed, or time left in\n163 m/s",
		strings.Repeat("W", 40) + "\n85%":         strings.Repeat("W", 13) + "\n85%",
		"Speed\n163 m/s":                          "Speed\n163 m/s",
	} {
		s := Style{Title: title, TitleAt: inFrame}
		got, _ := FitTitle(s)
		if got != want {
			t.Errorf("%q became %q, want %q", title, got, want)
		}
		if cut, err := CutTitle(s); err != nil || cut != want {
			t.Errorf("%q was cut to %q, %v, want %q", title, cut, err, want)
		}
	}
}

func TestATitleOnOneLineIsCutAsBefore(t *testing.T) {
	for _, c := range []struct{ title, size, want, wantSize string }{
		{"Shields 74", SizeLarge, "Shields 74", SizeLarge},
		{strings.Repeat("W", 40), "", strings.Repeat("W", 15), SizeSmall},
		{"Deliver 3/5 boxes to Area18 and take the empty ones back", SizeLarge, "Deliver 3/5 boxes to Area18 a", SizeSmall},
	} {
		if title, size := FitTitle(Style{Title: c.title, TitleSize: c.size}); title != c.want || size != c.wantSize {
			t.Errorf("%q at %q became %q at %q", c.title, c.size, title, size)
		}
	}
	if title, size := FitTitle(Style{Title: "Jump", Font: "missing.ttf"}); title != "Jump" || size != "" {
		t.Errorf("with a font that is gone: %q at %q", title, size)
	}
}
