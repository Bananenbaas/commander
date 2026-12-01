// SPDX-License-Identifier: GPL-2.0-or-later

package g703

import (
	"bytes"
	"slices"
	"testing"
)

// The DPI list and the report rate flags of the owner's mouse, measured on
// 2026-12-01 (0x2201 function 1 answered 00 00 64 e0 32 64 00 00, 0x8060
// function 0 answered 8b): the words after the sensor byte, up to the zero.
var (
	measuredDPIWords       = []uint16{0x0064, 0xe032, 0x6400}
	measuredRateFlags byte = 0x8b
)

func TestParseDPIListAsMeasured(t *testing.T) {
	c, err := ParseDPIList(measuredDPIWords)
	if err != nil {
		t.Fatal(err)
	}
	if c.Values != nil || c.Min != 100 || c.Max != 25600 || c.Step != 50 {
		t.Fatalf("choices %+v, want 100 to 25600 in steps of 50", c)
	}
	if !c.Known() {
		t.Fatal("the measured choices are not known")
	}
}

func TestParseDPIListForms(t *testing.T) {
	list, err := ParseDPIList([]uint16{400, 800, 1600})
	if err != nil || !slices.Equal(list.Values, []uint16{400, 800, 1600}) || list.Step != 0 {
		t.Fatalf("a plain list: %+v, %v", list, err)
	}
	r, err := ParseDPIList([]uint16{200, 0xe064, 8000})
	if err != nil || r.Min != 200 || r.Max != 8000 || r.Step != 100 || r.Values != nil {
		t.Fatalf("minimum, step, maximum: %+v, %v", r, err)
	}
	for name, words := range map[string][]uint16{
		"empty":                nil,
		"the step first":       {0xe032, 100},
		"the step last":        {100, 0xe032},
		"two steps":            {100, 0xe032, 200, 0xe032, 400},
		"a list and a range":   {50, 100, 0xe032, 400},
		"a maximum too small":  {400, 0xe032, 100},
		"a range of one value": {400, 0xe032, 400},
		"a zero in the list":   {400, 0, 800},
	} {
		if c, err := ParseDPIList(words); err == nil {
			t.Errorf("%s: %04x gave %+v", name, words, c)
		}
	}
}

func TestHas(t *testing.T) {
	r, err := ParseDPIList(measuredDPIWords)
	if err != nil {
		t.Fatal(err)
	}
	for v, want := range map[uint16]bool{
		100: true, 25600: true, 400: true, 450: true, 3200: true,
		0: false, 50: false, 425: false, 25650: false, 65535: false,
	} {
		if got := r.Has(v); got != want {
			t.Errorf("range: Has(%d) = %v", v, got)
		}
	}
	list := DPIChoices{Values: []uint16{400, 800}}
	for v, want := range map[uint16]bool{400: true, 800: true, 600: false, 0: false} {
		if got := list.Has(v); got != want {
			t.Errorf("list: Has(%d) = %v", v, got)
		}
	}
	var none DPIChoices
	if none.Has(400) || none.Has(0) || none.Known() {
		t.Error("choices not known offer a value")
	}
}

func TestRatesMillis(t *testing.T) {
	if got := RatesMillis(measuredRateFlags); !bytes.Equal(got, []byte{1, 2, 4, 8}) {
		t.Fatalf("8b gives %v, want 1, 2, 4 and 8 ms", got)
	}
	if got := RatesMillis(0xff); !bytes.Equal(got, []byte{1, 2, 3, 4, 5, 6, 7, 8}) {
		t.Fatalf("ff gives %v", got)
	}
	if got := RatesMillis(0x00); got != nil {
		t.Fatalf("00 gives %v, want nil", got)
	}
}

func TestSetPointer(t *testing.T) {
	// Remove the last step together with making it no longer the default.
	p := measured(t)
	if err := p.SetDefaultStep(3); err != nil {
		t.Fatal(err)
	}
	if err := p.SetPointer([DPISteps]uint16{400, 800, 1600}, 2); err != nil {
		t.Fatal(err)
	}
	if p.DPI() != [DPISteps]uint16{400, 800, 1600} || p.DefaultStep() != 2 {
		t.Fatalf("DPI %v, default %d", p.DPI(), p.DefaultStep())
	}

	// A refused change leaves the profile as it was.
	p = measured(t)
	before := p.Bytes()
	for name, c := range map[string]struct {
		steps [DPISteps]uint16
		def   int
	}{
		"an empty default": {[DPISteps]uint16{400, 800}, 2},
		"no step":          {[DPISteps]uint16{}, 0},
		"a gap":            {[DPISteps]uint16{400, 0, 800}, 0},
		"a default of -1":  {[DPISteps]uint16{400}, -1},
		"a default of 5":   {[DPISteps]uint16{400, 800, 1600, 3200, 6400}, 5},
	} {
		if err := p.SetPointer(c.steps, c.def); err == nil {
			t.Errorf("%s accepted", name)
		}
		if !bytes.Equal(p.Bytes(), before) {
			t.Fatalf("%s changed the profile", name)
		}
	}
}
