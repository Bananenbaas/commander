// SPDX-License-Identifier: GPL-2.0-or-later

package icon

import (
	"image"
	"image/color"
)

var BatterySizes = []int{16, 20, 24, 32}

var (
	BatteryOutline  = color.NRGBA{240, 242, 250, 255}
	BatteryUnknown  = color.NRGBA{128, 132, 144, 255}
	BatteryInside   = color.NRGBA{30, 32, 40, 255}
	BatteryFull     = color.NRGBA{61, 200, 90, 255}
	BatteryLow      = color.NRGBA{255, 160, 32, 255}
	BatteryCritical = color.NRGBA{214, 48, 48, 255}
	BatteryCharging = color.NRGBA{77, 178, 255, 255}
)

func BatteryBar(percent int, charging bool) color.NRGBA {
	switch {
	case charging:
		return BatteryCharging
	case percent < 15:
		return BatteryCritical
	case percent < 30:
		return BatteryLow
	}
	return BatteryFull
}

type batteryBox struct {
	body, nub, bar image.Rectangle
	line           int
}

func batteryShape(size int) batteryBox {
	u := 1
	if size >= 32 {
		u = size / 16
	}
	bodyW := size - u
	bodyH := (size*5 + 4) / 8
	top := (size - bodyH) / 2
	nubH := bodyH / 2
	if (bodyH-nubH)%2 != 0 {
		nubH++
	}
	nubTop := top + (bodyH-nubH)/2
	return batteryBox{
		body: image.Rect(0, top, bodyW, top+bodyH),
		nub:  image.Rect(bodyW, nubTop, size, nubTop+nubH),
		bar:  image.Rect(2*u, top+2*u, bodyW-2*u, top+bodyH-2*u),
		line: u,
	}
}

func DrawBattery(size int, percent int, charging bool) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	b := batteryShape(size)
	outline := BatteryOutline
	if percent < 0 {
		outline = BatteryUnknown
	}
	fill := func(r image.Rectangle, c color.NRGBA) {
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X; x++ {
				img.SetNRGBA(x, y, c)
			}
		}
	}
	fill(b.body, outline)
	fill(b.nub, outline)
	fill(b.body.Inset(b.line), BatteryInside)
	if w := barWidth(b.bar.Dx(), percent); w > 0 {
		bar := b.bar
		bar.Max.X = bar.Min.X + w
		fill(bar, BatteryBar(percent, charging))
	}
	return img
}

func barWidth(room, percent int) int {
	if percent <= 0 {
		return 0
	}
	if percent > 100 {
		percent = 100
	}
	w := (room*percent + 50) / 100
	if w < 1 {
		w = 1
	}
	return w
}

func BatteryICO(sizes []int, percent int, charging bool) ([]byte, error) {
	return pack(sizes, func(s int) *image.NRGBA { return DrawBattery(s, percent, charging) })
}
