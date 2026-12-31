// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import (
	"errors"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/deviceread"
)

func TestAReadDeviceIsOnlyCalledReadWhenItWas(t *testing.T) {
	mouse := device.HIDCollection{Path: "a", Vendor: 0x1532, Product: 0x007d, Name: "Razer mouse", Interface: 0, Number: -1, FeatureLen: 91}
	busy := func(b *bench) {
		b.sys.Access.OpenFeature = func(device.HIDCollection) (deviceread.FeatureTransport, error) { return nil, errors.New("in use") }
	}
	for name, tt := range map[string]struct {
		c             device.HIDCollection
		setup         func(*bench)
		keys          []string
		summary, step string
	}{
		"stopped at the pause": {mouse, busy, []string{"stop"}, textNotFinished, textNotFinished},
		"skipped":              {mouse, busy, []string{"s"}, "Skipped because it couldn't be opened: Razer mouse.", textNotRead},
		"read":                 {mouse, func(b *bench) { b.reads(razerAnswers) }, nil, textOnlyRead, textReadOnly},
		"Windows only": {plainDevice(0x1038, 0x161c, "SteelSeries Apex 5", 1), func(*bench) {}, nil,
			"The report now has the information from Windows about the SteelSeries Apex 5.", "The report now has the information from Windows about the SteelSeries Apex 5."},
	} {
		b := plainBench(t, tt.c)
		tt.setup(b)
		b.press("1", "").press(tt.keys...).press("n", "")
		b.run()
		label := tt.c.Name + " (" + strings.ToLower(hex4(tt.c.Vendor)+":"+hex4(tt.c.Product)) + ")"
		wants(t, name, b.report.String(), "Summary\n"+label+"\n  "+tt.summary+"\n", "\nResults by step\n"+label+": "+tt.step+"\n")
	}
}

func hex4(v uint16) string {
	const digits = "0123456789abcdef"
	return string([]byte{digits[v>>12], digits[v>>8&15], digits[v>>4&15], digits[v&15]})
}
