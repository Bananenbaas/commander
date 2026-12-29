// SPDX-License-Identifier: GPL-2.0-or-later

package everest

import (
	"bytes"
	"slices"

	"github.com/Bananenbaas/commander/screen/internal/layout"
)

const (
	Vendor    = 0x3282
	Product   = 0x0001
	reportLen = 64
)

type effect struct {
	code       byte
	speed      [5]byte
	directions map[string]byte
}

var effects = map[string]effect{
	"color":     {code: 0},
	"breathing": {1, [5]byte{4, 3, 2, 1, 0}, nil},
	"reactive":  {3, [5]byte{5, 4, 3, 1, 0}, nil},
	"wave":      {4, [5]byte{10, 9, 8, 7, 6}, map[string]byte{"right": 0, "down": 2, "left": 4, "up": 6}},
	"yeti":      {6, [5]byte{10, 8, 5, 3, 0}, nil},
	"tornado":   {7, [5]byte{10, 9, 8, 7, 6}, map[string]byte{"clockwise": 9, "counterclockwise": 10}},
	"matrix":    {9, [5]byte{20, 15, 10, 5, 0}, nil},
	"off":       {code: 12},
}

func stateCommand() []byte {
	r := make([]byte, reportLen)
	r[0], r[1] = 0x11, 0x14
	return r
}

func lightingCommand(l layout.EverestLighting) []byte {
	if l.Check() != nil {
		return nil
	}
	e := effects[l.Effect]
	r := make([]byte, reportLen)
	copy(r, []byte{0x14, 0x2c, e.code, 0, 0xff, byte(l.Brightness), 0, 0xff, 0xff})
	if l.Speed != 0 {
		r[4] = e.speed[l.Speed-1]
	}
	a, _ := layout.EverestRGB(l.Color)
	b, _ := layout.EverestRGB(l.Color2)
	switch l.Effect {
	case "off":
		r[6] = 0xff
	case "wave", "tornado":
		r[7] = e.directions[l.Direction]
		switch l.Kind {
		case "one":
			r[8], r[9], r[10], r[14] = 0, 1, 100, 0xff
			copy(r[11:], a[:])
		case "two":
			r[8], r[9] = 2, 4
			for i, c := range [][3]byte{a, b, a, b} {
				r[10+i*4] = byte((i + 1) * 25)
				copy(r[11+i*4:], c[:])
			}
		case "rainbow":
			r[6], r[8], r[10], r[14] = 2, 2, 0xff, 0xff
		}
	case "breathing":
		if l.Kind == "two" {
			r[6] = 0x10
		}
		if l.Kind == "rainbow" {
			r[6] = 2
		}
		copy(r[9:], a[:])
		copy(r[12:], b[:])
	default:
		copy(r[9:], a[:])
		copy(r[18:], b[:])
	}
	return r
}

func Allowed(r []byte) bool {
	if len(r) != reportLen {
		return false
	}
	if bytes.Equal(r, stateCommand()) || pcAllowed(r) {
		return true
	}
	if r[0] != 0x14 || r[1] != 0x2c || r[3] != 0 || r[5] > 100 {
		return false
	}
	if r[2] == 4 || r[2] == 7 {
		return movingAllowed(r)
	}
	if r[7] != 0xff || r[8] != 0xff {
		return false
	}
	switch r[2] {
	case 0:
		return r[4] == 0xff && r[6] == 0 && zero(r[12:])
	case 1:
		if r[4] > 4 {
			return false
		}
		switch r[6] {
		case 0:
			return zero(r[12:])
		case 0x10:
			return zero(r[15:])
		case 2:
			return zero(r[9:])
		}
	case 3, 6, 9:
		limit := map[byte]byte{3: 5, 6: 10, 9: 20}
		return r[4] <= limit[r[2]] && r[6] == 0 && zero(r[12:18]) && zero(r[21:])
	case 12:
		return r[4] == 0xff && r[5] == 75 && r[6] == 0xff && zero(r[9:])
	}
	return false
}

func zero(b []byte) bool { return len(bytes.Trim(b, "\x00")) == 0 }

func movingAllowed(r []byte) bool {
	if r[2] == 4 {
		if r[4] < 6 || r[4] > 10 || !slices.Contains([]byte{0, 2, 4, 6}, r[7]) {
			return false
		}
	} else if r[4] < 6 || r[4] > 10 || r[7] != 9 && r[7] != 10 {
		return false
	}
	switch {
	case r[6] == 2 && r[8] == 2 && r[9] == 0:
		return r[10] == 0xff && zero(r[11:14]) && r[14] == 0xff && zero(r[15:])
	case r[6] == 0 && r[8] == 0 && r[9] == 1:
		return r[10] == 100 && r[14] == 0xff && zero(r[15:])
	case r[2] == 4 && r[6] == 0 && r[8] == 2 && r[9] == 4:
		return r[10] == 25 && r[14] == 50 && r[18] == 75 && r[22] == 100 &&
			bytes.Equal(r[11:14], r[19:22]) && bytes.Equal(r[15:18], r[23:26]) && zero(r[26:])
	}
	return false
}
