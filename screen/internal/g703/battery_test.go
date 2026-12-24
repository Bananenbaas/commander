// SPDX-License-Identifier: GPL-2.0-or-later

package g703

import "testing"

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
		{4186, 100},
		{4067, 90},
		{3835, 55},
		{3900, 65},
		{3950, 75},
		{3700, 15},
		{3646, 5},
		{3600, 5},
		{3540, 0},
		{3500, 0},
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
		0x20: false,
		0x08: false,
		0x80: true,
		0x81: true,
		0x83: true,
		0x10: true,
	} {
		if got := Charging(flags); got != want {
			t.Errorf("Charging(%02x) = %v", flags, got)
		}
	}
}
