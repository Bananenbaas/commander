// SPDX-License-Identifier: GPL-2.0-or-later

package g703

import "testing"

// The battery of the owner's mouse, measured on 2026-12-01: 0x1001 function
// 0 answered 10 5b 00, which is 4187 mV with the flags 00 (not charging).
const (
	measuredMillivolts        = 0x105b
	measuredBatteryFlags byte = 0x00
)

func TestBatteryPercent(t *testing.T) {
	for _, c := range []struct {
		mv   uint16
		want int
	}{
		{4500, 100},
		{4186, 100}, // the top of the table
		{4067, 90},
		{3835, 55}, // halfway between 3811 (50) and 3859 (60)
		{3900, 65}, // 66.5, rounded to 5
		{3950, 75}, // 74.2, rounded to 5
		{3700, 15}, // 16.3, rounded to 5
		{3646, 5},
		{3600, 5}, // 2.9, rounded to 5
		{3540, 0}, // 1.0, rounded to 5
		{3500, 0}, // the bottom of the table
		{3000, 0},
	} {
		got, ok := BatteryPercent(c.mv)
		if !ok || got != c.want {
			t.Errorf("%d mV: %d%%, %v; want %d%%", c.mv, got, ok, c.want)
		}
	}
	for _, mv := range []uint16{0, 2999, 4501, 5000, 0xffff} {
		if got, ok := BatteryPercent(mv); ok {
			t.Errorf("%d mV gives %d%%; want nothing", mv, got)
		}
	}
}

func TestBatteryPercentAsMeasured(t *testing.T) {
	if Charging(measuredBatteryFlags) {
		t.Fatal("the measured flags read as charging")
	}
	got, ok := BatteryPercent(measuredMillivolts)
	if !ok || got != 100 {
		t.Fatalf("%d mV: %d%%, %v; want 100%%", measuredMillivolts, got, ok)
	}
}

func TestCharging(t *testing.T) {
	for flags, want := range map[byte]bool{
		0x00: false,
		0x20: false, // critical, not charging
		0x08: false, // fast charge type without the charging bit
		0x80: true,
		0x81: true,
		0x83: true,
		0x10: true, // wireless or slow charging
	} {
		if got := Charging(flags); got != want {
			t.Errorf("Charging(%02x) = %v", flags, got)
		}
	}
}
