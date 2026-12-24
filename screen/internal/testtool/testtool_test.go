// SPDX-License-Identifier: GPL-2.0-or-later

package testtool

import (
	"strings"
	"testing"
)

func TestNoDevicePathReachesAReport(t *testing.T) {
	for _, path := range []string{
		`\\?\hid#vid_10f5&pid_5038&mi_02&col01#8&SERIAL&0&0000#{4d1e55b2-f16f-11cf-88cb-001111000030}`,
		`\\.\HID#VID_10F5&PID_5038#SERIAL`,
		`HID\VID_10F5&PID_5038\8&SERIAL&0&0000`,
		`USB\VID_0FD9&PID_006C\SERIAL`,
		`usb#vid_0fd9&pid_006c#SERIAL`,
		`BTHLEDevice\{0000}_SERIAL`,
		`SWD\DEVICE\SERIAL`,
	} {
		if got, want := Scrub("opening "+path+" failed"), "opening (device path left out) failed"; got != want {
			t.Errorf("%q became %q, want %q", path, got, want)
		}
	}
	const plain = "HID++ 4.2, a USB receiver, usage page ff00"
	if got := Scrub(plain); got != plain {
		t.Errorf("%q became %q", plain, got)
	}
}

func TestIssueAddressKeepsTheText(t *testing.T) {
	got := IssueAddress("Device test: a + b", "Devices:\nR&D 100%")
	if want := IssuePage + "?body=Devices%3A%0AR%26D%20100%25&title=Device%20test%3A%20a%20%2B%20b"; got != want {
		t.Errorf("%s, want %s", got, want)
	}
	if strings.Contains(got, "+") {
		t.Errorf("%s holds a plus sign, which is a space or a plus depending on who reads it", got)
	}
}
