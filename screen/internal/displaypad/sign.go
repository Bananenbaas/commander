// SPDX-License-Identifier: GPL-2.0-or-later

package displaypad

import (
	"image/color"
	"math"
	"sync"
)

const (
	signLeft  = 60.0
	signTop   = 11.0
	signScale = 30.0 / 16
	signRound = 0.8 * signScale
	signEdge  = 2.0
	signDim   = 0.4
)

var signColor = color.NRGBA{R: 0xff, G: 0x9a, B: 0x3d, A: 0xff}

type point struct{ x, y float64 }

func onSign(x, y float64) point { return point{signLeft + x*signScale, signTop + y*signScale} }

func toLine(p, a, b point) float64 {
	dx, dy := b.x-a.x, b.y-a.y
	along := 0.0
	if length := dx*dx + dy*dy; length > 0 {
		along = min(max(((p.x-a.x)*dx+(p.y-a.y)*dy)/length, 0), 1)
	}
	return math.Hypot(p.x-a.x-along*dx, p.y-a.y-along*dy)
}

func toTriangle(p, a, b, c point) float64 {
	side := func(from, to point) float64 { return (to.x-from.x)*(p.y-from.y) - (to.y-from.y)*(p.x-from.x) }
	away := min(toLine(p, a, b), toLine(p, b, c), toLine(p, c, a))
	if side(a, b) > 0 && side(b, c) > 0 && side(c, a) > 0 {
		return -away
	}
	return away
}

func covers(away float64) float64 { return min(max(0.5-away, 0), 1) }

type signPixel struct{ keep, add float64 }

var signPixels = sync.OnceValue(func() *[Side * Side]signPixel {
	top, right, left := onSign(8, 2.1), onSign(14.6, 13.9), onSign(1.4, 13.9)
	lineTop, lineEnd, dot := onSign(8, 6.15), onSign(8, 9.15), onSign(8, 12.15)
	out := new([Side * Side]signPixel)
	for i := range out {
		p := point{float64(i%Side) + 0.5, float64(i/Side) + 0.5}
		away := toTriangle(p, top, right, left) - signRound
		edge, triangle := covers(away-signEdge), covers(away)
		mark := max(covers(toLine(p, lineTop, lineEnd)-0.95*signScale), covers(toLine(p, dot, dot)-1.1*signScale))
		out[i] = signPixel{
			keep: (1 - signDim) * (1 - edge) * (1 - triangle) * (1 - mark),
			add:  triangle * (1 - mark),
		}
	}
	return out
})

func withSign(data []byte) []byte {
	out := append([]byte(nil), data...)
	for i, px := range signPixels() {
		at := out[keyImageSkip+3*i:]
		for j, c := range [3]uint8{signColor.B, signColor.G, signColor.R} {
			at[j] = uint8(math.Round(px.keep*float64(at[j]) + px.add*float64(c)))
		}
	}
	return out
}
