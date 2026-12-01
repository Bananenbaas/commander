// SPDX-License-Identifier: GPL-2.0-or-later

package hidpp

import "fmt"

// The battery voltage (1001), the adjustable DPI (2201) and the report rate
// (8060): only the functions that read, numbered as libratbag numbers them
// (src/hidpp20.c: hidpp20_batteryvoltage_get_battery_voltage,
// hidpp20_adjustable_dpi_get_count, hidpp20_adjustable_dpi_get_dpi_list,
// hidpp20_adjustable_report_rate_get_report_rate_list). The functions that
// set a DPI value (2201 function 3) or a report rate (8060 function 2) are
// left out on purpose: Commander changes them in the profile sector only.
const (
	batteryVoltage = 0
	dpiSensorCount = 0
	dpiList        = 1
	rateList       = 0
)

// BatteryVoltage is 0x1001 function 0: millivolts (bytes 0 and 1, big
// endian) and the status flags (byte 2).
func (d *Device) BatteryVoltage() (millivolts uint16, flags byte, err error) {
	ix, err := d.Feature(FeatureBatteryVoltage)
	if err != nil {
		return 0, 0, err
	}
	r, err := d.Request(ix, batteryVoltage)
	if err != nil {
		return 0, 0, err
	}
	return uint16(r[0])<<8 | uint16(r[1]), r[2], nil
}

// SensorCount is 0x2201 function 0.
func (d *Device) SensorCount() (byte, error) {
	ix, err := d.Feature(FeatureAdjustableDPI)
	if err != nil {
		return 0, err
	}
	r, err := d.Request(ix, dpiSensorCount)
	if err != nil {
		return 0, err
	}
	return r[0], nil
}

// DPIList is 0x2201 function 1 for a sensor: the words after the sensor
// byte, big endian, up to the first zero. An answer for another sensor is
// an error.
func (d *Device) DPIList(sensor byte) ([]uint16, error) {
	ix, err := d.Feature(FeatureAdjustableDPI)
	if err != nil {
		return nil, err
	}
	r, err := d.Request(ix, dpiList, sensor)
	if err != nil {
		return nil, err
	}
	if r[0] != sensor {
		return nil, fmt.Errorf("hidpp: the DPI list of sensor %d came back for sensor %d", sensor, r[0])
	}
	var words []uint16
	for i := 1; i+1 < len(r); i += 2 {
		w := uint16(r[i])<<8 | uint16(r[i+1])
		if w == 0 {
			break
		}
		words = append(words, w)
	}
	return words, nil
}

// ReportRates is 0x8060 function 0: bit n set means n+1 ms.
func (d *Device) ReportRates() (flags byte, err error) {
	ix, err := d.Feature(FeatureReportRate)
	if err != nil {
		return 0, err
	}
	r, err := d.Request(ix, rateList)
	if err != nil {
		return 0, err
	}
	return r[0], nil
}
