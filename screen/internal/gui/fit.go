// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"encoding/json"
	"math"
)

// heightCall is the call the page posts when it does not fit in the window;
// like themeCall it is answered by the window itself.
const heightCall = "__height"

// maxPageHeight is the tallest page, in CSS pixels, a height call is
// believed to ask for.
const maxPageHeight = 100000

// rect is RECT: the bounds of a window or of a screen's work area.
type rect struct{ left, top, right, bottom int32 }

// heightOf reports whether raw is the "__height" call and, if so, the
// height in CSS pixels the page needs to show without scrolling. A height
// call whose args make no sense gives 0, which changes nothing.
func heightOf(raw string) (px int32, ok bool) {
	var pc struct {
		Call string          `json:"call"`
		Args json.RawMessage `json:"args"`
	}
	if json.Unmarshal([]byte(raw), &pc) != nil || pc.Call != heightCall {
		return 0, false
	}
	var v float64
	if json.Unmarshal(pc.Args, &v) != nil || v < 1 || v > maxPageHeight {
		return 0, true
	}
	return int32(math.Ceil(v)), true
}

// pagePixels turns CSS pixels of the page into pixels of the screen at dpi,
// rounded up: a pixel short would leave the page scrolling.
func pagePixels(css, dpi int32) int32 {
	return int32((int64(css)*int64(dpi) + 95) / 96)
}

// fitHeight returns the bounds that let a window at win show content pixels
// of page under frame pixels of title bar and border. The window only grows:
// it keeps its width and its top edge, is never taller than the work area,
// and moves up when it would stick out below the work area. fixed (the
// window is maximised, or the player sized it by hand) leaves it as it is.
func fitHeight(content, frame int32, win, work rect, minHeight int32, fixed bool) rect {
	if fixed || content <= 0 {
		return win
	}
	h := min(content+frame, work.bottom-work.top)
	h = max(h, minHeight)
	if h <= win.bottom-win.top {
		return win
	}
	out := win
	if out.top+h > work.bottom {
		out.top = max(work.top, work.bottom-h)
	}
	out.bottom = out.top + h
	return out
}

// sizeChanged reports whether a window that was at before has another size
// at after; a move alone is no change.
func sizeChanged(before, after rect) bool {
	return before.right-before.left != after.right-after.left ||
		before.bottom-before.top != after.bottom-after.top
}
