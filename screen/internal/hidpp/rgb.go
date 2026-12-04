// SPDX-License-Identifier: GPL-2.0-or-later

package hidpp

import "fmt"

// FeatureRGBEffects is the RGB effects feature (8071): the lamps of the
// mouse by zone.
const FeatureRGBEffects uint16 = 0x8071

// The functions of the RGB effects feature this package sends. Function 0
// reads the info of the device, a zone or an effect, with the parameters
// libratbag sends (src/hidpp20.c, hidpp20_rgb_effects_get_zone_info and
// hidpp20_rgb_effects_get_effect_info): the zone, then ff for the zone
// itself or the effect's position, then 00. Function 1 lights a zone with
// an effect, as G HUB sent it to our G703 in a USB capture on 2026-12-02.
// No other function is sent: the lighting the mouse keeps is written in
// the profile sector only. Nothing calls ZoneEffects and SetZoneEffect
// now: they are kept for live effects in host mode, as in onboard mode a
// zone effect does nothing visible (measured 2026-12-04).
//
// Functions 5 and 8 say who switches the lamps on and off and whether they
// are on, as measured on our G703 on 2026-12-04 with and without the
// Logitech LampArray Service (docs/design/g703-lighting.md). Each is a get
// with 00; the only sets are 01 00 06 for function 5 (the mouse in
// control) and 01 01 for function 8 (the lamps on). Function 7, two
// timers, does not steer the mouse in onboard mode and is never sent.
const (
	rgbInfo       = 0
	rgbZoneEffect = 1
	rgbControl    = 5
	rgbPower      = 8
)

// Who is in control of the lamps, byte 1 of function 5's answer.
const (
	LampControlMouse    byte = 0x00 // the mouse dims and switches off by itself
	LampControlService  byte = 0x02 // as read while the LampArray service ran
	LampControlSoftware byte = 0x03 // software for everything
)

// The lamp power modes, byte 1 of function 8's answer.
const (
	LampPowerActive byte = 0x01 // the lighting in use
	LampPowerIdle   byte = 0x02 // the lighting while lying still
	LampPowerOff    byte = 0x03 // the lamps off
)

// The parameter bytes of functions 5 and 8: the get, and the one set of
// each.
const (
	rgbGet        = 0x00
	rgbSet        = 0x01
	rgbControlEnd = 0x06 // the third byte of function 5, sent and read as 06
)

// rgbAll asks function 0 for the zone itself rather than for an effect.
const rgbAll = 0xff

// MaxZoneEffects is the most effects ZoneEffects reads of one zone. Our
// G703 lists 4.
const MaxZoneEffects = 16

// ZoneEffectParams is the number of parameter bytes of an effect: those of
// a profile's LED entry after its mode byte.
const ZoneEffectParams = 10

// zoneEffectEnd is the byte after the parameters of a zone effect, as
// G HUB sent it.
const zoneEffectEnd = 0x01

// ZoneEffects reads the effects of a zone (8071 function 0), in the order
// the mouse lists them: the effect ids by position. The zone's answer is
// the zone, a byte, its location (two bytes) and the number of effects; an
// effect's answer is the zone, the effect's position and its id (two
// bytes, big endian). Our G703 answered 00 00 00 01 04 for zone 0 and
// 00 02 00 03 for its effect 2.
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

// SetZoneEffect lights a zone with the effect at position in its list
// (8071 function 1): the zone, the position, the ten parameter bytes and
// 01, as G HUB sends it in host mode. The mouse keeps nothing of it. In
// onboard mode it does nothing visible (measured 2026-12-04).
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

// LampControl reads who switches the lamps on and off (8071 function 5
// with 00): LampControlMouse, LampControlService or LampControlSoftware.
// Our G703 answered 00 02 06 while the Logitech LampArray Service ran and
// 00 00 06 once the mouse was given control (measured 2026-12-04).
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

// GiveLampControlToMouse puts the mouse in control of its lamps (8071
// function 5 with 01 00 06): it then dims them and switches them off and
// on by itself, as measured on 2026-12-04. No other value is ever sent.
func (d *Device) GiveLampControlToMouse() error {
	ix, err := d.Feature(FeatureRGBEffects)
	if err != nil {
		return err
	}
	_, err = d.Request(ix, rgbControl, rgbSet, LampControlMouse, rgbControlEnd)
	return err
}

// LampPower reads the lamp power mode (8071 function 8 with 00):
// LampPowerActive, LampPowerIdle or LampPowerOff. Our G703 answered 00 03
// while the Logitech LampArray Service kept its lamps off (measured
// 2026-12-04).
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

// SwitchLampsOn sets the lamp power mode to active (8071 function 8 with
// 01 01). No other mode is ever sent.
func (d *Device) SwitchLampsOn() error {
	ix, err := d.Feature(FeatureRGBEffects)
	if err != nil {
		return err
	}
	_, err = d.Request(ix, rgbPower, rgbSet, LampPowerActive)
	return err
}
