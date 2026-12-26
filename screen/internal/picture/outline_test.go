// SPDX-License-Identifier: GPL-2.0-or-later

package picture

import (
	"image/color"
	"testing"
)

func TestDimSymbolWithoutFrame(t *testing.T) {
	for _, a := range []uint8{255, 128} {
		s := Style{NoFrame: true, Dim: true, Color: color.NRGBA{255, 100, 50, 255}, Symbol: solid(32, 32, color.NRGBA{A: a})}
		img, err := RenderLarge(s)
		if err != nil {
			t.Fatal(err)
		}
		center := img.NRGBAAt(W*ss/2, H*ss/2)
		x := placementOf(s).symbol.Min.X
		edge := img.NRGBAAt(x-ss, H*ss/2)
		want := uint8(int(a) * dimPercent / 100)
		if center.A != want || center.R != 255 || edge != (color.NRGBA{A: want}) {
			t.Errorf("want red 255 and black edge, each at alpha %d", want)
		}
		for i := 3; i < len(img.Pix); i += 4 {
			if img.Pix[i] > want {
				t.Errorf("opacity %d exceeds %d", img.Pix[i], want)
				break
			}
		}
	}
}
