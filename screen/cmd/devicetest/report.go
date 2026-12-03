// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"cmp"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
)

// issuePage is where a new issue is opened.
const issuePage = "https://github.com/Bananenbaas/commander/issues/new"

// issueMax is the longest address of the issue page: longer ones are not
// opened by every browser, and GitHub cuts them.
const issueMax = 2000

// reportHeader is the top of the report, once for all its devices: the
// program and Windows version and the date.
func reportHeader(sys system) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Commander device test %s\n", version)
	fmt.Fprintf(&b, "%s\n", sys.windows)
	fmt.Fprintf(&b, "Date %s\n", sys.now.Format("2006-01-02 15:04 -0700"))
	return scrub(b.String())
}

// readDevice reads the device and returns its part of the report: the
// device, its HID collections as Windows keeps them, and for a Logitech
// device with HID++ collections, a Razer product of razerProducts, a Stream
// Deck of streamDeckProducts or a Kraken of krakenProducts, every request
// with its answer and time, then the summary. noAnswer is the text to show
// when such a device did not answer, "" otherwise.
func readDevice(dev testDevice, sys system) (text string, noAnswer string) {
	var b strings.Builder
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
	var silent bool // a device that gets requests did not answer
	var notes []string
	switch {
	case dev.Vendor == logitechVendor && sys.openHIDPP != nil:
		b.WriteString("\nHID++ requests, with the raw answer and the time each took\n")
		t, err := sys.openHIDPP(dev.Vendor, dev.Product)
		switch {
		case errors.Is(err, device.ErrNoReports):
			b.WriteString("no HID++ collections: nothing sent\n")
		case err != nil:
			fmt.Fprintf(&b, "the HID++ collections could not be opened: %v\n", err)
			silent = true
		default:
			var answered bool
			sum, answered = readHIDPP(&b, t, sys.wait, sys.clock)
			t.Close()
			silent = !answered
		}
		if silent {
			noAnswer = textNoAnswer
			notes = append(notes, "no HID++ device answered")
		}
	case dev.Vendor == razerVendor:
		p, ok := razerProducts[dev.Product]
		if !ok {
			notes = append(notes, "a Razer product OpenRazer does not list: nothing sent")
			break
		}
		sum = append(sum, fmt.Sprintf("OpenRazer lists it as %s, a %s; reports to interface %d, %d us between request and answer",
			p.Name, p.Kind, p.Interface, p.WaitUS))
		if sys.openFeature == nil {
			break
		}
		b.WriteString("\nRazer requests (the protocol as OpenRazer describes it), with the raw answer and the time each took\n")
		c, ok := razerCollection(dev, p.Interface)
		if !ok {
			fmt.Fprintf(&b, "no collection with a %d-byte feature report on interface %d: nothing sent\n", razerReportLen, p.Interface)
			break
		}
		t, err := sys.openFeature(c)
		if err != nil {
			fmt.Fprintf(&b, "the collection could not be opened: %v\n", err)
			silent = true
		} else {
			rs, answered := readRazer(&b, t, p, sys.sleep, sys.clock)
			t.Close()
			sum = append(sum, rs...)
			silent = !answered
		}
		if silent {
			noAnswer = textNoAnswerRazer
			notes = append(notes, "the Razer device did not answer")
		}
	case dev.Vendor == elgatoVendor && streamDeckProducts[dev.Product] != "" && sys.openFeature != nil:
		var rs, ns []string
		rs, ns, noAnswer = streamDeckPart(&b, dev, sys)
		sum, notes = append(sum, rs...), append(notes, ns...)
	case dev.Vendor == nzxtVendor && krakenProducts[dev.Product] != "" && sys.openReports != nil:
		var rs, ns []string
		rs, ns, noAnswer = krakenPart(&b, dev, sys)
		sum, notes = append(sum, rs...), append(notes, ns...)
	}

	b.WriteString("\nSummary\n")
	fmt.Fprintf(&b, "%s, %d HID collections\n", dev.label(), len(dev.Collections))
	for _, l := range append(sum, notes...) {
		b.WriteString(l + "\n")
	}
	return scrub(b.String()), noAnswer
}

// razerCollection is the collection a Razer product's reports go to: on
// its interface (a device with one interface has no interface number in
// its path, and counts as interface 0), with a feature report of 90 bytes
// and report id 0, the one with the lowest collection number.
func razerCollection(dev testDevice, iface int) (device.HIDCollection, bool) {
	var found []device.HIDCollection
	for _, c := range dev.Collections {
		if c.FeatureLen == razerBufLen && (c.Interface == iface || (c.Interface < 0 && iface == 0)) {
			found = append(found, c)
		}
	}
	if len(found) == 0 {
		return device.HIDCollection{}, false
	}
	slices.SortStableFunc(found, func(a, b device.HIDCollection) int { return cmp.Compare(a.Number, b.Number) })
	return found[0], true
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

// reportName is "devicetest-2026-12-03-2150.txt", for one device or more.
func reportName(now time.Time) string {
	return fmt.Sprintf("devicetest-%s.txt", now.Format("2006-01-02-1504"))
}

// issueURL is the page for a new issue with the title and the body filled
// in. The title is "Device test: G703 LIGHTSPEED (046d:c090)" for one
// device, "Device test: 5 devices (G703 LIGHTSPEED, Stream Deck XL, ...)"
// for more. The body asks to drag the file in and lists every device. The
// address stays shorter than issueMax: first the names in the title are
// cut short with ", ...", down to one; if that is not enough, the list in
// the body too, with a line "...".
func issueURL(devs []testDevice, file string) string {
	n := len(devs)
	labels := make([]string, n)
	names := make([]string, n)
	for i, d := range devs {
		labels[i], names[i] = d.label(), d.title()
	}
	u := ""
	for inBody := n; inBody >= 0; inBody-- {
		body := "Drag the report file here: " + file + "\n\nDevices:\n" + strings.Join(labels[:inBody], "\n")
		if inBody < n {
			body += "\n..."
		}
		if n == 1 {
			u = issueAddress("Device test: "+labels[0], body)
			if len(u) < issueMax {
				return u
			}
			continue
		}
		for inTitle := n; inTitle >= 1; inTitle-- {
			list := strings.Join(names[:inTitle], ", ")
			if inTitle < n {
				list += ", ..."
			}
			u = issueAddress(fmt.Sprintf("Device test: %d devices (%s)", n, list), body)
			if len(u) < issueMax {
				return u
			}
		}
	}
	return u
}

// issueAddress is the new-issue page with this title and body.
func issueAddress(title, body string) string {
	v := url.Values{}
	v.Set("title", title)
	v.Set("body", body)
	// Encode writes a space as "+"; %20 is read as a space everywhere. A
	// "+" of the text itself is %2B by then.
	return issuePage + "?" + strings.ReplaceAll(v.Encode(), "+", "%20")
}
