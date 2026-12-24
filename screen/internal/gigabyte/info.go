// SPDX-License-Identifier: GPL-2.0-or-later

package gigabyte

import (
	"encoding/binary"
	"fmt"
	"strings"
)

const controllerName = "IT8297"

type Info struct {
	Name        string
	Version     string
	HeaderLEDs  [2]int
	HeaderOrder [2]string
	BoardOrder  string
}

func parseInfo(p packet) (Info, error) {
	name := productName(p[12:40])
	if (p[0] != 0 && p[0] != ReportID) || p[2] != 0 || !strings.HasPrefix(name, controllerName) {
		return Info{}, ErrUnexpectedAnswer
	}
	return Info{
		Name:        name,
		Version:     fmt.Sprintf("%d.%d.%d.%d", p[4], p[5], p[6], p[7]),
		HeaderLEDs:  [2]int{ledCount(p[8] & 0x0f), ledCount(p[8] >> 4)},
		HeaderOrder: [2]string{colorOrder(p[44:48]), colorOrder(p[48:52])},
		BoardOrder:  colorOrder(p[52:56]),
	}, nil
}

func productName(b []byte) string {
	var s strings.Builder
	for _, c := range b {
		if c == 0 {
			break
		}
		if c >= 0x20 && c < 0x7f {
			s.WriteByte(c)
		}
	}
	return strings.TrimSpace(s.String())
}

func ledCount(code byte) int {
	counts := [...]int{32, 64, 256, 512, 1024}
	if int(code) >= len(counts) {
		return 0
	}
	return counts[code]
}

func colorOrder(b []byte) string {
	if binary.LittleEndian.Uint32(b) == 0 {
		return "off"
	}
	order := []byte("???")
	for i, color := range []byte("BGR") {
		if b[i] > 2 || order[b[i]] != '?' {
			return "unknown"
		}
		order[b[i]] = color
	}
	if b[3] != 0 {
		return "unknown"
	}
	return string(order)
}
