// SPDX-License-Identifier: GPL-2.0-or-later

package picture

import (
	"strings"

	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"
)

func (w *wording) wrap() {
	if w.name != "" || len(w.text) > 256 {
		return
	}
	parts := strings.Fields(w.text)
	if len(parts) < 2 {
		return
	}
	best := w.largest(w.text)
	if best >= w.freeSize {
		return
	}
	for i := 1; i < len(parts); i++ {
		left, right := strings.Join(parts[:i], " "), strings.Join(parts[i:], " ")
		if px := min(w.largest(left), w.largest(right)); px > best {
			best, w.name, w.text = px, left, right
		}
	}
}

func (w wording) largest(text string) int {
	fc, px, err := w.face(text, w.sizes[0], w.sizes[1])
	if err != nil {
		return 0
	}
	fc.Close()
	return px
}

func (w wording) centered() ([]titleLine, error) {
	size := min(w.largest(w.name), w.largest(w.text))
	if size == 0 {
		return nil, ErrTitleTooLong
	}
	x, y := fixed.I(W*ss)/2, fixed.I(w.titleY*ss)
	if w.at.Set {
		x, y = alongside(w.at.X, W), alongside(w.at.Y, H)
	}
	gap := fixed.I(size * ss)
	lines := make([]titleLine, 0, 2)
	var top, bottom fixed.Int26_6
	for i, text := range []string{w.name, w.text} {
		fc, err := newFace(w.font, size)
		if err != nil {
			return nil, err
		}
		bounds, wide := font.BoundString(fc, text)
		at := keepInside(x-wide/2, bounds.Min.X, bounds.Max.X, fixed.I(W*ss))
		base := capHeight(fc)/2 - gap/2 + fixed.Int26_6(i)*gap
		lines = append(lines, titleLine{fc, text, at, base})
		top, bottom = min(top, base+bounds.Min.Y), max(bottom, base+bounds.Max.Y)
	}
	y = keepInside(y, top, bottom, fixed.I(H*ss))
	for i := range lines {
		lines[i].y += y
	}
	return lines, nil
}
