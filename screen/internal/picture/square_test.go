// SPDX-License-Identifier: GPL-2.0-or-later

package picture

import (
	"image"
	"testing"
)

func TestKeyboardBeforeSquareKeys(t *testing.T) {
	s := Style{Title: "Jump", TitleAt: Place{Set: true, X: 0.31, Y: 0.64}}
	s.Color.G, s.Color.B, s.Color.A = 170, 255, 255
	for _, c := range []struct {
		render func(Style) (*image.NRGBA, error)
		want   string
	}{{Render, "37f4a4ae6227e1cccdae8ed7512d955f647da79a4a554cd5678c5499cb4f8dcb"}, {RenderLarge, "9f6afa11f5dda0a1d7919a94aa9fe6b89bfb3aadd675fed311e795d518c49547"}} {
		img, err := c.render(s)
		if err != nil {
			t.Fatal(err)
		}
		if got := pixHash(img); got != c.want {
			t.Errorf("keyboard: %s", got)
		}
	}
}
