// SPDX-License-Identifier: GPL-2.0-or-later

package hidpp

import (
	"bytes"
	"errors"
	"testing"
)

// pattern returns a sector of n bytes holding i % 251 at i.
func pattern(n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(i % 251)
	}
	return b
}

// onboard returns the requests m got for the onboard profiles feature.
func onboard(m *FakeMouse) []Request {
	var out []Request
	for _, r := range m.Requests() {
		if r.Feature == FeatureOnboardProfiles {
			out = append(out, r)
		}
	}
	return out
}

func params(b ...byte) [16]byte {
	var p [16]byte
	copy(p[:], b)
	return p
}

func TestOnboardDescription(t *testing.T) {
	d := NewFakeMouse().Device()
	got, err := d.OnboardDescription()
	if err != nil {
		t.Fatal(err)
	}
	if got.MemoryModel != 1 || got.ProfileFormat != 4 || got.MacroFormat != 1 || got.Profiles != 5 ||
		got.ProfilesOutOfBox != 1 || got.Buttons != 6 || got.Sectors != 16 || got.SectorSize != 255 {
		t.Fatalf("description %+v", got)
	}
	if got.Raw != params(0x01, 0x04, 0x01, 0x05, 0x01, 0x06, 0x10, 0x00, 0xff, 0x0a, 0x04) {
		t.Fatalf("raw % x", got.Raw)
	}
}

func TestOnboardModeAndProfile(t *testing.T) {
	m := NewFakeMouse()
	d := m.Device()
	if mode, err := d.OnboardMode(); err != nil || mode != ModeOnboard {
		t.Fatalf("mode %d, %v", mode, err)
	}
	if p, err := d.CurrentProfile(); err != nil || p != 1 {
		t.Fatalf("current profile %d, %v", p, err)
	}
	m.Mode = ModeHost
	if mode, err := d.OnboardMode(); err != nil || mode != ModeHost {
		t.Fatalf("mode %d, %v; want 2", mode, err)
	}
}

// setModes returns the parameters of the requests that set the onboard
// mode, in order, the failed ones included.
func setModes(m *FakeMouse) [][16]byte {
	var out [][16]byte
	for _, r := range onboard(m) {
		if r.Function == 1 {
			out = append(out, r.Params)
		}
	}
	return out
}

func TestReloadProfile(t *testing.T) {
	m := NewFakeMouse()
	if err := m.Device().ReloadProfile(); err != nil {
		t.Fatal(err)
	}
	if m.Mode != ModeOnboard {
		t.Fatalf("mode %02x after the reload", m.Mode)
	}
	if got := setModes(m); len(got) != 2 || got[0] != params(0x02) || got[1] != params(0x01) {
		t.Fatalf("the mode was set with % x, want 02 then 01", got)
	}
	// The whole reports, after the feature lookup.
	w := m.Transports()[0].Written()
	if len(w) != 3 || !bytes.Equal(w[1], long(0x11, 0x01, 0x08, 0x1a, 0x02)) || !bytes.Equal(w[2], long(0x11, 0x01, 0x08, 0x1a, 0x01)) {
		t.Fatalf("written % x", w)
	}
	if len(m.Writes()) != 0 {
		t.Fatal("the reload wrote or selected")
	}
}

// The way back that fails is sent once more: the mouse is not left in host
// mode.
func TestReloadProfileSendsTheWayBackOnceMore(t *testing.T) {
	m := NewFakeMouse()
	m.Fail = map[int]byte{2: 4} // the lookup, 02, then the first 01
	if err := m.Device().ReloadProfile(); err != nil {
		t.Fatal(err)
	}
	if m.Mode != ModeOnboard {
		t.Fatalf("mode %02x after the reload", m.Mode)
	}
	if got := setModes(m); len(got) != 3 || got[0] != params(0x02) || got[1] != params(0x01) || got[2] != params(0x01) {
		t.Fatalf("the mode was set with % x, want 02, 01 and 01", got)
	}
}

// When the way back fails twice the error says that the mouse may be in
// host mode, and it is not sent a third time.
func TestReloadProfileThatCannotGoBack(t *testing.T) {
	m := NewFakeMouse()
	m.Fail = map[int]byte{2: 4, 3: 4}
	err := m.Device().ReloadProfile()
	var e *Error
	if !errors.Is(err, ErrHostMode) || !errors.As(err, &e) || e.Code != 4 {
		t.Fatalf("err = %v, want ErrHostMode around error code 4", err)
	}
	if got := setModes(m); len(got) != 3 {
		t.Fatalf("the mode was set %d times, want 3", len(got))
	}
	if m.Mode != ModeHost {
		t.Fatalf("the fake is in mode %02x", m.Mode)
	}
}

// A request for host mode that the mouse refuses changes nothing, and
// nothing more is sent.
func TestReloadProfileRefused(t *testing.T) {
	m := NewFakeMouse()
	m.Fail = map[int]byte{1: 5}
	err := m.Device().ReloadProfile()
	var e *Error
	if !errors.As(err, &e) || e.Code != 5 || errors.Is(err, ErrHostMode) {
		t.Fatalf("err = %v, want error code 5 without ErrHostMode", err)
	}
	if got := setModes(m); len(got) != 1 || m.Mode != ModeOnboard {
		t.Fatalf("the mode was set %d times, mode %02x", len(got), m.Mode)
	}
}

