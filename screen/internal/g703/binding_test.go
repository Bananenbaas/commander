// SPDX-License-Identifier: GPL-2.0-or-later

package g703

import (
	"bytes"
	"errors"
	"testing"
)

func TestParseBindingKinds(t *testing.T) {
	cases := []struct {
		raw  [4]byte
		want Binding
	}{
		{[4]byte{0x80, 0x01, 0x00, 0x01}, Binding{Kind: KindMouse, Button: MouseLeft}},
		{[4]byte{0x80, 0x01, 0x00, 0x02}, Binding{Kind: KindMouse, Button: MouseRight}},
		{[4]byte{0x80, 0x01, 0x00, 0x04}, Binding{Kind: KindMouse, Button: MouseMiddle}},
		{[4]byte{0x80, 0x01, 0x00, 0x08}, Binding{Kind: KindMouse, Button: MouseBack}},
		{[4]byte{0x80, 0x01, 0x00, 0x10}, Binding{Kind: KindMouse, Button: MouseForward}},
		{[4]byte{0x80, 0x01, 0x00, 0x20}, Binding{Kind: KindOther}},
		{[4]byte{0x80, 0x01, 0x00, 0x03}, Binding{Kind: KindOther}},
		{[4]byte{0x80, 0x02, 0x00, 0x47}, Binding{Kind: KindKey, Usage: 0x47}},
		{[4]byte{0x80, 0x02, 0x03, 0x04}, Binding{Kind: KindKey, Mods: ModCtrl | ModShift, Usage: 0x04}},
		{[4]byte{0x80, 0x02, 0x10, 0x04}, Binding{Kind: KindOther}},
		{[4]byte{0x80, 0x02, 0x00, 0x00}, Binding{Kind: KindOther}},
		{[4]byte{0x80, 0x03, 0x00, 0xe9}, Binding{Kind: KindOther}},
		{[4]byte{0x90, 0x03, 0x00, 0x00}, Binding{Kind: KindDPI, DPI: DPINext}},
		{[4]byte{0x90, 0x04, 0x00, 0x00}, Binding{Kind: KindDPI, DPI: DPIPrevious}},
		{[4]byte{0x90, 0x05, 0x00, 0x00}, Binding{Kind: KindDPI, DPI: DPICycle}},
		{[4]byte{0x90, 0x06, 0x00, 0x00}, Binding{Kind: KindOther}},
		{[4]byte{0x90, 0x05, 0x00, 0x01}, Binding{Kind: KindOther}},
		{[4]byte{0xff, 0xff, 0xff, 0xff}, Binding{Kind: KindNone}},
		{[4]byte{0x00, 0x01, 0x00, 0x10}, Binding{Kind: KindOther}},
	}
	for _, c := range cases {
		got := ParseBinding(c.raw)
		want := c.want
		want.Raw = c.raw
		if got != want {
			t.Errorf("% x: %+v, want %+v", c.raw, got, want)
		}
	}
}

func TestBindingBothWays(t *testing.T) {
	for _, b := range []Binding{
		{Kind: KindMouse, Button: MouseLeft},
		{Kind: KindMouse, Button: MouseForward},
		{Kind: KindKey, Usage: 0x47},
		{Kind: KindKey, Mods: ModCtrl | ModShift | ModAlt | ModWin, Usage: 0x04},
		{Kind: KindDPI, DPI: DPINext},
		{Kind: KindDPI, DPI: DPIPrevious},
		{Kind: KindDPI, DPI: DPICycle},
		{Kind: KindNone},
	} {
		if got := ParseBinding(b.Bytes()); !got.Same(b) {
			t.Errorf("%+v: % x parses as %+v", b, b.Bytes(), got)
		}
	}
	if got := (Binding{Kind: KindNone}).Bytes(); got != [4]byte{0xff, 0xff, 0xff, 0xff} {
		t.Errorf("nothing is % x", got)
	}
	raw := [4]byte{0x00, 0x01, 0x00, 0x10}
	if got := ParseBinding(raw).Bytes(); got != raw {
		t.Errorf("other: % x, want the bytes read % x", got, raw)
	}
}

