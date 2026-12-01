// SPDX-License-Identifier: GPL-2.0-or-later

package g703

// Entry is one profile of the directory.
type Entry struct {
	Sector  uint16
	Enabled bool
}

// ParseDirectory reads sector 0000: entries of 4 bytes (sector big endian,
// enabled, one more byte) up to the entry that starts ff ff. Without that
// end it stops at the last whole entry before the check value.
func ParseDirectory(sector []byte) ([]Entry, error) {
	if err := Check(sector); err != nil {
		return nil, err
	}
	var out []Entry
	for o := 0; o+4 <= offCRC; o += 4 {
		if sector[o] == 0xff && sector[o+1] == 0xff {
			break
		}
		out = append(out, Entry{
			Sector:  uint16(sector[o])<<8 | uint16(sector[o+1]),
			Enabled: sector[o+2] != 0,
		})
	}
	return out, nil
}
