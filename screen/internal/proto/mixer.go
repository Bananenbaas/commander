// SPDX-License-Identifier: GPL-2.0-or-later

package proto

import (
	"errors"
	"fmt"
)

const (
	Len28 = 308

	SystemRow = "SystemVolume"

	MaxMixerRows = 5

	MaxMixerName = 40

	mixerBase    = 5
	mixerRowSize = 43
	mixerName    = 41
)

type MixerRow struct {
	Name string
}

const mixerFullScale = 100

type SystemSlide struct{ Level int }

type ProgramSlide struct{ Row, Level int }

func MixerList(rows []MixerRow) ([]byte, error) {
	switch {
	case len(rows) == 0:
		return nil, errors.New("mixer list: no rows")
	case len(rows) > MaxMixerRows:
		return nil, fmt.Errorf("mixer list: %d rows, at most %d", len(rows), MaxMixerRows)
	case rows[0].Name != SystemRow:
		return nil, fmt.Errorf("mixer list: row 0 is %q, want %q", rows[0].Name, SystemRow)
	}
	b := make([]byte, Len28)
	b[0], b[1], b[2], b[3] = 0x28, 0x34, 0x01, byte(len(rows))
	for i, r := range rows {
		row := b[mixerBase+i*mixerRowSize:]
		row[0] = byte(i)
		copy(row[1:1+MaxMixerName], asciiName(r.Name))
		row[1+mixerName] = mixerFullScale
	}
	s := Sum16(b[:Len28-2])
	b[Len28-2], b[Len28-1] = byte(s), byte(s>>8)
	return b, nil
}

func asciiName(name string) []byte {
	var out []byte
	for _, r := range name {
		if len(out) == MaxMixerName {
			break
		}
		if r < 0x20 || r > 0x7e {
			r = '?'
		}
		out = append(out, byte(r))
	}
	return out
}

func level(v int) byte {
	return byte(min(max(v, 0), 100))
}

func SystemLevelFrame(v int, muted bool) [64]byte {
	var f [64]byte
	copy(f[:], []byte{0xa3, 0x00, 0x01, 0x00, 0x00, 0x0d})
	f[6], f[10] = level(v), level(v)
	if !muted {
		f[8] = 1
	}
	return f
}

func ProgramLevelFrames(levels []int) [][64]byte {
	frames := make([][64]byte, 2)
	for i := range frames {
		f := &frames[i]
		copy(f[:], []byte{0xa3, 0x00, 0x01, 0x00, byte(3 + 3*i), 0x0e})
		for j := 0; j < 2; j++ {
			if k := 2*i + j; k < len(levels) {
				f[7+3*j], f[8+3*j] = level(levels[k]), level(levels[k])
			}
		}
	}
	return frames
}
