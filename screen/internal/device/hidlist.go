// SPDX-License-Identifier: GPL-2.0-or-later

package device

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// HIDCollection is one HID top-level collection of any device, as Windows
// describes it from what it keeps (ListHID): the device's attributes and the
// collection's capabilities from its preparsed data. Learning it sends
// nothing to the device.
type HIDCollection struct {
	// Path is the Windows device path. Its instance part can carry the
	// device's serial number: it is for opening, never for showing.
	Path   string
	Device string

	Vendor, Product, Release uint16
	// Name is the product name Windows recorded for the device when it was
	// plugged in.
	Name string
	// Interface is the USB interface number (mi_xx in the path) and Number
	// the collection number (colxx); -1 when the path has none.
	Interface, Number int
	Unread            bool

	UsagePage, Usage                uint16
	InputLen, OutputLen, FeatureLen int // report-ID byte included; 0: none
	Caps                            []HIDCap
}

// ReportIDs is the report ids Windows lists for the collection's reports of
// one kind, each once.
func (c HIDCollection) ReportIDs(kind ReportKind) []byte {
	var ids []byte
	for _, cp := range c.Caps {
		if cp.Kind == kind && !slices.Contains(ids, cp.ReportID) {
			ids = append(ids, cp.ReportID)
		}
	}
	return ids
}

// ReportKind is the kind of a report: input, output or feature.
type ReportKind int

const (
	InputReport ReportKind = iota
	OutputReport
	FeatureReport
)

func (k ReportKind) String() string {
	switch k {
	case InputReport:
		return "input"
	case OutputReport:
		return "output"
	case FeatureReport:
		return "feature"
	}
	return "report kind " + strconv.Itoa(int(k))
}

// HIDCap is one button or value capability of a collection.
type HIDCap struct {
	Kind               ReportKind
	ReportID           byte
	Button             bool // a button capability; else a value
	UsagePage          uint16
	UsageMin, UsageMax uint16 // equal when the capability has one usage
	BitSize, Count     uint16 // of a value; 0 for a button
}

var (
	reInterface  = regexp.MustCompile(`(?i)[&#]mi_([0-9a-f]{2})`)
	reCollection = regexp.MustCompile(`(?i)[&#]col([0-9a-f]{2})`)
	reIDs        = regexp.MustCompile(`(?i)[&#]vid_([0-9a-f]{4})&pid_([0-9a-f]{4})`)
)

func pathIDs(path string) (vendor, product uint16) {
	m := reIDs.FindStringSubmatch(path)
	if m == nil {
		return 0, 0
	}
	v, _ := strconv.ParseUint(m[1], 16, 16)
	p, _ := strconv.ParseUint(m[2], 16, 16)
	return uint16(v), uint16(p)
}

// pathPlace returns the USB interface number and the collection number a
// device path names, -1 for one it does not name. Nothing else of the path
// is taken.
func pathPlace(path string) (iface, number int) {
	iface, number = -1, -1
	if m := reInterface.FindStringSubmatch(path); m != nil {
		v, _ := strconv.ParseUint(m[1], 16, 8)
		iface = int(v)
	}
	if m := reCollection.FindStringSubmatch(path); m != nil {
		v, _ := strconv.ParseUint(m[1], 16, 8)
		number = int(v)
	}
	return iface, number
}

func listed(paths []string, describe func(string) (HIDCollection, bool)) []HIDCollection {
	var out []HIDCollection
	for _, p := range paths {
		c, ok := describe(p)
		if !ok {
			if c.Vendor == 0 {
				c.Vendor, c.Product = pathIDs(p)
			}
			if c.Vendor == 0 {
				continue
			}
			c.Unread = true
		}
		c.Path = p
		c.Interface, c.Number = pathPlace(p)
		out = append(out, c)
	}
	return out
}

// instanceID turns a device interface path into the instance id of its
// device: \\?\HID#VID_046D&PID_C539&MI_02&COL01#8&2a5b&0&0000#{guid} gives
// HID\VID_046D&PID_C539&MI_02&COL01\8&2A5B&0&0000. Upper case, as the
// lookup compares it.
func instanceID(path string) string {
	p := strings.TrimPrefix(path, `\\?\`)
	if i := strings.LastIndex(p, "#{"); i >= 0 {
		p = p[:i]
	}
	return strings.ToUpper(strings.ReplaceAll(p, "#", `\`))
}

// capSize is the size of HIDP_BUTTON_CAPS and of HIDP_VALUE_CAPS.
const capSize = 72

// parseCap reads one HIDP_BUTTON_CAPS (button) or HIDP_VALUE_CAPS entry
// (hidpi.h): the usage page at 0, the report id at 2, IsRange at 12, a
// value's BitSize at 18 and ReportCount at 20, and the usage (or the usage
// range) at 56.
func parseCap(kind ReportKind, button bool, b []byte) HIDCap {
	u16 := func(o int) uint16 { return uint16(b[o]) | uint16(b[o+1])<<8 }
	c := HIDCap{Kind: kind, ReportID: b[2], Button: button, UsagePage: u16(0)}
	c.UsageMin = u16(56)
	c.UsageMax = c.UsageMin
	if b[12] != 0 {
		c.UsageMax = u16(58)
	}
	if !button {
		c.BitSize, c.Count = u16(18), u16(20)
	}
	return c
}

// pnpNode is what Windows' device list keeps of one device and is used
// here: the bus reported description (the product string the device gave
// when it was plugged in), the description of its driver and its parent.
type pnpNode struct {
	bus, desc, parent string
}

// pnpTree is every present device by its instance id in upper case.
type pnpTree map[string]pnpNode

// nameLevels is how far up the device tree a name is looked for: the HID
// collection, the USB interface, the USB device.
const nameLevels = 3

// name is the first bus reported description from the collection up to the
// USB device; without one, the collection's own description.
func (t pnpTree) name(id string) string {
	cur := id
	for range nameLevels {
		n, ok := t[cur]
		if !ok {
			break
		}
		if s := cleanName(n.bus); s != "" {
			return s
		}
		cur = n.parent
	}
	return cleanName(t[id].desc)
}

func (t pnpTree) device(id string) string {
	for range nameLevels {
		if !strings.HasPrefix(id, `HID\`) && !strings.Contains(id, "&MI_") {
			return id
		}
		id = t[id].parent
	}
	return ""
}

// cleanName drops control characters and the spaces around a name.
func cleanName(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, s)
	return strings.TrimSpace(s)
}
