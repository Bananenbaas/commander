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

func HIDPP(name string, vendor, product uint16) *Layout {
	return &Layout{
		Name: name, Vendor: vendor, Product: product,
		Parts: []Part{
			{Name: "HID++ long (0xff00)", UsagePage: hidppUsagePage, InputLen: hidppLongLen, OutputLen: hidppLongLen},
			{Name: "HID++ short (0xff00)", UsagePage: hidppUsagePage, InputLen: hidppShortLen, OutputLen: hidppShortLen, Optional: true},
		},
		Absent:   ErrNoReports,
		Multiple: errors.New("device: more than one " + name + " connected"),
	}
}
