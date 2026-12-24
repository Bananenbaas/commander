// SPDX-License-Identifier: GPL-2.0-or-later

package device

import (
	"errors"
	"strings"
	"testing"
)

func TestMatchesID(t *testing.T) {
	receiver := `\\?\hid#vid_046d&pid_c539&mi_02&col02#8&2b4c1a3f&0&0001#{4d1e55b2-f16f-11cf-88cb-001111000030}`
	for _, tc := range []struct {
		path string
		want bool
	}{
		{receiver, true},
		{strings.ToUpper(receiver), true},
		{`\\?\hid#vid_046d&pid_c232&mi_00#8&1&0&0000#{4d1e55b2-f16f-11cf-88cb-001111000030}`, false},
		{`\\?\hid#vid_10f5&pid_5038&mi_02&col01#9&3&0&0000#{4d1e55b2-f16f-11cf-88cb-001111000030}`, false},
		{"", false},
	} {
		if got := matchesID(tc.path, 0x046d, 0xc539); got != tc.want {
			t.Errorf("matchesID(%q) = %v, want %v", tc.path, got, tc.want)
		}
	}
}

// measuredReceiver is the receiver's collections as Windows listed them on
// 2026-11-30.
func measuredReceiver() []HIDCollection {
	return []HIDCollection{
		{UsagePage: 0x0001, Usage: 0x0002, InputLen: 9},
		{UsagePage: 0x000c, Usage: 0x0001, InputLen: 5},
		{UsagePage: 0xff00, Usage: 0x0001, InputLen: 7, OutputLen: 7},
		{UsagePage: 0x0001, Usage: 0x0080, InputLen: 2},
		{UsagePage: 0xff00, Usage: 0x0002, InputLen: 20, OutputLen: 20},
		{UsagePage: 0xff00, Usage: 0x0004, InputLen: 32, OutputLen: 32},
		{UsagePage: 0x0001, Usage: 0x0006, InputLen: 9, OutputLen: 2},
		{UsagePage: 0xffbc, Usage: 0x0088, InputLen: 2},
	}
}

func TestHIDPPLayout(t *testing.T) {
	l := HIDPP("receiver", 0x046d, 0xc539)
	cs := measuredReceiver()
	for i := range cs {
		cs[i].Interface, cs[i].Number = 0, i+1
	}
	idx, err := l.Find(cs)
	if err != nil || idx[0] != 4 || idx[1] != 2 {
		t.Fatalf("Find = %v, %v; want 4, 2", idx, err)
	}

	noShort := append(append([]HIDCollection(nil), cs[:2]...), cs[3:]...)
	idx, err = l.Find(noShort)
	if err != nil || idx[1] != -1 || noShort[idx[0]].Usage != 0x0002 {
		t.Fatalf("without the short one: %v, %v", idx, err)
	}

	noLong := append(append([]HIDCollection(nil), cs[:4]...), cs[5:]...)
	var le *LayoutError
	if _, err := l.Find(noLong); !errors.Is(err, ErrNoReports) || !errors.As(err, &le) {
		t.Fatalf("without the long one: %v, want ErrNoReports and a LayoutError", err)
	}
	if _, err := l.Find(nil); !errors.Is(err, ErrNoReports) || errors.As(err, &le) {
		t.Fatalf("no collections: %v, want ErrNoReports alone", err)
	}

	if _, err := l.Find(append(append([]HIDCollection(nil), cs...), cs...)); err == nil || errors.Is(err, ErrNoReports) {
		t.Fatalf("two receivers: %v, want an error that is not ErrNoReports", err)
	}
}
