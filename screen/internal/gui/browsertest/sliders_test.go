// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image/png"
	"math"
	"testing"
)

func init() { comparedTests = append(comparedTests, TestSlidersInTheColorsOfTheTheme) }

func (p *page) luminance(at point) float64 {
	p.t.Helper()
	var shot struct{ Data string }
	clip := object{"x": math.Floor(at.X), "y": math.Floor(at.Y), "width": 1, "height": 1, "scale": 1}
	if err := p.pipe.call(p.session, "Page.captureScreenshot", object{"format": "png", "clip": clip}, &shot); err != nil {
		p.t.Fatal(err)
	}
	data, err := base64.StdEncoding.DecodeString(shot.Data)
	if err != nil {
		p.t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		p.t.Fatal(err)
	}
	r, g, b, _ := img.At(img.Bounds().Min.X, img.Bounds().Min.Y).RGBA()
	part := func(v uint32) float64 {
		if c := float64(v) / 0xffff; c > 0.04045 {
			return math.Pow((c+0.055)/1.055, 2.4)
		} else {
			return c / 12.92
		}
	}
	return 0.2126*part(r) + 0.7152*part(g) + 0.0722*part(b)
}

func contrastOf(a, b float64) float64 { return (max(a, b) + 0.05) / (min(a, b) + 0.05) }

func TestSlidersInTheColorsOfTheTheme(t *testing.T) {
	alongside(t)
	for _, theme := range themes {
		for name, open := range byName(map[string]func(*page) string{
			"the brightness of the KB7":        func(p *page) string { p.visitTab("kb7", "lighting"); return ".lbright .brange" },
			"the brightness of the G703":       func(p *page) string { p.visitTab("g703", "g703:lighting"); return "#main .brange" },
			"the brightness of the DisplayPad": func(p *page) string { p.visitTab("displaypad", "displaypad:screen"); return padBrightness },
			"how long to hold":                 func(p *page) string { clicking(at(0), changeDoes, atAfter)(p); return ".bslide .brange" },
		}) {
			t.Run(theme+", "+name, func(t *testing.T) {
				t.Parallel()
				p := openPage(t, screen{theme: theme, width: 1150, height: 950})
				selector := open(p)
				p.middle(selector)
				p.setFocus(selector)
				p.press("Home", 0)
				for range 4 {
					p.press("ArrowRight", 0)
				}
				p.js("document.activeElement.blur()", nil)
				p.pointAway()
				p.drawn()
				is := p.side(selector)
				y := (is.Top + is.Bottom) / 2
				thumb := point{X: is.Left + 1, Y: y}
				var share float64
				p.js(`(function (n) { return (n.value - n.min) / (n.max - n.min); }(document.querySelector(`+text(t, selector)+`)))`, &share)
				thumb.X = is.Left + 8 + share*(is.Right-is.Left-16)
				card, empty, knob := p.luminance(point{X: is.Left + 20, Y: is.Top - 4}), p.luminance(point{X: is.Right - 12, Y: y}), p.luminance(thumb)
				if theme == "light" && contrastOf(empty, card) > 3 {
					t.Errorf("the empty part has %.2f:1 against its card, so it looks filled", contrastOf(empty, card))
				}
				if got := contrastOf(knob, card); got < 3 {
					t.Errorf("the knob has %.2f:1 against its card", got)
				}
				if got := contrastOf(knob, empty); got < 1.5 {
					t.Errorf("the knob has %.2f:1 against the empty part", got)
				}
				t.Log(fmt.Sprintf("card %.2f, empty %.2f:1, knob %.2f:1", card, contrastOf(empty, card), contrastOf(knob, card)))
			})
		}
	}
}