// A request for host mode that gets no answer may have been taken: the
// error says so, and the mouse is not asked again.
func TestReloadProfileWithoutAnAnswer(t *testing.T) {
	m := NewFakeMouse()
	d := m.Device()
	if _, err := d.Feature(FeatureOnboardProfiles); err != nil {
		t.Fatal(err)
	}
	m.Silent = true
	err := d.ReloadProfile()
	if !errors.Is(err, ErrHostMode) || !errors.Is(err, ErrTimeout) {
		t.Fatalf("err = %v, want ErrHostMode around ErrTimeout", err)
	}
	if got := setModes(m); len(got) != 1 {
		t.Fatalf("the mode was set %d times, want 1", len(got))
	}
}

func TestReadSectorOffsets(t *testing.T) {
	m := NewFakeMouse()
	m.Sectors[1] = pattern(255)
	got, err := m.Device().ReadSector(1, 255)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, m.Sectors[1]) {
		t.Fatal("the sector read differs")
	}
	rs := onboard(m)
	if len(rs) != 16 {
		t.Fatalf("%d requests, want 16", len(rs))
	}
	for i, r := range rs {
		off := i * 16
		if i == 15 {
			off = 0xef
		}
		if r.Function != 5 || r.Params != params(0x00, 0x01, byte(off>>8), byte(off)) {
			t.Fatalf("request %d: function %d params % x, want offset %04x", i, r.Function, r.Params, off)
		}
	}
}

func TestReadSectorRefusesATinySize(t *testing.T) {
	m := NewFakeMouse()
	m.Sectors[1] = pattern(255)
	if _, err := m.Device().ReadSector(1, 15); err == nil {
		t.Fatal("a size below 16 accepted")
	}
	if len(m.Requests()) != 0 {
		t.Fatal("a request was sent")
	}
}

func TestWriteSectorSequence(t *testing.T) {
	m := NewFakeMouse()
	m.Sectors[1] = make([]byte, 255)
	data := pattern(255)
	if err := m.Device().WriteSector(1, data); err != nil {
		t.Fatal(err)
	}
	rs := onboard(m)
	if len(rs) != 18 {
		t.Fatalf("%d requests, want 18", len(rs))
	}
	if rs[0].Function != 6 || rs[0].Params != params(0x00, 0x01, 0x00, 0x00, 0x00, 0xff) {
		t.Fatalf("start: function %d params % x", rs[0].Function, rs[0].Params)
	}
	for i := range 16 {
		r := rs[1+i]
		var want [16]byte
		copy(want[:], data[i*16:])
		if r.Function != 7 || r.Params != want {
			t.Fatalf("data call %d: function %d params % x, want % x", i, r.Function, r.Params, want)
		}
	}
	if last := rs[16].Params; last[15] != 0x00 || !bytes.Equal(last[:15], data[240:]) {
		t.Fatalf("last data call % x, want bytes 240 to 254 and 00", last)
	}
	if rs[17].Function != 8 || rs[17].Params != ([16]byte{}) {
		t.Fatalf("end: function %d params % x", rs[17].Function, rs[17].Params)
	}
	if !bytes.Equal(m.Sectors[1], data) {
		t.Fatal("the sector does not hold the data written")
	}
	// The whole reports, as the proof sent them.
	w := m.Transports()[0].Written()
	if !bytes.Equal(w[1], long(0x11, 0x01, 0x08, 0x6a, 0x00, 0x01, 0x00, 0x00, 0x00, 0xff)) {
		t.Fatalf("start report % x", w[1])
	}
	if !bytes.Equal(w[18], long(0x11, 0x01, 0x08, 0x8a)) {
		t.Fatalf("end report % x", w[18])
	}
}

func TestWriteSectorStopsAtTheFirstError(t *testing.T) {
	m := NewFakeMouse()
	before := pattern(255)
	m.Sectors[1] = bytes.Clone(before)
	m.Fail = map[int]byte{3: 5}
	err := m.Device().WriteSector(1, make([]byte, 255))
	var e *Error
	if !errors.As(err, &e) || e.Code != 5 {
		t.Fatalf("err = %v, want *Error with code 5", err)
	}
	if n := len(m.Requests()); n != 4 {
		t.Fatalf("%d requests, want 4: the write went on after the error", n)
	}
	if !bytes.Equal(m.Sectors[1], before) {
		t.Fatal("the sector changed")
	}
}

func TestWriteSectorRefusesEmptyData(t *testing.T) {
	m := NewFakeMouse()
	if err := m.Device().WriteSector(1, nil); err == nil {
		t.Fatal("empty data accepted")
	}
	if len(m.Requests()) != 0 {
		t.Fatal("a request was sent")
	}
}

func TestSetCurrentProfile(t *testing.T) {
	m := NewFakeMouse()
	if err := m.Device().SetCurrentProfile(1); err != nil {
		t.Fatal(err)
	}
	w := m.Transports()[0].Written()
	if len(w) != 2 || !bytes.Equal(w[1], long(0x11, 0x01, 0x08, 0x3a, 0x00, 0x01)) {
		t.Fatalf("written % x", w)
	}
}
