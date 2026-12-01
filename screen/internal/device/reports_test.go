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
func measuredReceiver() []collection {
	return []collection{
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

func TestPickReports(t *testing.T) {
	cs := measuredReceiver()
	long, short, err := pickReports(cs)
	if err != nil || long != 4 || short != 2 {
		t.Fatalf("pickReports = %d, %d, %v; want 4, 2", long, short, err)
	}

	noShort := append(append([]collection(nil), cs[:2]...), cs[3:]...)
	long, short, err = pickReports(noShort)
	if err != nil || short != -1 || noShort[long].Usage != 0x0002 {
		t.Fatalf("without the short one: %d, %d, %v", long, short, err)
	}

	noLong := append(append([]collection(nil), cs[:4]...), cs[5:]...)
	if _, _, err := pickReports(noLong); !errors.Is(err, ErrNoReports) {
		t.Fatalf("without the long one: %v, want ErrNoReports", err)
	}
	if _, _, err := pickReports(nil); !errors.Is(err, ErrNoReports) {
		t.Fatalf("no collections: %v, want ErrNoReports", err)
	}

	twoLong := append(append([]collection(nil), cs...), cs[4])
	if _, _, err := pickReports(twoLong); err == nil || errors.Is(err, ErrNoReports) {
		t.Fatalf("two long collections: %v, want an error that is not ErrNoReports", err)
	}
}
