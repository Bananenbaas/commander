// SPDX-License-Identifier: GPL-2.0-or-later

package g703

type Entry struct {
	Sector  uint16
	Enabled bool
}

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
