// SPDX-License-Identifier: GPL-2.0-or-later

package apply

import (
	"image/color"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/light"
	"github.com/Bananenbaas/commander/screen/internal/proto"
)

// The fake keyboard for the tests of package apply_test, which may import
// packages that import apply.

// NewFake returns the fake keyboard of the tests.
func NewFake(t *testing.T) Keyboard { return newFake(t) }

// FakeNames returns the five profile names the fake keyboard holds.
func FakeNames(kb Keyboard) [5]string { return names(kb.(*fakeKB)) }

func FakeOwn(kb Keyboard, p byte, name string, c color.NRGBA) {
	f := kb.(*fakeKB)
	f.t.Helper()
	if f.b16 == nil {
		f.b16 = stored16(f.t)
	}
	if err := f.b16.SetName(int(p), name); err != nil {
		f.t.Fatal(err)
	}
	colors := new(proto.LightPayload)
	for led := range light.NumLEDs {
		proto.SetLED(colors, led, c.R, c.G, c.B)
	}
	f.b11[p] = stored11(f.t, p)
	f.b11[p].SetColors(colors)
	for i := range 35 {
		if err := f.b29[p].SetEntry(i, proto.Entry29{Key: 0x1e + p, Kind: 0x01, Label: "own"}); err != nil {
			f.t.Fatal(err)
		}
	}
}

func FakeProfile(kb Keyboard, p byte) []byte {
	f := kb.(*fakeKB)
	out := append([]byte(nil), f.b16.Bytes()[2+20*int(p):2+20*(int(p)+1)]...)
	out = append(out, f.b29[p].Bytes()...)
	out = append(out, f.b25[p].Bytes()...)
	return append(out, f.b11[p].Bytes()...)
}

func FakeShown(kb Keyboard, p byte) []byte {
	f := kb.(*fakeKB)
	var out []byte
	for i := range 35 {
		if e := f.b29[p].Entry(i); e.Kind == proto.KindApp {
			ty := f.b25[p].Type(i)
			out = append(append(out, byte(i), ty.Type, ty.Value), f.slots[e.Slot]...)
		}
	}
	if len(out) == 0 {
		f.t.Fatalf("KB7 profile %d shows no button of Commander", p)
	}
	t11 := f.b11[p]
	return append(append(out, t11.Colors()[:]...), byte(t11.Brightness()))
}
