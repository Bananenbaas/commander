// SPDX-License-Identifier: GPL-2.0-or-later

package device

import (
	"errors"
	"testing"
)

// The DisplayPad's collections as Windows described them (docs/DISPLAYPAD.md).
var (
	padCmd  = Usage{Page: 0xff00, ID: 1}
	padData = Usage{Page: 0xff01, ID: 2}
)

func TestPickPair(t *testing.T) {
	cs := []collection{
		{UsagePage: 0x0001, Usage: 6, InputLen: 9, OutputLen: 2}, // keyboard
		{UsagePage: 0xff01, Usage: 2, OutputLen: 1025},
		{UsagePage: 0xff00, Usage: 1, InputLen: 65, OutputLen: 65, FeatureLen: 65},
	}
	ci, di, err := pickPair(cs, padCmd, padData)
	if err != nil || ci != 2 || di != 1 {
		t.Fatalf("pickPair = %d, %d, %v; want 2, 1", ci, di, err)
	}
}

func TestPickPairMissing(t *testing.T) {
	for _, cs := range [][]collection{
		nil,
		{{UsagePage: 0xff00, Usage: 1, InputLen: 65, OutputLen: 65}},
		{{UsagePage: 0xff01, Usage: 2, OutputLen: 1025}},
		// A command collection without input reports is not the one.
		{{UsagePage: 0xff00, Usage: 1, OutputLen: 65}, {UsagePage: 0xff01, Usage: 2, OutputLen: 1025}},
	} {
		if _, _, err := pickPair(cs, padCmd, padData); !errors.Is(err, ErrNoReports) {
			t.Errorf("pickPair(%v) = %v, want ErrNoReports", cs, err)
		}
	}
}

func TestPickPairRefusesTwo(t *testing.T) {
	cs := []collection{
		{UsagePage: 0xff00, Usage: 1, InputLen: 65, OutputLen: 65},
		{UsagePage: 0xff01, Usage: 2, OutputLen: 1025},
		{UsagePage: 0xff00, Usage: 1, InputLen: 65, OutputLen: 65},
	}
	if _, _, err := pickPair(cs, padCmd, padData); err == nil || errors.Is(err, ErrNoReports) {
		t.Fatalf("pickPair with two command collections = %v, want a refusal", err)
	}
}
