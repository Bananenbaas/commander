// SPDX-License-Identifier: GPL-2.0-or-later

package g703

import "math"

// Source: estimate_battery_level_percentage in lib/logitech_receiver/hidpp20.py, Solaar (github.com/pwr-Solaar/Solaar, GPL-2.0-or-later)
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

const (
	minMillivolts = 3000
	maxMillivolts = 4500
)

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

// Source: BATTERY_VOLTAGE_STATUS_CHARGING in src/hidpp20.h, libratbag (MIT)
// Source: decipher_battery_voltage in lib/logitech_receiver/hidpp20.py, Solaar (GPL-2.0-or-later)
func Charging(flags byte) bool {
	return flags&0x80 != 0 || flags&0x10 != 0
}
