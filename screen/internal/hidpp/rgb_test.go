// SPDX-License-Identifier: GPL-2.0-or-later

package hidpp

import (
	"bytes"
	"errors"
	"slices"
	"testing"
)

func TestZoneEffectsAsMeasured(t *testing.T) {
	m := NewFakeMouse()
	d := m.Device()
	for zone := range byte(2) {
		ids, err := d.ZoneEffects(zone)
		if err != nil {
			t.Fatal(err)
		}
		if want := []uint16{0x0000, 0x0001, 0x0003, 0x000a}; !slices.Equal(ids, want) {
			t.Errorf("zone %d: %04x, want %04x", zone, ids, want)
		}
	}
	var got [][3]byte
	for _, r := range m.Requests() {
		if r.Feature == FeatureRGBEffects {
			if r.Function != 0 {
				t.Errorf("function %d", r.Function)
			}
			got = append(got, [3]byte{r.Params[0], r.Params[1], r.Params[2]})
		}
	}
	want := [][3]byte{
		{0, 0xff, 0}, {0, 0, 0}, {0, 1, 0}, {0, 2, 0}, {0, 3, 0},
		{1, 0xff, 0}, {1, 0, 0}, {1, 1, 0}, {1, 2, 0}, {1, 3, 0},
	}
	if !slices.Equal(got, want) {
		t.Errorf("requests % x, want % x", got, want)
	}
}

func TestZoneEffectsOfAZoneNotThere(t *testing.T) {
	m := NewFakeMouse()
	d := m.Device()
	ix, err := d.Feature(FeatureRGBEffects)
	if err != nil {
		t.Fatal(err)
	}
	var e *Error
	if _, err := d.ZoneEffects(5); !errors.As(err, &e) || e.Feature != ix {
		t.Errorf("zone 5: %v", err)
	}
}

func TestSetZoneEffectSendsWhatGHubSent(t *testing.T) {
	for name, c := range map[string]struct {
		zone, position byte
		params         [ZoneEffectParams]byte
		want           []byte
	}{
		"one color": {1, 1, [ZoneEffectParams]byte{0x64, 0xc6, 0xc6, 0x02},
			[]byte{0x11, 0x01, 0x07, 0x1a, 0x01, 0x01, 0x64, 0xc6, 0xc6, 0x02, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x01}},
		"breathing": {0, 3, [ZoneEffectParams]byte{0xf8, 0xe7, 0x1c, 0x13, 0x88, 0x00, 0x32},
			[]byte{0x11, 0x01, 0x07, 0x1a, 0x00, 0x03, 0xf8, 0xe7, 0x1c, 0x13, 0x88, 0x00, 0x32, 0x00, 0x00, 0x00, 0x01}},
		"color cycle": {1, 2, [ZoneEffectParams]byte{0x00, 0x00, 0x00, 0x00, 0x00, 0x1f, 0x40, 0x64},
			[]byte{0x11, 0x01, 0x07, 0x1a, 0x01, 0x02, 0x00, 0x00, 0x00, 0x00, 0x00, 0x1f, 0x40, 0x64, 0x00, 0x00, 0x01}},
	} {
		m := NewFakeMouse()
		d := m.Device()
		if err := d.SetZoneEffect(c.zone, c.position, c.params); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		w := m.Transports()[0].Written()
		last := w[len(w)-1]
		want := make([]byte, LongLen)
		copy(want, c.want)
		if !bytes.Equal(last, want) {
			t.Errorf("%s: % x, want % x", name, last, want)
		}
	}
}

func lastReport(m *FakeMouse) []byte {
	w := m.Transports()[0].Written()
	return w[len(w)-1]
}

func TestLampControlAndPowerBytes(t *testing.T) {
	m := NewFakeMouse()
	m.LampControl, m.LampPower = LampControlService, LampPowerOff
	d := m.Device()

	control, err := d.LampControl()
	if err != nil || control != 0x02 {
		t.Fatalf("LampControl: %02x, %v", control, err)
	}
	if got, want := lastReport(m), long(0x11, 0x01, 0x07, 0x5a, 0x00); !bytes.Equal(got, want) {
		t.Errorf("the get of function 5: % x, want % x", got, want)
	}
	power, err := d.LampPower()
	if err != nil || power != 0x03 {
		t.Fatalf("LampPower: %02x, %v", power, err)
	}
	if got, want := lastReport(m), long(0x11, 0x01, 0x07, 0x8a, 0x00); !bytes.Equal(got, want) {
		t.Errorf("the get of function 8: % x, want % x", got, want)
	}

	if err := d.GiveLampControlToMouse(); err != nil {
		t.Fatal(err)
	}
	if got, want := lastReport(m), long(0x11, 0x01, 0x07, 0x5a, 0x01, 0x00, 0x06); !bytes.Equal(got, want) {
		t.Errorf("the set of function 5: % x, want % x", got, want)
	}
	if err := d.SwitchLampsOn(); err != nil {
		t.Fatal(err)
	}
	if got, want := lastReport(m), long(0x11, 0x01, 0x07, 0x8a, 0x01, 0x01); !bytes.Equal(got, want) {
		t.Errorf("the set of function 8: % x, want % x", got, want)
	}

	if control, err = d.LampControl(); err != nil || control != LampControlMouse {
		t.Errorf("LampControl after the set: %02x, %v", control, err)
	}
	if power, err = d.LampPower(); err != nil || power != LampPowerActive {
		t.Errorf("LampPower after the set: %02x, %v", power, err)
	}
}

func TestLampValues(t *testing.T) {
	if LampControlMouse != 0x00 || LampControlService != 0x02 || LampControlSoftware != 0x03 {
		t.Error("the lamp control values are not 00, 02 and 03")
	}
	if LampPowerActive != 0x01 || LampPowerIdle != 0x02 || LampPowerOff != 0x03 {
		t.Error("the lamp power modes are not 01, 02 and 03")
	}
}
