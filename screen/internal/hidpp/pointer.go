// SPDX-License-Identifier: GPL-2.0-or-later

package hidpp

import "fmt"

// Source: src/hidpp20.c, libratbag (MIT)
const (
	batteryVoltage = 0
	dpiSensorCount = 0
	dpiList        = 1
	rateList       = 0
)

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
