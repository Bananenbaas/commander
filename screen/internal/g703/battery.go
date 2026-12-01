// SPDX-License-Identifier: GPL-2.0-or-later

package g703

import "math"

// voltageLevels is the table of Solaar (estimate_battery_level_percentage
// in lib/logitech_receiver/hidpp20.py, GPL-2.0-or-later,
// github.com/pwr-Solaar/Solaar): millivolts and the level in percent, from
// full to empty. Between two rows the level is taken on the straight line.
var voltageLevels = []struct {
	mv      uint16
	percent float64
}{
	{4186, 100},
	{4067, 90},
	{3989, 80},
	{3922, 70},
	{3859, 60},
	{3811, 50},
	{3778, 40},
	{3751, 30},
	{3717, 20},
	{3671, 10},
	{3646, 5},
	{3579, 2},
	{3500, 0},
}

// The voltages a reading may have; outside them it is not believed.
const (
	minMillivolts = 3000
	maxMillivolts = 4500
)

// BatteryPercent estimates the level from the voltage, with the table of
// Solaar (estimate_battery_level_percentage), rounded to 5. ok is false
// for a voltage outside 3000 to 4500 mV: nothing is shown rather than a guess.
func BatteryPercent(millivolts uint16) (percent int, ok bool) {
	if millivolts < minMillivolts || millivolts > maxMillivolts {
		return 0, false
	}
	top, bottom := voltageLevels[0], voltageLevels[len(voltageLevels)-1]
	var level float64
	switch {
	case millivolts >= top.mv:
		level = top.percent
	case millivolts <= bottom.mv:
		level = bottom.percent
	default:
		for i := range len(voltageLevels) - 1 {
			hi, lo := voltageLevels[i], voltageLevels[i+1]
			if millivolts >= lo.mv && millivolts <= hi.mv {
				level = lo.percent + (hi.percent-lo.percent)*float64(millivolts-lo.mv)/float64(hi.mv-lo.mv)
				break
			}
		}
	}
	return int(math.Round(level/5)) * 5, true
}

// Charging reports whether the status flags of the battery voltage answer
// (byte 2) say that the battery is charging: bit 7, which both libratbag
// (BATTERY_VOLTAGE_STATUS_CHARGING in src/hidpp20.h) and Solaar
// (decipher_battery_voltage) read so, or bit 4, which libratbag names
// wireless charging and Solaar a slow recharge. While it charges the
// voltage says little about the level, so no level is shown.
func Charging(flags byte) bool {
	return flags&0x80 != 0 || flags&0x10 != 0
}
