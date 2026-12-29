// SPDX-License-Identifier: GPL-2.0-or-later

package everest

import (
	"errors"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/device"
)

func TestOnlyMeasuredInterface(t *testing.T) {
	c := device.HIDCollection{Vendor: Vendor, Product: Product, Interface: 3, UsagePage: 0xff00, Usage: 1, InputLen: 65, OutputLen: 65, FeatureLen: 65}
	if got, err := Find([]device.HIDCollection{c}); err != nil || got.Interface != 3 {
		t.Fatal(got, err)
	}
	for _, change := range []func(*device.HIDCollection){
		func(x *device.HIDCollection) { x.Interface = 2 },
		func(x *device.HIDCollection) { x.UsagePage++ },
		func(x *device.HIDCollection) { x.Usage++ },
		func(x *device.HIDCollection) { x.InputLen-- },
		func(x *device.HIDCollection) { x.OutputLen-- },
		func(x *device.HIDCollection) { x.FeatureLen-- },
		func(x *device.HIDCollection) { x.Caps = []device.HIDCap{{Kind: device.OutputReport, ReportID: 1}} },
	} {
		bad := c
		change(&bad)
		var refused *device.LayoutError
		if _, err := Find([]device.HIDCollection{bad}); !errors.As(err, &refused) {
			t.Errorf("accepted %+v: %v", bad, err)
		}
	}
	if _, err := Find([]device.HIDCollection{c, c}); err == nil {
		t.Fatal("two keyboards")
	}
	c.Product++
	if _, err := Find([]device.HIDCollection{c}); !errors.Is(err, ErrNotFound) {
		t.Error(err)
	}
}
