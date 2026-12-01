// SPDX-License-Identifier: GPL-2.0-or-later

package device

import (
	"errors"
	"fmt"
	"strings"
)

// ErrNoReports is returned by OpenReports when the device is not connected
// or does not show the collections asked for.
var ErrNoReports = errors.New("device: HID++ collections not found")

// HID++ report lengths, report ID included.
const (
	hidppLongLen  = 20
	hidppShortLen = 7
)

// hidppUsagePage is the vendor usage page of a receiver's HID++
// collections.
const hidppUsagePage = 0xff00

// matchesID reports whether a Windows device path is of the USB device
// with these ids (it holds "vid_046d&pid_c539", in any case).
func matchesID(path string, vendor, product uint16) bool {
	return strings.Contains(strings.ToLower(path), fmt.Sprintf("vid_%04x&pid_%04x", vendor, product))
}

// pickReports returns the index in cs of the long collection (usage page
// ff00, 20 byte input and output reports) and of the short one (7 byte),
// -1 when there is no short one. Two long ones are refused.
func pickReports(cs []collection) (long, short int, err error) {
	long, short = -1, -1
	for i, c := range cs {
		if c.UsagePage != hidppUsagePage {
			continue
		}
		switch {
		case c.InputLen == hidppLongLen && c.OutputLen == hidppLongLen:
			if long >= 0 {
				return -1, -1, errors.New("device: more than one HID++ long collection: two receivers?")
			}
			long = i
		case c.InputLen == hidppShortLen && c.OutputLen == hidppShortLen:
			if short >= 0 {
				return -1, -1, errors.New("device: more than one HID++ short collection: two receivers?")
			}
			short = i
		}
	}
	if long < 0 {
		return -1, -1, ErrNoReports
	}
	return long, short, nil
}
