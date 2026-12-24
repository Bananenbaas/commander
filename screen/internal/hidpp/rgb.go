// SPDX-License-Identifier: GPL-2.0-or-later

package hidpp

import "fmt"

const FeatureRGBEffects uint16 = 0x8071

// Source: hidpp20_rgb_effects_get_zone_info and hidpp20_rgb_effects_get_effect_info in src/hidpp20.c, libratbag (MIT)
const (
	rgbInfo       = 0
	rgbZoneEffect = 1
	rgbControl    = 5
	rgbPower      = 8
)

const (
	LampControlMouse    byte = 0x00
	LampControlService  byte = 0x02
	LampControlSoftware byte = 0x03
)

const (
	LampPowerActive byte = 0x01
	LampPowerIdle   byte = 0x02
	LampPowerOff    byte = 0x03
)

const (
	rgbGet        = 0x00
	rgbSet        = 0x01
	rgbControlEnd = 0x06
)

const rgbAll = 0xff

const MaxZoneEffects = 16

const ZoneEffectParams = 10

const zoneEffectEnd = 0x01

func (d *Device) ZoneEffects(zone byte) ([]uint16, error) {
	ix, err := d.Feature(FeatureRGBEffects)
	if err != nil {
		return nil, err
	}
	r, err := d.Request(ix, rgbInfo, zone, rgbAll, 0x00)
	if err != nil {
		return nil, err
	}
	if r[0] != zone {
		return nil, fmt.Errorf("hidpp: the effects of zone %d came back for zone %d", zone, r[0])
	}
	n := min(int(r[4]), MaxZoneEffects)
	ids := make([]uint16, 0, n)
	for e := range n {
		r, err := d.Request(ix, rgbInfo, zone, byte(e), 0x00)
		if err != nil {
			return nil, err
		}
		if r[0] != zone || r[1] != byte(e) {
			return nil, fmt.Errorf("hidpp: effect %d of zone %d came back as effect %d of zone %d", e, zone, r[1], r[0])
		}
		ids = append(ids, uint16(r[2])<<8|uint16(r[3]))
	}
	return ids, nil
}

func (d *Device) SetZoneEffect(zone, position byte, params [ZoneEffectParams]byte) error {
	ix, err := d.Feature(FeatureRGBEffects)
	if err != nil {
		return err
	}
	p := make([]byte, 0, 2+ZoneEffectParams+1)
	p = append(p, zone, position)
	p = append(p, params[:]...)
	p = append(p, zoneEffectEnd)
	_, err = d.Request(ix, rgbZoneEffect, p...)
	return err
}

func (d *Device) LampControl() (byte, error) {
	ix, err := d.Feature(FeatureRGBEffects)
	if err != nil {
		return 0, err
	}
	r, err := d.Request(ix, rgbControl, rgbGet)
	if err != nil {
		return 0, err
	}
	return r[1], nil
}

func (d *Device) GiveLampControlToMouse() error {
	ix, err := d.Feature(FeatureRGBEffects)
	if err != nil {
		return err
	}
	_, err = d.Request(ix, rgbControl, rgbSet, LampControlMouse, rgbControlEnd)
	return err
}

func (d *Device) LampPower() (byte, error) {
	ix, err := d.Feature(FeatureRGBEffects)
	if err != nil {
		return 0, err
	}
	r, err := d.Request(ix, rgbPower, rgbGet)
	if err != nil {
		return 0, err
	}
	return r[1], nil
}

func (d *Device) SwitchLampsOn() error {
	ix, err := d.Feature(FeatureRGBEffects)
	if err != nil {
		return err
	}
	_, err = d.Request(ix, rgbPower, rgbSet, LampPowerActive)
	return err
}
