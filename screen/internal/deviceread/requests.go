// SPDX-License-Identifier: GPL-2.0-or-later

package deviceread

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"slices"

	"github.com/Bananenbaas/commander/screen/internal/device"
)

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
	sum, names := readHIDPP(w, t, a.Wait, a.Clock)
	if len(names) == 0 {
		return Result{Summary: append(sum, "no HID++ device answered"), Asked: true, Silence: SilentLogitech}
	}
	res := Result{Summary: sum, Asked: true}
	if len(names) == 1 {
		res.Name = names[0]
	}
	return res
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
