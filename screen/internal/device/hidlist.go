// SPDX-License-Identifier: GPL-2.0-or-later

package device

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

type HIDCollection struct {
	Path   string
	Device string

	Vendor, Product, Release uint16
	Name                     string
	Interface, Number        int
	Unread                   bool

	UsagePage, Usage                uint16
	InputLen, OutputLen, FeatureLen int
	Caps                            []HIDCap
}

func (c HIDCollection) ReportIDs(kind ReportKind) []byte {
	var ids []byte
	for _, cp := range c.Caps {
		if cp.Kind == kind && !slices.Contains(ids, cp.ReportID) {
			ids = append(ids, cp.ReportID)
		}
	}
	return ids
}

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

type HIDCap struct {
	Kind               ReportKind
	ReportID           byte
	Button             bool
	UsagePage          uint16
	UsageMin, UsageMax uint16
	BitSize, Count     uint16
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

func instanceID(path string) string {
	p := strings.TrimPrefix(path, `\\?\`)
	if i := strings.LastIndex(p, "#{"); i >= 0 {
		p = p[:i]
	}
	return strings.ToUpper(strings.ReplaceAll(p, "#", `\`))
}

const capSize = 72

// Source: HIDP_BUTTON_CAPS and HIDP_VALUE_CAPS in hidpi.h (Windows SDK)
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

type pnpNode struct {
	bus, desc, parent string
}

type pnpTree map[string]pnpNode

const nameLevels = 3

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

func cleanName(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, s)
	return strings.TrimSpace(s)
}
