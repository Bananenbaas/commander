// SPDX-License-Identifier: GPL-2.0-or-later

package device

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

func TestPathPlace(t *testing.T) {
	for _, c := range []struct {
		path         string
		iface, colno int
	}{
		{`\\?\hid#vid_1234&pid_5678&mi_02&col01#8&2a5b1c3&0&0000#{4d1e55b2-f16f-11cf-88cb-001111000030}`, 2, 1},
		{`\\?\HID#VID_1234&PID_5678&MI_00#7&1f2e3d4c&0&0000#{4d1e55b2-f16f-11cf-88cb-001111000030}`, 0, -1},
		{`\\?\hid#vid_1234&pid_5678&col0a#6&abc&0&0009#{4d1e55b2-f16f-11cf-88cb-001111000030}`, -1, 10},
		{`\\?\hid#vid_1234&pid_5678#6&abc&0&0000#{4d1e55b2-f16f-11cf-88cb-001111000030}`, -1, -1},
	} {
		i, n := pathPlace(c.path)
		if i != c.iface || n != c.colno {
			t.Errorf("pathPlace(%s) = %d, %d, want %d, %d", c.path, i, n, c.iface, c.colno)
		}
	}
}

func TestACollectionThatCannotBeReadStaysInTheList(t *testing.T) {
	const cooler, read, shut, nameless = `\\?\hid#vid_1e71&pid_300c&mi_01#7&1&0&0000#{4d1e55b2}`, `\\?\hid#vid_1234&pid_5678&mi_02&col03#1`,
		`\\?\HID#VID_1E71&PID_3012&MI_01#8&1&0&0000#{4d1e55b2}`, `\\?\hid#{00001812}_dev#1`
	got := listed([]string{cooler, read, shut, nameless}, func(p string) (HIDCollection, bool) {
		switch p {
		case cooler:
			return HIDCollection{Vendor: 0x1e71, Product: 0x300c}, false
		case read:
			return HIDCollection{Vendor: 0x1234, Product: 0x5678, UsagePage: 0xff01}, true
		}
		return HIDCollection{}, false
	})
	want := []HIDCollection{
		{Path: cooler, Vendor: 0x1e71, Product: 0x300c, Interface: 1, Number: -1, Unread: true},
		{Path: read, Vendor: 0x1234, Product: 0x5678, Interface: 2, Number: 3, UsagePage: 0xff01},
		{Path: shut, Vendor: 0x1e71, Product: 0x3012, Interface: 1, Number: -1, Unread: true},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

func TestInstanceID(t *testing.T) {
	got := instanceID(`\\?\hid#vid_1234&pid_5678&mi_02&col01#8&2a5b1c3&0&0000#{4d1e55b2-f16f-11cf-88cb-001111000030}`)
	want := `HID\VID_1234&PID_5678&MI_02&COL01\8&2A5B1C3&0&0000`
	if got != want {
		t.Errorf("instanceID = %q, want %q", got, want)
	}
}

func TestTreeName(t *testing.T) {
	tree := pnpTree{
		`HID\A`:       {desc: "HID-compliant mouse", parent: `USB\A&MI_00`},
		`USB\A&MI_00`: {parent: `USB\A`},
		`USB\A`:       {bus: " Test Mouse\x00 ", parent: `USB\ROOT_HUB30\4`},
		`HID\B`:       {desc: "HID-compliant consumer control device", parent: `USB\B`},
		`USB\B`:       {parent: `USB\HUB`},
		`USB\HUB`:     {parent: `USB\ROOT`},
		`USB\ROOT`:    {bus: "Root hub"},
		`HID\C`:       {bus: "Own name", desc: "HID-compliant mouse"},
	}
	for id, want := range map[string]string{
		`HID\A`: "Test Mouse",
		`HID\B`: "HID-compliant consumer control device",
		`HID\C`: "Own name",
		`HID\D`: "",
	} {
		if got := tree.name(id); got != want {
			t.Errorf("name(%s) = %q, want %q", id, got, want)
		}
	}
}

func TestTreeDevice(t *testing.T) {
	tree := pnpTree{
		`HID\VID_1&MI_01&COL01\8&A&0&0000`: {parent: `USB\VID_1&MI_01\7&A&0&0001`},
		`USB\VID_1&MI_01\7&A&0&0001`:       {parent: `USB\VID_1\ONE`},
		`HID\VID_1&MI_00\8&B&0&0000`:       {parent: `USB\VID_1&MI_00\7&A&0&0000`},
		`USB\VID_1&MI_00\7&A&0&0000`:       {parent: `USB\VID_1\ONE`},
		`USB\VID_1\ONE`:                    {parent: `USB\HUB`},
		`HID\VID_1\7&C&0&0000`:             {parent: `USB\VID_1\TWO`},
		`HID\VID_1&MI_01\8&D&0&0000`:       {parent: `USB\VID_1&MI_01\7&D&0&0001`},
	}
	for id, want := range map[string]string{
		`HID\VID_1&MI_01&COL01\8&A&0&0000`: `USB\VID_1\ONE`,
		`HID\VID_1&MI_00\8&B&0&0000`:       `USB\VID_1\ONE`,
		`HID\VID_1\7&C&0&0000`:             `USB\VID_1\TWO`,
		`HID\VID_1&MI_01\8&D&0&0000`:       "",
		`HID\UNKNOWN`:                      "",
	} {
		if got := tree.device(id); got != want {
			t.Errorf("device(%s) = %q, want %q", id, got, want)
		}
	}
	if got := pnpTree(nil).device(`HID\A`); got != "" {
		t.Errorf("without a tree: %q", got)
	}
}

func TestParseCap(t *testing.T) {
	b := make([]byte, capSize)
	b[0], b[1] = 0x00, 0xff
	b[2] = 0x11
	b[12] = 0
	b[18], b[20] = 8, 19
	b[56] = 0x02
	c := parseCap(InputReport, false, b)
	want := HIDCap{Kind: InputReport, ReportID: 0x11, UsagePage: 0xff00, UsageMin: 2, UsageMax: 2, BitSize: 8, Count: 19}
	if c != want {
		t.Errorf("value cap = %+v, want %+v", c, want)
	}

	b = make([]byte, capSize)
	b[0] = 0x09
	b[2] = 0x02
	b[12] = 1
	b[18], b[20] = 1, 1
	b[56], b[58] = 1, 16
	c = parseCap(FeatureReport, true, b)
	want = HIDCap{Kind: FeatureReport, ReportID: 0x02, Button: true, UsagePage: 0x09, UsageMin: 1, UsageMax: 16}
	if c != want {
		t.Errorf("button cap = %+v, want %+v", c, want)
	}
}

func TestNoStringIsAskedOfADevice(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("files %v, %v", files, err)
	}
	asks := regexp.MustCompile(`HidD_Get(SerialNumber|Product|Manufacturer|Indexed)String`)
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if m := asks.Find(b); m != nil {
			t.Errorf("%s uses %s", f, m)
		}
	}
}
