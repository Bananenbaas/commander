// SPDX-License-Identifier: GPL-2.0-or-later

package module

import (
	"reflect"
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
	windows := []string{"Windows Dynamic Lighting is controlling the Comet.", "Turn off Dynamic Lighting in Windows Settings to use the Comet in Commander."}
	stays := &Help{Name: "About Acme Studio", Text: "Acme Studio keeps running after you close its window. To close it completely, right-click its icon in the system tray and select Exit."}
	lighting := &Help{Name: "About Dynamic Lighting", Text: `In Windows Settings, open Personalization, then Dynamic Lighting, and turn off "Use Dynamic Lighting on my devices".`}
	for _, c := range []struct {
		n    DeviceName
		h    Holder
		want []string
		help *Help
	}{
		{comet, Holder{Program: "Acme Studio"}, []string{"Acme Studio is controlling the Comet.", "Close Acme Studio to use the Comet in Commander."}, nil},
		{mine, Holder{Program: "Acme Studio", Stays: true}, []string{"Acme Studio is controlling my mouse.", "Close Acme Studio to use my mouse in Commander."}, stays},
		{comet, WindowsLighting, windows, lighting},
	} {
		if got := HeldLines(c.n, c.h); !slices.Equal(got, c.want) {
			t.Errorf("%s, %s: %q, want %q", c.n.Name, c.h.Program, got, c.want)
		}
		if got := HeldHelp(c.h); !reflect.DeepEqual(got, c.help) {
			t.Errorf("the help for %s: %+v, want %+v", c.h.Program, got, c.help)
		}
	}
}
