// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import (
	"errors"
	"slices"
	"strings"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/deviceread"
)

func boardReader(c device.HIDCollection) (Device, bool) {
	d := Device{ReadOnly: true, Vendor: c.Vendor, Product: c.Product, Example: c, WayBack: textBoardOnly}
	switch {
	case auraCollection(c):
		d.Name = "ASUS motherboard"
		d.Match = auraCollection
		d.Intro = textASUSRead
		d.Programs = []Program{
			{Name: "Armoury Crate", Prefixes: []string{"armourycrate", "armourysocketserver"}},
			{Name: "ASUS Aura", Exact: []string{"lightingservice", "auraservice", "aura"}},
		}
		d.Reads = auraReads(c.Product)
	case mysticCollection(c):
		d.Name = "MSI motherboard"
		d.Match = func(other device.HIDCollection) bool {
			return other.FeatureLen == c.FeatureLen && mysticCollection(other)
		}
		d.Programs = []Program{
			{Name: "MSI Center", Exact: []string{"msi.center", "msicenter", "msi.centralserver", "msi_central_service"}},
			{Name: "Mystic Light", Exact: []string{"mystic_light", "mysticlight", "ledkeeper2"}},
			{Name: "Dragon Center", Exact: []string{"dragoncenter", "dragoncenter_service"}},
		}
		d.Intro = textMSIRead
		d.Reads = []Read{mysticRead(c.FeatureLen)}
	default:
		return Device{}, false
	}
	return d, true
}

func boardAllows(c device.HIDCollection, p Packet) bool {
	b := p.Bytes
	return auraCollection(c) && p.Kind == device.OutputReport && len(b) >= 2 && len(b) <= 65 &&
		b[0] == 0xec && (b[1] == 0x82 || b[1] == 0xb0) && zero(b[2:])
}

func (j *job) board() {
	for _, c := range j.group {
		d, ok := boardReader(c)
		if !ok {
			continue
		}
		if _, err := newGate(d, c); err != nil {
			continue
		}
		j.dev, j.path, j.before = d, c.Path, newBefore()
		if j.name == j.ids || strings.EqualFold(j.name, "HID Device") {
			j.name = d.Name
		}
		return
	}
}

func (r *runner) readBoard(j *job) error {
	defer r.close(j)
	r.both(textBoardOnly)
	r.both(j.dev.Intro)
	if r.rep.err != nil {
		return r.rep.err
	}
	if err := r.stopTyped(); err != nil {
		return err
	}
	err := r.test(j, true)
	res := deviceread.Result{Asked: len(j.answers) > 0}
	switch {
	case errors.Is(err, errAside):
		r.note(textSkipped, j.reason, j.name)
	case errors.Is(err, errUnknown):
		r.note("Cause: %s", r.outside(err.Error()))
		res.Silence = deviceread.SilentPlain
	case err != nil:
		return err
	case !res.Asked:
		res.Silence = deviceread.SilentPlain
	}
	r.both(readResult(j.name, res))
	if r.rep.err != nil {
		return r.rep.err
	}
	return r.stopTyped()
}

func boardExamples() []Device {
	asus := device.HIDCollection{
		Vendor: 0x0b05, Product: 0x19af, UsagePage: 0xff72, Usage: 0xa1,
		InputLen: 65, OutputLen: 65,
		Caps: []device.HIDCap{{Kind: device.OutputReport, ReportID: 0xec}, {Kind: device.InputReport, ReportID: 0xec}},
	}
	msi := device.HIDCollection{
		Vendor: 0x1462, UsagePage: 1,
		Caps: []device.HIDCap{{Kind: device.FeatureReport, ReportID: 0x52}},
	}
	examples := []device.HIDCollection{asus}
	for i, length := range []int{112, 162, 185} {
		msi.FeatureLen = length
		msi.Product = 0x7abc + uint16(i)
		examples = append(examples, msi)
	}
	var out []Device
	for _, c := range examples {
		d, ok := boardReader(c)
		if ok {
			out = append(out, d)
		}
	}
	return out
}

func auraCollection(c device.HIDCollection) bool {
	if c.Vendor != 0x0b05 || c.InputLen != 65 || c.OutputLen != 65 {
		return false
	}
	switch c.Product {
	case 0x19af:
		if c.UsagePage != 0xff72 || c.Usage != 0xa1 {
			return false
		}
	case 0x18f3, 0x1939, 0x1aa6, 0x1bed, 0x1867, 0x1872, 0x18a3, 0x18a5:
	default:
		return false
	}
	return slices.Contains(c.ReportIDs(device.OutputReport), 0xec) &&
		slices.Contains(c.ReportIDs(device.InputReport), 0xec)
}

func mysticCollection(c device.HIDCollection) bool {
	shared := c.Vendor == 0x0db0 && c.Product == 0x0076
	if c.Vendor != 0x1462 && !shared {
		return false
	}
	lighting := c.UsagePage == 1 && c.Usage == 0 || shared && c.UsagePage == 0xff00 && c.Usage == 1
	return lighting && slices.Contains([]int{112, 162, 185}, c.FeatureLen) &&
		slices.Contains(c.ReportIDs(device.FeatureReport), 0x52)
}
