// SPDX-License-Identifier: GPL-2.0-or-later

package module

import (
	"slices"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/device"
)

func TestRefusalTexts(t *testing.T) {
	const update, help = "Check for a Commander update.", "If there's no update, select Help to report the problem."
	kb7, pad, mine := DeviceName{Name: "KB7"}, DeviceName{Name: "DisplayPad"}, DeviceName{Name: "my board", Given: true}
	for _, tt := range []struct {
		n      DeviceName
		r      device.Refusal
		lines  []string
		reason string
	}{
		{kb7, device.Refusal{Kind: device.Firmware, Version: "1.42"},
			[]string{"The KB7 is connected, but Commander doesn't support its firmware (version 1.42) yet.", update, help},
			"Commander doesn't support the KB7's firmware yet."},
		{pad, device.Refusal{Kind: device.Firmware},
			[]string{"The DisplayPad is connected, but Commander doesn't support its firmware yet.", update, help},
			"Commander doesn't support the DisplayPad's firmware yet."},
		{mine, device.Refusal{Kind: device.Firmware, Version: "1.42"},
			[]string{"My board is connected, but Commander doesn't support its firmware (version 1.42) yet.", update, help},
			"Commander doesn't support my board's firmware yet."},
		{kb7, device.Refusal{Kind: device.Incomplete},
			[]string{"The KB7 isn't responding.", "Unplug the KB7 and plug it back in."},
			"The KB7 isn't responding."},
		{mine, device.Refusal{Kind: device.Incomplete},
			[]string{"My board isn't responding.", "Unplug my board and plug it back in."},
			"My board isn't responding."},
		{kb7, device.Refusal{}, nil, ""},
	} {
		if got := RefusalLines(tt.n, tt.r); !slices.Equal(got, tt.lines) {
			t.Errorf("%s %+v:\n got %q\nwant %q", tt.n.Name, tt.r, got, tt.lines)
		}
		if got := RefusalReason(tt.n, tt.r); got != tt.reason {
			t.Errorf("%s %+v: reason %q, want %q", tt.n.Name, tt.r, got, tt.reason)
		}
	}
}