func TestSetButtonFixed(t *testing.T) {
	p := measured(t)
	before := p.Bytes()
	if err := p.SetButton(ButtonLeft, Binding{Kind: KindMouse, Button: MouseBack}); !errors.Is(err, ErrFixed) {
		t.Errorf("Left click to Back: %v, want ErrFixed", err)
	}
	if err := p.SetButton(ButtonRight, Binding{Kind: KindNone}); !errors.Is(err, ErrFixed) {
		t.Errorf("Right click to nothing: %v, want ErrFixed", err)
	}
	if !bytes.Equal(p.Bytes(), before) {
		t.Fatal("the profile changed")
	}
	if err := p.SetButton(ButtonLeft, p.Button(ButtonLeft)); err != nil {
		t.Errorf("Left click to itself: %v", err)
	}
}

// withButton is the measured profile with the binding of button i set in
// the bytes.
func withButton(t *testing.T, i int, raw [4]byte) *Profile {
	t.Helper()
	s := load(t, "sector-0001.bin")
	copy(s[32+4*i:], raw[:])
	crc := CRC(s[:253])
	s[253], s[254] = byte(crc>>8), byte(crc)
	p, err := Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestSetButtonKeepsWhatItDoesNotKnow(t *testing.T) {
	macro := [4]byte{0x00, 0x01, 0x00, 0x10}
	p := withButton(t, ButtonForward, macro)
	before := p.Bytes()
	other := p.Button(ButtonForward)
	if other.Kind != KindOther {
		t.Fatalf("kind %v, want other", other.Kind)
	}
	if err := p.SetButton(ButtonForward, other); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(p.Bytes(), before) {
		t.Fatal("the bytes changed")
	}
	if err := p.SetButton(ButtonBack, other); !errors.Is(err, ErrBinding) {
		t.Errorf("another button's macro on Back: %v, want ErrBinding", err)
	}
	if !bytes.Equal(p.Bytes(), before) {
		t.Fatal("a refused binding changed the bytes")
	}
}

func TestSetButtonRefusesWhatCannotBeStored(t *testing.T) {
	for _, b := range []Binding{
		{Kind: KindKey},
		{Kind: KindKey, Usage: 0x04, Mods: 0x10},
		{Kind: KindMouse, Button: 0x0020},
		{Kind: KindDPI, DPI: 0x06},
		{Kind: Kind(42)},
	} {
		p := measured(t)
		before := p.Bytes()
		if err := p.SetButton(ButtonWheel, b); !errors.Is(err, ErrBinding) {
			t.Errorf("%+v: %v, want ErrBinding", b, err)
		}
		if !bytes.Equal(p.Bytes(), before) {
			t.Errorf("%+v: the profile changed", b)
		}
	}
	p := measured(t)
	if err := p.SetButton(Buttons, Binding{Kind: KindNone}); err == nil {
		t.Error("a seventh button was set")
	}
}

func TestSameIgnoresRaw(t *testing.T) {
	a := ParseBinding([4]byte{0xff, 0xff, 0xff, 0xff})
	b := ParseBinding([4]byte{0xff, 0x00, 0x00, 0x00})
	if !a.Same(b) {
		t.Error("two ways of nothing differ")
	}
	k := Binding{Kind: KindKey, Usage: 0x47}
	if !k.Same(ParseBinding([4]byte{0x80, 0x02, 0x00, 0x47})) {
		t.Error("a key without Raw differs from the key read")
	}
	if k.Same(Binding{Kind: KindKey, Usage: 0x47, Mods: ModCtrl}) {
		t.Error("a modifier is ignored")
	}
	if (Binding{Kind: KindMouse, Button: MouseBack}).Same(Binding{Kind: KindMouse, Button: MouseForward}) {
		t.Error("two mouse buttons are the same")
	}
	if (Binding{Kind: KindDPI, DPI: DPINext}).Same(Binding{Kind: KindDPI, DPI: DPICycle}) {
		t.Error("two DPI functions are the same")
	}
	x := ParseBinding([4]byte{0x00, 0x01, 0x00, 0x10})
	y := ParseBinding([4]byte{0x00, 0x01, 0x00, 0x11})
	if x.Same(y) || !x.Same(x) {
		t.Error("other bindings are compared by their bytes")
	}
	if (Binding{Kind: KindNone}).Same(Binding{Kind: KindMouse, Button: MouseLeft}) {
		t.Error("two kinds are the same")
	}
}
