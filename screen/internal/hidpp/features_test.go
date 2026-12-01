// SPDX-License-Identifier: GPL-2.0-or-later

package hidpp

import (
	"bytes"
	"errors"
	"fmt"
	"testing"
)

func TestPing(t *testing.T) {
	m := NewFakeMouse()
	d := m.Device()
	major, minor, err := d.Ping()
	if err != nil {
		t.Fatal(err)
	}
	if major != 4 || minor != 2 {
		t.Fatalf("protocol %d.%d, want 4.2", major, minor)
	}
	tr := m.Transports()[0]
	if w := tr.Written(); len(w) != 1 || !bytes.Equal(w[0], long(0x11, 0x01, 0x00, 0x1a, 0x00, 0x00, 0xaa)) {
		t.Fatalf("written % x", w)
	}

	// An answer that does not carry the ping byte back is not a ping answer.
	f := &Fake{Answer: func(req []byte) [][]byte {
		return [][]byte{long(0x11, 0x01, 0x00, 0x1a, 0x04, 0x02, 0x00)}
	}}
	if _, _, err := New(f, 1).Ping(); err == nil {
		t.Fatal("a ping answer without aa accepted")
	}
}

func TestFeatureLookup(t *testing.T) {
	m := NewFakeMouse()
	d := m.Device()
	tr := m.Transports()[0]
	ix, err := d.Feature(FeatureOnboardProfiles)
	if err != nil || ix != 8 {
		t.Fatalf("Feature(8100) = %d, %v; want 8", ix, err)
	}
	if w := tr.Written(); len(w) != 1 || !bytes.Equal(w[0], long(0x11, 0x01, 0x00, 0x0a, 0x81, 0x00)) {
		t.Fatalf("written % x", w)
	}
	if ix, err := d.Feature(FeatureOnboardProfiles); err != nil || ix != 8 {
		t.Fatalf("second Feature(8100) = %d, %v", ix, err)
	}
	if n := len(tr.Written()); n != 1 {
		t.Fatalf("%d reports written, the second lookup was not cached", n)
	}
	for i := range 2 {
		if _, err := d.Feature(0x1234); !errors.Is(err, ErrNoFeature) {
			t.Fatalf("lookup %d of 1234: %v, want ErrNoFeature", i, err)
		}
	}
	if n := len(tr.Written()); n != 2 {
		t.Fatalf("%d reports written, want 2: a missing feature is cached too", n)
	}
}

func TestFeatures(t *testing.T) {
	d := NewFakeMouse().Device()
	fs, err := d.Features()
	if err != nil {
		t.Fatal(err)
	}
	if len(fs) != 28 {
		t.Fatalf("%d features, want 28", len(fs))
	}
	for _, want := range []FeatureInfo{{Index: 1, ID: 0x0001}, {Index: 8, ID: 0x8100}, {Index: 25, ID: 0x1e00}} {
		got := fs[want.Index-1]
		if got.Index != want.Index || got.ID != want.ID {
			t.Errorf("feature %d = %+v, want id %04x", want.Index, got, want.ID)
		}
	}
}

func TestName(t *testing.T) {
	m := NewFakeMouse()
	d := m.Device()
	name, err := d.Name()
	if err != nil {
		t.Fatal(err)
	}
	if name != "G703 LIGHTSPEED Wireless Gaming Mouse w/ HERO" {
		t.Fatalf("name %q", name)
	}
	var calls []string
	for _, r := range m.Requests() {
		if r.Feature != FeatureName {
			continue
		}
		calls = append(calls, fmt.Sprintf("%d:%d", r.Function, r.Params[0]))
	}
	if got := fmt.Sprint(calls); got != "[0:0 1:0 1:16 1:32]" {
		t.Fatalf("name requests %s, want function 0, then function 1 at 0, 16 and 32", got)
	}
}
