// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/testtool"
)

// issuePage is where a new issue is opened.
const issuePage = testtool.IssuePage

// issueMax is the longest address of the issue page: longer ones are not
// opened by every browser, and GitHub cuts them.
const issueMax = 2000

// reportHeader is the top of the report, once for all its devices: the
// program and Windows version and the date.
func reportHeader(sys System) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Commander device test %s\n", sys.Version)
	fmt.Fprintf(&b, "%s\n", sys.Windows)
	fmt.Fprintf(&b, "Date %s\n", sys.Now.Format("2006-01-02 15:04 -0700"))
	return scrub(b.String())
}

// readDevice reads the device and returns its part of the report: the
// device, its HID collections as Windows keeps them, then what Requests
// writes, then the summary. noAnswer is the text to show when a device that
// gets requests did not answer, "" otherwise.
func readDevice(dev Device, sys System) (text string, noAnswer string) {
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

	res := Requests(&b, dev, sys.Access)
	b.WriteString("\nSummary\n")
	fmt.Fprintf(&b, "%s, %d HID collections\n", dev.label(), len(dev.Collections))
	for _, l := range res.Summary {
		b.WriteString(l + "\n")
	}
	return scrub(b.String()), silentTexts[res.Silence]
}

// Requests sends a device its reads and writes every request to w with its
// answer and time: for a Logitech device with HID++ collections, a Razer
// product of razerProducts, a Stream Deck of streamDeckProducts and a
// Kraken of krakenProducts. Any other device gets nothing sent.
func Requests(w io.Writer, dev Device, a Access) Result {
	switch {
	case dev.Vendor == logitechVendor && a.OpenHIDPP != nil:
		return logitechPart(w, dev, a)
	case dev.Vendor == razerVendor:
		return razerPart(w, dev, a)
	case dev.Vendor == elgatoVendor && streamDeckProducts[dev.Product] != "" && a.OpenFeature != nil:
		return streamDeckPart(w, dev, a)
	case dev.Vendor == nzxtVendor && krakenProducts[dev.Product] != "" && a.OpenReports != nil:
		return krakenPart(w, dev, a)
	}
	return Result{}
}

func logitechPart(w io.Writer, dev Device, a Access) Result {
	fmt.Fprint(w, "\nHID++ requests, with the raw answer and the time each took\n")
	t, err := a.OpenHIDPP(dev.Vendor, dev.Product)
	if errors.Is(err, device.ErrNoReports) {
		fmt.Fprint(w, "no HID++ collections: nothing sent\n")
		return Result{}
	}
	if err != nil {
		fmt.Fprintf(w, "the HID++ collections could not be opened: %v\n", err)
		return Result{Summary: []string{"no HID++ device answered"}, Silence: SilentLogitech}
	}
	defer t.Close()
	sum, answered := readHIDPP(w, t, a.Wait, a.Clock)
	if !answered {
		return Result{Summary: append(sum, "no HID++ device answered"), Asked: true, Silence: SilentLogitech}
	}
	return Result{Summary: sum, Asked: true}
}

func razerPart(w io.Writer, dev Device, a Access) Result {
	p, ok := razerProducts[dev.Product]
	if !ok {
		return Result{Summary: []string{"a Razer product OpenRazer does not list: nothing sent"}}
	}
	sum := []string{fmt.Sprintf("OpenRazer lists it as %s, a %s; reports to interface %d, %d us between request and answer",
		p.Name, p.Kind, p.Interface, p.WaitUS)}
	if a.OpenFeature == nil {
		return Result{Summary: sum}
	}
	fmt.Fprint(w, "\nRazer requests (the protocol as OpenRazer describes it), with the raw answer and the time each took\n")
	c, ok := razerCollection(dev, p.Interface)
	if !ok {
		fmt.Fprintf(w, "no collection with a %d-byte feature report on interface %d: nothing sent\n", razerReportLen, p.Interface)
		return Result{Summary: sum}
	}
	t, err := a.OpenFeature(c)
	if err != nil {
		fmt.Fprintf(w, "the collection could not be opened: %v\n", err)
		return Result{Summary: append(sum, "the Razer device did not answer"), Silence: SilentRazer}
	}
	defer t.Close()
	rs, answered := readRazer(w, t, p, a.Sleep, a.Clock)
	sum = append(sum, rs...)
	if !answered {
		return Result{Summary: append(sum, "the Razer device did not answer"), Asked: true, Silence: SilentRazer}
	}
	return Result{Summary: sum, Asked: true}
}

// razerCollection is the collection a Razer product's reports go to: on
// its interface (a device with one interface has no interface number in
// its path, and counts as interface 0), with a feature report of 90 bytes
// and report id 0, the one with the lowest collection number.
func razerCollection(dev Device, iface int) (device.HIDCollection, bool) {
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

// scrub replaces anything that looks like a device path or instance id,
// which can carry a serial number. None should reach the report.
func scrub(s string) string {
	return testtool.Scrub(s)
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
func issueURL(devs []Device, file string) string {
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
	return testtool.IssueAddress(title, body)
}
