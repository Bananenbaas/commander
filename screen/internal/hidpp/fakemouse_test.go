// SPDX-License-Identifier: GPL-2.0-or-later

package hidpp

import (
	"bytes"
	"errors"
	"testing"
)

func TestFakeMouseOff(t *testing.T) {
	m := NewFakeMouse()
	m.Off = true
	_, _, err := m.Device().Ping()
	var e *Error
	if !errors.As(err, &e) || !e.Legacy || e.Code != m.OffCode {
		t.Fatalf("err = %v, want a HID++ 1.0 error with code %d", err, m.OffCode)
	}
}

func TestFakeMouseSilent(t *testing.T) {
	m := NewFakeMouse()
	m.Silent = true
	if _, _, err := m.Device().Ping(); !errors.Is(err, ErrTimeout) {
		t.Fatalf("err = %v, want ErrTimeout", err)
	}
	if len(m.Requests()) != 1 {
		t.Fatal("the request was not recorded")
	}
}

func TestFakeMouseNoise(t *testing.T) {
	m := NewFakeMouse()
	m.Noise = [][]byte{
		long(0x11, 0x01, 0x08, 0x5d, 0x01),
		long(0x11, 0x01, 0x00, 0x1b, 0x09, 0x09, 0xaa),
		short(0x10, 0x01, 0x41, 0x0c, 0x02),
	}
	d := m.Device()
	if major, minor, err := d.Ping(); err != nil || major != 4 || minor != 2 {
		t.Fatalf("ping %d.%d, %v", major, minor, err)
	}
	if name, err := d.Name(); err != nil || name != m.Name {
		t.Fatalf("name %q, %v", name, err)
	}
}

func TestFakeMouseStored(t *testing.T) {
	m := NewFakeMouse()
	m.Sectors[1] = make([]byte, 255)
	m.Stored = func(sector uint16, data []byte) []byte {
		out := bytes.Clone(data)
		out[10] ^= 0xff
		return out
	}
	d := m.Device()
	data := pattern(255)
	if err := d.WriteSector(1, data); err != nil {
		t.Fatal(err)
	}
	back, err := d.ReadSector(1, 255)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(back, data) {
		t.Fatal("the read back equals the data although Stored changed it")
	}
}

func TestFakeMouseSetsTheMode(t *testing.T) {
	m := NewFakeMouse()
	d := m.Device()
	ix, err := d.Feature(FeatureOnboardProfiles)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Request(ix, 1, ModeHost); err != nil || m.Mode != ModeHost {
		t.Fatalf("mode %d, %v", m.Mode, err)
	}
	if mode, err := d.OnboardMode(); err != nil || mode != ModeHost {
		t.Fatalf("mode read %d, %v", mode, err)
	}
	if _, err := d.Request(ix, 1, ModeOnboard); err != nil || m.Mode != ModeOnboard {
		t.Fatalf("mode %d, %v", m.Mode, err)
	}
	// A mode that does not exist is refused and not recorded.
	_, err = d.Request(ix, 1, 0x03)
	var e *Error
	if !errors.As(err, &e) || e.Code != 2 || m.Mode != ModeOnboard {
		t.Fatalf("mode %d, err = %v, want error code 2", m.Mode, err)
	}
	if got := m.ModesSet(); !bytes.Equal(got, []byte{ModeHost, ModeOnboard}) {
		t.Fatalf("modes set % x", got)
	}
	if len(m.Writes()) != 0 {
		t.Fatal("a mode change counted as a write")
	}
}

func TestFakeMouseRefusesDataWithoutAStart(t *testing.T) {
	m := NewFakeMouse()
	d := m.Device()
	ix, _ := d.Feature(FeatureOnboardProfiles)
	_, err := d.Request(ix, 7, make([]byte, 16)...)
	var e *Error
	if !errors.As(err, &e) || e.Code != 2 {
		t.Fatalf("err = %v, want error code 2", err)
	}
	if _, err := d.ReadSector(9, 255); !errors.As(err, &e) || e.Code != 2 {
		t.Fatalf("read of an unknown sector: %v, want error code 2", err)
	}
}

func TestFakeMouseWrites(t *testing.T) {
	m := NewFakeMouse()
	m.Sectors[1] = pattern(255)
	d := m.Device()
	d.Ping()
	d.ReadSector(1, 255)
	if len(m.Writes()) != 0 {
		t.Fatal("reads counted as writes")
	}
	d.SetCurrentProfile(1)
	if w := m.Writes(); len(w) != 1 || w[0].Function != 3 {
		t.Fatalf("writes %+v", w)
	}
}

func TestFakeMouseOpensAConnectionPerDevice(t *testing.T) {
	m := NewFakeMouse()
	a := m.Device()
	a.Close()
	b := m.Device()
	if _, _, err := b.Ping(); err != nil {
		t.Fatalf("a second connection after Close: %v", err)
	}
	ts := m.Transports()
	if len(ts) != 2 || !ts[0].Closed() || ts[1].Closed() {
		t.Fatal("each Device should have its own transport")
	}
}
