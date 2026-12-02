// SPDX-License-Identifier: GPL-2.0-or-later

package icon

import (
	"image"
	"image/color"
)

// BatterySizes are the sizes of the battery icon's ICO file: the small icon
// of the notification area at 100 % to 200 % scaling.
var BatterySizes = []int{16, 20, 24, 32}

// The colours of the battery icon.
var (
	BatteryOutline  = color.NRGBA{240, 242, 250, 255} // the outline and the nub
	BatteryUnknown  = color.NRGBA{128, 132, 144, 255} // the outline and the nub while the level is not known
	BatteryInside   = color.NRGBA{30, 32, 40, 255}    // behind the bar
	BatteryFull     = color.NRGBA{61, 200, 90, 255}   // green: 30 % and more
	BatteryLow      = color.NRGBA{255, 160, 32, 255}  // orange: below 30 %
	BatteryCritical = color.NRGBA{214, 48, 48, 255}   // red: below 15 %
	BatteryCharging = color.NRGBA{77, 178, 255, 255}  // blue: while charging
)

// BatteryBar is the colour of the bar for a level in percent: blue while
// charging, else green, orange below 30 and red below 15.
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

// batteryBox is the battery's shape at one size, in whole pixels: the body
// with its outline, the nub on its right and the room for the bar.
type batteryBox struct {
	body, nub, bar image.Rectangle
	line           int // width of the outline and of the gap around the bar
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

// DrawBattery draws a horizontal battery at size x size pixels, its nub on
// the right: a white outline and a bar inside that fills with percent, in
// the colour of BatteryBar. A percent below 0 is a level that is not known:
// the outline is grey and there is no bar. Outside the battery the picture
// is clear.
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

// barWidth is how many of the room pixels the bar takes at percent:
// at least one for any level above 0, none for 0 or a level not known.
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

// BatteryICO is an ICO file of DrawBattery at the sizes given.
func BatteryICO(sizes []int, percent int, charging bool) ([]byte, error) {
	return pack(sizes, func(s int) *image.NRGBA { return DrawBattery(s, percent, charging) })
}
