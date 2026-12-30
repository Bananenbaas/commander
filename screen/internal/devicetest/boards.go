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

func boardMadeBy(vendor uint16, maker string) bool {
	switch strings.TrimSuffix(strings.ToLower(strings.TrimSpace(maker)), ".") {
	case "asus", "asustek", "asustek computer inc":
		return vendor == 0x0b05
	case "msi", "micro-star", "micro-star international", "micro-star international co., ltd", "micro-star international co.,ltd":
		return vendor == 0x1462 || vendor == 0x0db0
	}
	return false
}

func (j *job) board(maker string) {
	for _, c := range j.group {
		if !boardMadeBy(c.Vendor, maker) {
			continue
		}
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

func exampleMaker(vendor uint16) string {
	switch vendor {
	case 0x0b05:
		return "ASUS"
	case 0x1462, 0x0db0:
		return "MSI"
	}
	return ""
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
	products := []uint16{0x7c02, 0x7c34, 0x7c35}
	for i, length := range []int{112, 162, 185} {
		msi.FeatureLen = length
		msi.Product = products[i]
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
	if c.Vendor != 0x0b05 || c.UsagePage < 0xff00 || c.InputLen != 65 || c.OutputLen != 65 {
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
	if !shared && (c.Vendor != 0x1462 || !mysticProduct(c.Product)) {
		return false
	}
	lighting := c.UsagePage == 1 && c.Usage == 0 || shared && c.UsagePage == 0xff00 && c.Usage == 1
	return lighting && slices.Contains([]int{112, 162, 185}, c.FeatureLen) &&
		slices.Contains(c.ReportIDs(device.FeatureReport), 0x52)
}

func mysticProduct(id uint16) bool {
	return slices.Contains([]uint16{
		0x1720, 0x7b12, 0x7b17, 0x7b18, 0x7b50, 0x7b85, 0x7b92, 0xb926,
		0x7b93, 0x7c02, 0x7c34, 0x7c35, 0x7c36, 0x7c37, 0x7c56, 0x7c59,
		0x7c60, 0x7c67, 0x7c71, 0x7c73, 0x7c75, 0x7c76, 0x7c77, 0x7c79,
		0x7c80, 0x7c81, 0x7c82, 0x7c83, 0x7c84, 0x7c86, 0x7c87, 0x7c90,
		0x7c91, 0x7c92, 0x7c94, 0x7c95, 0x7c98, 0x7d03, 0x7d06, 0x7d07,
		0x7d08, 0x7d09, 0x7d13, 0x7d14, 0x7d15, 0x7d17, 0x7d18, 0x7d19,
		0x7d20, 0x7d25, 0x7d27, 0x7d28, 0x7d29, 0x7d30, 0x7d31, 0x7d32,
		0x7d33, 0x7d36, 0x7d37, 0x7d38, 0x7d40, 0x7d41, 0x7d42, 0x7d43,
		0x7d46, 0x7d50, 0x7d51, 0x7d52, 0x7d53, 0x7d54, 0x7d59, 0x7d67,
		0x7d69, 0x7d70, 0x7d73, 0x7d74, 0x7d75, 0x7d76, 0x7d77, 0x7d78,
		0x7d86, 0x7d88, 0x7d89, 0x7d90, 0x7d91, 0x7d93, 0x7d96, 0x7d97,
		0x7d98, 0x7d99, 0x7e01, 0x7e03, 0x7e06, 0x7e07, 0x7e09, 0x7e10,
		0x7e12, 0x7e16, 0x7e24, 0x7e25, 0x7e26, 0x7e27, 0x7e28, 0x7e30,
	}, id)
}
