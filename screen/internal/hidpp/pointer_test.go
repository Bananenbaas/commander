// SPDX-License-Identifier: GPL-2.0-or-later

package hidpp

import (
	"bytes"
	"errors"
	"slices"
	"testing"
)

// The answers of the owner's mouse to the three features, as g703 measure
// printed them on 2026-12-01 (g703-measure-2026-12-01-1.txt): the 16
// parameter bytes. The mouse was on its own memory, G HUB closed.
var (
	answerBattery = [16]byte{0x10, 0x5b}                         // 1001 index 06 function 0
	answerSensors = [16]byte{0x01}                               // 2201 index 0b function 0
	answerDPIList = [16]byte{0x00, 0x00, 0x64, 0xe0, 0x32, 0x64} // 2201 index 0b function 1, params 00
	answerRates   = [16]byte{0x8b}                               // 8060 index 0a function 0
)

// cannedMouse is a fake that holds the measured answers, set here so the
// tests do not lean on the fake's own values.
func cannedMouse() *FakeMouse {
	m := NewFakeMouse()
	m.Canned = map[uint16]map[byte][]byte{
		FeatureBatteryVoltage: {0: answerBattery[:]},
		FeatureAdjustableDPI:  {0: answerSensors[:], 1: answerDPIList[:]},
		FeatureReportRate:     {0: answerRates[:]},
	}
	return m
}

// lookupThen checks that the reports written are the lookup of the feature
// id and then the request.
func lookupThen(t *testing.T, m *FakeMouse, id uint16, request []byte) {
	t.Helper()
	w := m.Transports()[0].Written()
	if len(w) != 2 {
		t.Fatalf("%d reports written, want the lookup and the request", len(w))
	}
	if want := long(0x11, 0x01, 0x00, 0x0a, byte(id>>8), byte(id)); !bytes.Equal(w[0], want) {
		t.Fatalf("lookup % x, want % x", w[0], want)
	}
	if !bytes.Equal(w[1], request) {
		t.Fatalf("request % x, want % x", w[1], request)
	}
}

func TestBatteryVoltage(t *testing.T) {
	m := cannedMouse()
	mv, flags, err := m.Device().BatteryVoltage()
	if err != nil {
		t.Fatal(err)
	}
	if mv != 4187 || flags != 0x00 {
		t.Fatalf("%d mV, flags %02x; want 4187 mV (105b), flags 00", mv, flags)
	}
	lookupThen(t, m, FeatureBatteryVoltage, long(0x11, 0x01, 0x06, 0x0a))
}

func TestSensorCount(t *testing.T) {
	m := cannedMouse()
	n, err := m.Device().SensorCount()
	if err != nil || n != 1 {
		t.Fatalf("%d sensors, %v; want 1", n, err)
	}
	lookupThen(t, m, FeatureAdjustableDPI, long(0x11, 0x01, 0x0b, 0x0a))
}

func TestDPIList(t *testing.T) {
	m := cannedMouse()
	words, err := m.Device().DPIList(0)
	if err != nil {
		t.Fatal(err)
	}
	// 0064 is 100, e032 the step of 50, 6400 is 25600.
	if want := []uint16{0x0064, 0xe032, 0x6400}; !slices.Equal(words, want) {
		t.Fatalf("words %04x, want %04x", words, want)
	}
	lookupThen(t, m, FeatureAdjustableDPI, long(0x11, 0x01, 0x0b, 0x1a, 0x00))
}

func TestDPIListShapes(t *testing.T) {
	cases := []struct {
		name   string
		answer []byte
		want   []uint16
		bad    bool
	}{
		{"seven words, no zero", []byte{0x00, 0x01, 0x90, 0x03, 0x20, 0x06, 0x40, 0x0c, 0x80, 0x0f, 0xa0, 0x12, 0xc0, 0x19, 0x00, 0x99},
			[]uint16{400, 800, 1600, 3200, 4000, 4800, 6400}, false},
		{"empty", []byte{0x00}, nil, false},
		{"another sensor", []byte{0x01, 0x00, 0x64}, nil, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m := NewFakeMouse()
			m.Canned[FeatureAdjustableDPI] = map[byte][]byte{1: c.answer}
			words, err := m.Device().DPIList(0)
			if c.bad {
				if err == nil {
					t.Fatalf("words %04x accepted", words)
				}
				return
			}
			if err != nil || !slices.Equal(words, c.want) {
				t.Fatalf("words %d, %v; want %d", words, err, c.want)
			}
		})
	}
}

func TestReportRates(t *testing.T) {
	m := cannedMouse()
	flags, err := m.Device().ReportRates()
	if err != nil || flags != 0x8b {
		t.Fatalf("flags %02x, %v; want 8b", flags, err)
	}
	lookupThen(t, m, FeatureReportRate, long(0x11, 0x01, 0x0a, 0x0a))
}

func TestPointerFeaturesMissing(t *testing.T) {
	m := NewFakeMouse()
	m.Features = slices.DeleteFunc(m.Features, func(id uint16) bool {
		return id == FeatureBatteryVoltage || id == FeatureAdjustableDPI || id == FeatureReportRate
	})
	d := m.Device()
	if _, _, err := d.BatteryVoltage(); !errors.Is(err, ErrNoFeature) {
		t.Errorf("battery: %v", err)
	}
	if _, err := d.SensorCount(); !errors.Is(err, ErrNoFeature) {
		t.Errorf("sensor count: %v", err)
	}
	if _, err := d.DPIList(0); !errors.Is(err, ErrNoFeature) {
		t.Errorf("DPI list: %v", err)
	}
	if _, err := d.ReportRates(); !errors.Is(err, ErrNoFeature) {
		t.Errorf("rates: %v", err)
	}
}

// The fake mouse answers the three features as the owner's mouse did.
func TestFakeMouseAnswersAsMeasured(t *testing.T) {
	m := NewFakeMouse()
	for _, c := range []struct {
		id   uint16
		fn   byte
		want [16]byte
	}{
		{FeatureBatteryVoltage, 0, answerBattery},
		{FeatureAdjustableDPI, 0, answerSensors},
		{FeatureAdjustableDPI, 1, answerDPIList},
		{FeatureReportRate, 0, answerRates},
	} {
		var got [16]byte
		copy(got[:], m.Canned[c.id][c.fn])
		if len(m.Canned[c.id][c.fn]) != 16 || got != c.want {
			t.Errorf("%04x function %d: % x, want % x", c.id, c.fn, m.Canned[c.id][c.fn], c.want)
		}
	}
}
