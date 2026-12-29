// SPDX-License-Identifier: GPL-2.0-or-later

package everest

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"slices"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/layout"
)

const (
	menuBits          = 0x3f
	screensaverBit    = 0x01
	screenOffBit      = 0x02
	screenKeptBits    = 0x0c
	menuVolume        = 4
	menuPCInfo        = 6
	screensaverCPU    = 9
	screensaverVolume = 7
	valueKinds        = 5
)

var clockForms = map[string][2]byte{"digital": {1, 0}, "analog": {0, 1}}

var screensavers = map[byte]string{
	0: "picture", 1: "clock", 3: "stopwatch", 4: "timer", screensaverVolume: "volume", 8: "brightness",
	screensaverCPU: "cpu", 10: "gpu", 11: "disk", 12: "internet", 13: "memory", 14: layout.EverestShowsAPM,
}

func showsCode(name string) (byte, bool) {
	for code, n := range screensavers {
		if n == name {
			return code, true
		}
	}
	return 0, false
}

func menusOf(m *layout.EverestMenus) []*bool {
	return []*bool{&m.Clock, &m.Profile, &m.Lighting, &m.Volume, &m.Brightness, &m.PCInfo}
}

func dockOf(answer []byte) layout.EverestDock {
	seconds := func(b []byte) int {
		return min(max(int(binary.LittleEndian.Uint16(b)), layout.EverestDockMinSeconds), layout.EverestDockMaxSeconds)
	}
	d := layout.EverestDock{
		Clock: "digital", MenuColor: fmt.Sprintf("#%02X%02X%02X", answer[7], answer[8], answer[9]),
		Screensaver: answer[10]&screensaverBit != 0, ScreensaverAfter: seconds(answer[11:]), ScreensaverShows: "clock",
		ScreenOff: answer[10]&screenOffBit != 0, ScreenOffAfter: seconds(answer[13:]),
	}
	if name, ok := screensavers[answer[10]>>4]; ok {
		d.ScreensaverShows = name
	}
	for bit, on := range menusOf(&d.Menus) {
		*on = answer[5]&(1<<bit) != 0
	}
	if d.Menus == (layout.EverestMenus{}) {
		d.Menus.Clock = true
	}
	return d
}

func dockCommand(answer []byte, d layout.EverestDock) []byte {
	if len(answer) != reportLen || d.Check() != nil {
		return nil
	}
	r := bytes.Clone(answer)
	r[3] = 1
	r[5] &^= menuBits
	for bit, on := range menusOf(&d.Menus) {
		if *on {
			r[5] |= 1 << bit
		}
	}
	color, _ := layout.EverestRGB(d.MenuColor)
	copy(r[7:], color[:])
	shows, _ := showsCode(d.ScreensaverShows)
	r[10] = r[10]&screenKeptBits | shows<<4
	if d.Screensaver {
		r[10] |= screensaverBit
	}
	if d.ScreenOff {
		r[10] |= screenOffBit
	}
	binary.LittleEndian.PutUint16(r[11:], uint16(d.ScreensaverAfter))
	binary.LittleEndian.PutUint16(r[13:], uint16(d.ScreenOffAfter))
	return r
}

func dockMatches(answer []byte, d layout.EverestDock) bool {
	r := dockCommand(answer, d)
	return r != nil && bytes.Equal(r[4:], answer[4:])
}

func attached(answer []byte) bool {
	return len(answer) == reportLen && (answer[4] == 1 || answer[4] == 2)
}

func dockAllowed(r, answer []byte) bool {
	if len(r) != reportLen || !attached(answer) || !bytes.Equal(answer[:4], stateCommand()[:4]) || r[3] != 1 {
		return false
	}
	for i := range r {
		if i != 3 && i != 5 && (i < 7 || i > 14) && r[i] != answer[i] {
			return false
		}
	}
	if (r[5]^answer[5])&^menuBits != 0 || r[5]&menuBits == 0 || (r[10]^answer[10])&screenKeptBits != 0 {
		return false
	}
	if _, ok := screensavers[r[10]>>4]; !ok {
		return false
	}
	for _, at := range []int{11, 13} {
		if n := binary.LittleEndian.Uint16(r[at:]); n < 5 || n > 3600 {
			return false
		}
	}
	return true
}

func clockCommand(t time.Time, form string) []byte {
	f, ok := clockForms[form]
	if !ok {
		return nil
	}
	r := make([]byte, reportLen)
	copy(r, []byte{0x11, 0x84, 0, 1, 0, 0, byte(t.Month()), byte(t.Day()), byte(t.Hour()), byte(t.Minute()), byte(t.Second()), f[0], f[1]})
	return r
}

func valueCommand(kind byte, percent int) []byte {
	r := make([]byte, reportLen)
	copy(r, []byte{0x11, 0x81, kind, 0, byte(min(max(percent, 0), 100))})
	return r
}

func volumeCommand(percent int) []byte {
	r := make([]byte, reportLen)
	copy(r, []byte{0x11, 0x83, 0, 0, byte(min(max(percent, 0), 100))})
	return r
}

func pcAllowed(r []byte) bool {
	if r[0] != 0x11 {
		return false
	}
	switch r[1] {
	case 0x81:
		return r[2] < valueKinds && r[3] == 0 && r[4] <= 100 && zero(r[5:])
	case 0x83:
		return zero(r[2:4]) && r[4] <= 100 && zero(r[5:])
	case 0x84:
		form := [2]byte{r[11], r[12]}
		return bytes.Equal(r[2:6], []byte{0, 1, 0, 0}) && r[6] >= 1 && r[6] <= 12 && r[7] >= 1 && r[7] <= 31 &&
			r[8] < 24 && r[9] < 60 && r[10] < 60 && (form == [2]byte{1, 0} || form == [2]byte{0, 1}) && zero(r[13:])
	}
	return false
}

func dockShows(answer []byte) (kinds []byte, volume bool) {
	menu, line := answer[6]>>4, answer[6]&0x0f
	if menu == menuPCInfo && line >= 1 && line <= valueKinds {
		kinds = append(kinds, line-1)
	}
	volume = menu == menuVolume
	if answer[10]&screensaverBit != 0 {
		shows := answer[10] >> 4
		volume = volume || shows == screensaverVolume
		if shows >= screensaverCPU && shows < screensaverCPU+valueKinds && !slices.Contains(kinds, shows-screensaverCPU) {
			kinds = append(kinds, shows-screensaverCPU)
		}
	}
	return kinds, volume
}
