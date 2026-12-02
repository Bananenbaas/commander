// SPDX-License-Identifier: GPL-2.0-or-later

package device

import "fmt"

// Usage names a HID top-level collection by its usage page and usage.
type Usage struct {
	Page, ID uint16
}

func (u Usage) String() string { return fmt.Sprintf("%04x:%04x", u.Page, u.ID) }

// pickPair returns the index in cs of the command collection (usage cmd,
// with input and output reports) and of the data collection (usage data,
// with output reports). ErrNoReports when either is missing; two of either
// are refused, as two devices would be mixed.
func pickPair(cs []collection, cmd, data Usage) (ci, di int, err error) {
	ci, di = -1, -1
	for i, c := range cs {
		switch {
		case c.UsagePage == cmd.Page && c.Usage == cmd.ID && c.InputLen > 1 && c.OutputLen > 1:
			if ci >= 0 {
				return -1, -1, fmt.Errorf("device: more than one %v collection: two devices?", cmd)
			}
			ci = i
		case c.UsagePage == data.Page && c.Usage == data.ID && c.OutputLen > 1:
			if di >= 0 {
				return -1, -1, fmt.Errorf("device: more than one %v collection: two devices?", data)
			}
			di = i
		}
	}
	if ci < 0 || di < 0 {
		return -1, -1, ErrNoReports
	}
	return ci, di, nil
}
