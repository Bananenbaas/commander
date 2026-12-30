// SPDX-License-Identifier: GPL-2.0-or-later

package module

import (
	"slices"
	"strings"
	"sync/atomic"
	"testing"
)

type hidingModule struct {
	*fakeModule
	hidden atomic.Bool
}

func (h *hidingModule) Hidden() bool { return h.hidden.Load() }

func TestHiddenModulesAreLeftOut(t *testing.T) {
	var saved Settings
	b := &hidingModule{fakeModule: mod("b", 20)}
	r, err := NewRegistry([]Module{mod("a", 10), b, mod("c", 30)}, Settings{}, func(s Settings) error { saved = s; return nil })
	if err != nil {
		t.Fatal(err)
	}
	if got := listed(r); got != "a b c" {
		t.Errorf("listed %q", got)
	}
	b.hidden.Store(true)
	if got := listed(r); got != "a c" || !r.Known("b") {
		t.Errorf("listed %q while b hides, known %v", got, r.Known("b"))
	}
	if err := r.Reorder([]string{"c", "a"}); err != nil {
		t.Fatal(err)
	}
	b.hidden.Store(false)
	if got := listed(r); got != "c b a" || strings.Join(saved.Order, " ") != "c b a" {
		t.Errorf("listed %q, saved %v: b lost its place", got, saved.Order)
	}
}

func TestTheDevicesThatAreOff(t *testing.T) {
	var none *Registry
	if got := none.Off(); got != nil {
		t.Errorf("without a registry: %v", got)
	}
	r, err := NewRegistry([]Module{mod("a", 10), mod("b", 20)}, Settings{Off: []string{"b", "gone"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := r.Off()
	if !slices.Equal(got, []string{"b", "gone"}) {
		t.Fatalf("off: %v", got)
	}
	got[0] = "a"
	if r.On("b") || !r.On("a") {
		t.Error("the list is not a copy")
	}
}

func TestHeldLines(t *testing.T) {
	comet, mine := DeviceName{Name: "Comet"}, DeviceName{Name: "my mouse", Given: true}
	for _, c := range []struct {
		n        DeviceName
		program  string
		canClose bool
		want     []string
	}{
		{comet, "Acme Studio", true, []string{"Acme Studio is controlling the Comet.", "Close Acme Studio to use the Comet in Commander."}},
		{mine, "Acme Studio", true, []string{"Acme Studio is controlling my mouse.", "Close Acme Studio to use my mouse in Commander."}},
		{comet, "Windows Dynamic Lighting", false, []string{"Windows Dynamic Lighting is controlling the Comet."}},
	} {
		if got := HeldLines(c.n, c.program, c.canClose); !slices.Equal(got, c.want) {
			t.Errorf("%s, %s: %q, want %q", c.n.Name, c.program, got, c.want)
		}
	}
}
