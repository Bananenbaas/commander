// SPDX-License-Identifier: GPL-2.0-or-later

package picture

import (
	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"
)

const keyEdge = 3

func TextPlace(s Style) (Place, bool) {
	if s.HideTitle {
		return Place{}, false
	}
	lines, err := titleLines(s)
	if err != nil || len(lines) == 0 {
		return Place{}, false
	}
	defer func() {
		for _, l := range lines {
			l.face.Close()
		}
	}()
	ink := linesInk(lines)
	x, y := (ink.Min.X+ink.Max.X)/2, (ink.Min.Y+ink.Max.Y)/2
	if s.Shape == DisplayPad {
		own, middle := placementOf(s).inRooms(lines)
		y = middle + lines[0].y - own[0]
	}
	size := s.Shape.bounds().Size()
	return Place{X: partOf(x, size.X), Y: partOf(y, size.Y), Set: true}, true
}

func (p placement) moveTo(lines []titleLine) {
	own, middle := p.inRooms(lines)
	for i := range lines {
		lines[i].x += alongside(p.at.X, KeySide) - fixed.I(KeySide*ss)/2
		lines[i].y = own[i] + alongside(p.at.Y, KeySide) - middle
	}
	ink := linesInk(lines)
	whole, pad := fixed.I(KeySide*ss), fixed.I(keyEdge*ss)
	x, y := keepClear(0, ink.Min.X, ink.Max.X, whole, pad), keepClear(0, ink.Min.Y, ink.Max.Y, whole, pad)
	for i := range lines {
		lines[i].x += x
		lines[i].y += y
	}
}

func (p placement) inRooms(lines []titleLine) (own []fixed.Int26_6, middle fixed.Int26_6) {
	rooms := p.lineRooms(len(lines))
	for i, l := range lines {
		center := fixed.I((rooms[i].Min.Y+rooms[i].Max.Y)*ss) / 2
		ink, _ := font.BoundString(l.face, l.text)
		own = append(own, center-(ink.Min.Y+ink.Max.Y)/2)
		half := capHeight(l.face) / 2
		if i == 0 {
			middle = center - half
		}
		if i == len(lines)-1 {
			middle = (middle + center + half) / 2
		}
	}
	return own, middle
}

func linesInk(lines []titleLine) fixed.Rectangle26_6 {
	var all fixed.Rectangle26_6
	for _, l := range lines {
		ink, _ := font.BoundString(l.face, l.text)
		all = all.Union(ink.Add(fixed.Point26_6{X: l.x, Y: l.y}))
	}
	return all
}

func partOf(at fixed.Int26_6, whole int) float64 {
	return clamp01(float64(at) / float64(whole*ss*64))
}
