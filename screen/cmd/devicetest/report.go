// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
)

// issuePage is where a new issue is opened.
const issuePage = "https://github.com/Bananenbaas/commander/issues/new"

// readDevice reads the device and returns the report: the program and
// Windows version, the device, its HID collections as Windows keeps them,
// and for a Logitech device with HID++ collections every request with its
// raw answer and time, then the summary. noAnswer: the device has HID++
// collections, but nothing answered on them.
func readDevice(dev testDevice, sys system) (text string, noAnswer bool) {
	var b strings.Builder
	fmt.Fprintf(&b, "Commander device test %s\n", version)
	fmt.Fprintf(&b, "%s\n", sys.windows)
	fmt.Fprintf(&b, "Date %s\n", sys.now.Format("2006-01-02 15:04 -0700"))
	fmt.Fprintf(&b, "Device %s", dev.label())
	if len(dev.Collections) > 0 {
		fmt.Fprintf(&b, ", release %04x", dev.Collections[0].Release)
	}
	b.WriteString("\n\n")

	b.WriteString("HID collections, as Windows keeps them (nothing is sent to the device for these)\n")
	for i, c := range dev.Collections {
		writeCollection(&b, i+1, c)
	}

	var sum []string
	if dev.Vendor == logitechVendor && sys.openHIDPP != nil {
		b.WriteString("\nHID++ requests, with the raw answer and the time each took\n")
		t, err := sys.openHIDPP(dev.Vendor, dev.Product)
		switch {
		case errors.Is(err, device.ErrNoReports):
			b.WriteString("no HID++ collections: nothing sent\n")
		case err != nil:
			fmt.Fprintf(&b, "the HID++ collections could not be opened: %v\n", err)
			noAnswer = true
		default:
			var answered bool
			sum, answered = readHIDPP(&b, t, sys.wait, sys.clock)
			t.Close()
			noAnswer = !answered
		}
	}

	b.WriteString("\nSummary\n")
	fmt.Fprintf(&b, "%s, %d HID collections\n", dev.label(), len(dev.Collections))
	for _, l := range sum {
		b.WriteString(l + "\n")
	}
	if noAnswer {
		b.WriteString("no HID++ device answered\n")
	}
	return scrub(b.String()), noAnswer
}

// writeCollection writes one collection: where it sits, its usage, its
// report lengths and the reports of its capabilities.
func writeCollection(b *strings.Builder, n int, c device.HIDCollection) {
	fmt.Fprintf(b, "%d.", n)
	if c.Interface >= 0 {
		fmt.Fprintf(b, " interface %d,", c.Interface)
	}
	if c.Number >= 0 {
		fmt.Fprintf(b, " collection %d,", c.Number)
	}
	fmt.Fprintf(b, " usage page %04x usage %04x, input %d, output %d, feature %d bytes\n",
		c.UsagePage, c.Usage, c.InputLen, c.OutputLen, c.FeatureLen)
	for _, cp := range c.Caps {
		kind := "value"
		if cp.Button {
			kind = "buttons"
		}
		usage := fmt.Sprintf("usage %04x", cp.UsageMin)
		if cp.UsageMax != cp.UsageMin {
			usage = fmt.Sprintf("usages %04x to %04x", cp.UsageMin, cp.UsageMax)
		}
		fmt.Fprintf(b, "   %s report %02x: %s, usage page %04x %s", cp.Kind, cp.ReportID, kind, cp.UsagePage, usage)
		if !cp.Button {
			fmt.Fprintf(b, ", %d bits x %d", cp.BitSize, cp.Count)
		}
		b.WriteString("\n")
	}
}

// devicePath matches a Windows device path or instance id, which can carry
// a serial number. None should reach the report; scrub makes sure.
var devicePath = regexp.MustCompile(`(?i)(\\\\[?.]\\\S*|\b(hid|usb|bth|bthle|bthledevice|swd)[\\#]\S*)`)

// scrub replaces anything that looks like a device path or instance id.
func scrub(s string) string {
	return devicePath.ReplaceAllString(s, "(device path left out)")
}

// reportName is "devicetest-046d-c090-2026-12-01.txt".
func reportName(dev testDevice, now time.Time) string {
	return fmt.Sprintf("devicetest-%04x-%04x-%s.txt", dev.Vendor, dev.Product, now.Format("2006-01-02"))
}

// issueURL is the page for a new issue with the title and the body filled
// in: "Device test: G703 LIGHTSPEED (046d:c090)", and a body that asks to
// attach the file.
func issueURL(dev testDevice, file string) string {
	v := url.Values{}
	v.Set("title", "Device test: "+dev.label())
	v.Set("body", "Device test report attached.\n\n"+file)
	// Encode writes a space as "+"; %20 is read as a space everywhere. A
	// "+" of the text itself is %2B by then.
	return issuePage + "?" + strings.ReplaceAll(v.Encode(), "+", "%20")
}
