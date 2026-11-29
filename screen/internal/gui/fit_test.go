// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import "testing"

func TestHeightOf(t *testing.T) {
	cases := []struct {
		raw string
		px  int32
		ok  bool
	}{
		{`{"id":3,"call":"__height","args":912}`, 912, true},
		{`{"call":"__height","args":912.2}`, 913, true},
		// A height call that makes no sense is still not for Commander.
		{`{"call":"__height"}`, 0, true},
		{`{"call":"__height","args":"tall"}`, 0, true},
		{`{"call":"__height","args":0}`, 0, true},
		{`{"call":"__height","args":-40}`, 0, true},
		{`{"call":"__height","args":1e12}`, 0, true},
		{`{"call":"__height","args":{"h":5}}`, 0, true},
		{`{"id":9,"call":"__theme","args":"dark"}`, 0, false},
		{`{"id":1,"call":"state"}`, 0, false},
		{`{"id":1,"call":"__heights","args":900}`, 0, false},
		{`{`, 0, false},
		{``, 0, false},
	}
	for _, c := range cases {
		px, ok := heightOf(c.raw)
		if px != c.px || ok != c.ok {
			t.Errorf("heightOf(%s) = %d %v, want %d %v", c.raw, px, ok, c.px, c.ok)
		}
	}
}

func TestPagePixels(t *testing.T) {
	cases := []struct{ css, dpi, want int32 }{
		{800, 96, 800},
		{800, 120, 1000},
		{801, 120, 1002}, // 1001.25 rounds up: a pixel short would scroll
		{800, 144, 1200},
		{0, 96, 0},
	}
	for _, c := range cases {
		if got := pagePixels(c.css, c.dpi); got != c.want {
			t.Errorf("pagePixels(%d, %d) = %d, want %d", c.css, c.dpi, got, c.want)
		}
	}
}

func TestFitHeight(t *testing.T) {
	const frame, minH = 40, 600
	work := rect{0, 0, 1920, 1040}
	second := rect{1920, -200, 3840, 880} // a second screen, higher up
	cases := []struct {
		name    string
		content int32
		win     rect
		work    rect
		fixed   bool
		want    rect
	}{
		{"fits", 860, rect{370, 100, 1550, 860}, work, false,
			rect{370, 100, 1550, 1000}},
		{"fits exactly to the bottom of the work area", 900, rect{370, 100, 1550, 860}, work, false,
			rect{370, 100, 1550, 1040}},
		{"would stick out below, so it moves up", 900, rect{370, 140, 1550, 900}, work, false,
			rect{370, 100, 1550, 1040}},
		{"taller than the work area", 3000, rect{370, 140, 1550, 900}, work, false,
			rect{370, 0, 1550, 1040}},
		{"never shrinks", 500, rect{370, 140, 1550, 900}, work, false,
			rect{370, 140, 1550, 900}},
		{"already tall enough", 720, rect{370, 140, 1550, 900}, work, false,
			rect{370, 140, 1550, 900}},
		{"already as tall as the work area", 3000, rect{370, 0, 1550, 1040}, work, false,
			rect{370, 0, 1550, 1040}},
		{"maximised or sized by hand", 900, rect{370, 140, 1550, 900}, work, true,
			rect{370, 140, 1550, 900}},
		{"no height reported", 0, rect{370, 140, 1550, 900}, work, false,
			rect{370, 140, 1550, 900}},
		{"on a second screen", 900, rect{2000, 0, 3180, 760}, second, false,
			rect{2000, -60, 3180, 880}},
		{"taller than a second screen", 3000, rect{2000, 0, 3180, 760}, second, false,
			rect{2000, -200, 3180, 880}},
		{"hanging below the work area and tall enough", 500, rect{370, 600, 1550, 1360}, work, false,
			rect{370, 600, 1550, 1360}},
		{"hanging below the work area and growing", 800, rect{370, 600, 1550, 1360}, work, false,
			rect{370, 200, 1550, 1040}},
		{"a work area lower than the minimum", 900, rect{0, 0, 1180, 600}, rect{0, 0, 1280, 560}, false,
			rect{0, 0, 1180, 600}},
	}
	for _, c := range cases {
		got := fitHeight(c.content, frame, c.win, c.work, minH, c.fixed)
		if got != c.want {
			t.Errorf("%s: fitHeight(%d, %v, %v, fixed %v) = %v, want %v", c.name, c.content, c.win, c.work, c.fixed, got, c.want)
		}
		if got.left != c.win.left || got.right != c.win.right {
			t.Errorf("%s: the width changed: %v, was %v", c.name, got, c.win)
		}
	}
}

func TestSizeChanged(t *testing.T) {
	a := rect{100, 100, 1280, 860}
	for _, c := range []struct {
		name string
		b    rect
		want bool
	}{
		{"same", a, false},
		{"moved", rect{300, 50, 1480, 810}, false},
		{"taller", rect{100, 100, 1280, 900}, true},
		{"narrower", rect{100, 100, 1200, 860}, true},
		{"snapped to a side", rect{0, 0, 960, 1040}, true},
	} {
		if got := sizeChanged(a, c.b); got != c.want {
			t.Errorf("%s: sizeChanged = %v, want %v", c.name, got, c.want)
		}
	}
}
