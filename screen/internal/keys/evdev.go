// SPDX-License-Identifier: GPL-2.0-or-later

package keys

import "encoding/binary"

const (
	evdevSize = 24
	evKey     = 1
)

func decodeEvdev(b []byte) (code uint16, value int32, ok bool) {
	if len(b) < evdevSize || binary.LittleEndian.Uint16(b[16:]) != evKey {
		return 0, 0, false
	}
	return binary.LittleEndian.Uint16(b[18:]), int32(binary.LittleEndian.Uint32(b[20:])), true
}
