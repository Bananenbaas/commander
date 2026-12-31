// SPDX-License-Identifier: GPL-2.0-or-later

package testtool

import (
	"errors"
	"io/fs"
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

func TestNoFolderReachesAReport(t *testing.T) {
	for typed, want := range map[string]string{
		`see D:\Support\mouse.txt for more`:                  "see (path left out) for more",
		`D:\My files\the mouse.txt, it is red`:               "(path left out), it is red",
		`in c:/Users/x/Desktop now`:                          "in (path left out)",
		`on \\nas\share\mouse.txt`:                           "on (path left out)",
		`%USERPROFILE%\Desktop\a.txt`:                        "(path left out)",
		`/home/x/a.txt`:                                      "(path left out)",
		`see "D:\Photos of Lisa\Birthday of Lisa Smit", red`: "see (path left out), red",
		`see "D:\Photos of Lisa`:                             "see (path left out)",
		`D:\Photos of Lisa\Birthday of Lisa Smit`:            "(path left out)",
		`D:\Photos\Lisa.Smit and Tom`:                        "(path left out)",
		`D:\a b\c D:\Lisa Smit\d`:                            "(path left out)",
		`D:\a b\c.txt and D:\Lisa Smit\d.png`:                "(path left out) and (path left out)",
		`open D:\Lisa Smit\d e: Access is denied.`:           "open (path left out): Access is denied.",
		`\\my nas\Lisa Smit`:                                 "(path left out)",
		`red: 1, green: 2`:                                   "red: 1, green: 2",
		`Settings > Personalization, 1/2 and w/o`:            "Settings > Personalization, 1/2 and w/o",
		`https://example.com/mouse`:                          "https://example.com/mouse",
	} {
		if got := Scrub(typed); got != want {
			t.Errorf("%q became %q, want %q", typed, got, want)
		}
	}
}

func TestSerialNumbersGoAndModelsStay(t *testing.T) {
	const out = SerialLeftOut
	for typed, want := range map[string]string{
		"S/N: 12AB34":               "S/N: " + out,
		"s/n 2219LZX4":              "s/n " + out,
		"Serial No. AB-1234":        "Serial No. " + out,
		"serial number is X1234":    "serial number is " + out,
		"PM2112H12345678":           out,
		"code 1234567890":           "code " + out,
		"00:1A:2b:3C:4d:5E":         out,
		"S/N: 2145 LZ01 X0B3":       "S/N: " + out,
		"S/N is: 12AB56":            "S/N is: " + out,
		"S/N - 12AB56":              "S/N - " + out,
		"serialnumber 12AB56":       "serialnumber " + out,
		"SN12AB5678":                "SN " + out,
		"S/N: AB 123456, red":       "S/N: " + out + ", red",
		"s/n 12AB34 (2 fans)":       "s/n " + out + " (2 fans)",
		"WD Black SN850X":           "WD Black SN850X",
		"WD Black SN8100":           "WD Black SN8100",
		"SNES 1991 pad":             "SNES 1991 pad",
		"CYRM02p0303h00E0r0100":     "CYRM02p0303h00E0r0100",
		"the serial port":           "the serial port",
		"the serial port 2":         "the serial port 2",
		"serial number unknown":     "serial number unknown",
		"Sony WH-1000XM4":           "Sony WH-1000XM4",
		"SteelSeries Arctis 9":      "SteelSeries Arctis 9",
		"Razer RZ01-04000100-R3M1":  "Razer RZ01-04000100-R3M1",
		"Logitech G502 X 910-00616": "Logitech G502 X 910-00616",
		"X570 AORUS MASTER":         "X570 AORUS MASTER",
		"046d:c539":                 "046d:c539",
	} {
		if got := Serials(typed); got != want {
			t.Errorf("%q became %q, want %q", typed, got, want)
		}
	}
	if got := Name("Acme K1, see " + PathLeftOut + " " + SerialLeftOut); got != "Acme K1, see" {
		t.Errorf("%q", got)
	}
}

func TestAnErrorKeepsItsFolderPrivate(t *testing.T) {
	full := errors.New("There is not enough space on the disk.")
	for _, err := range []error{&fs.PathError{Op: "write", Path: `D:\Support\a.txt`, Err: full}} {
		if got := Plain(err); got != "write: There is not enough space on the disk." {
			t.Errorf("%q", got)
		}
	}
	if got := Plain(errors.New(`open D:\Support\a.txt: no`)); got != "open "+PathLeftOut+": no" {
		t.Errorf("%q", got)
	}
}
