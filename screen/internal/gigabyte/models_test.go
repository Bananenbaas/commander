// SPDX-License-Identifier: GPL-2.0-or-later

package gigabyte

import (
	"math/bits"
	"slices"
	"testing"
)

func master(t *testing.T) Model {
	t.Helper()
	m, ok := ModelOf("X570 AORUS MASTER")
	if !ok {
		t.Fatal("the X570 AORUS MASTER isn't in the table")
	}
	return m
}

func TestTheX570Master(t *testing.T) {
	m := master(t)
	if m.Lead() != "Gigabyte X570 AORUS MASTER · motherboard" {
		t.Errorf("lead %q", m.Lead())
	}
	want := []Zone{
		{ID: "d_led", Label: "Fans and strips (D_LED1, D_LED2)", index: 5, strip: true},
		{ID: "io_cover", Label: "I/O cover", index: 6, strip: true},
		{ID: "pcie", Label: "PCIe lights", index: 3},
		{ID: "led_c", Label: "Fans and strips (LED_C1, LED_C2)", index: 4},
	}
	if !slices.Equal(m.Zones, want) {
		t.Errorf("zones\n got %+v\nwant %+v", m.Zones, want)
	}
}

func TestModelOf(t *testing.T) {
	for name, ok := range map[string]bool{
		"X570 AORUS MASTER":     true,
		"X570 AORUS MASTER ":    true,
		"X570S AORUS MASTER":    false,
		"X570 AORUS MASTER X":   false,
		"":                      false,
		"B550 AORUS MASTER":     false,
		"X570 AORUS ELITE WIFI": false,
	} {
		if _, got := ModelOf(name); got != ok {
			t.Errorf("%q: in the table %v, want %v", name, got, ok)
		}
	}
}

func TestTableStaysInsideTheAllowlist(t *testing.T) {
	products := map[string]bool{}
	for _, m := range Models() {
		if m.Product == "" || m.Maker == "" || products[m.Product] {
			t.Errorf("board %+v has no product or maker, or is there twice", m)
		}
		products[m.Product] = true
		ids := map[string]bool{}
		var used byte
		for _, z := range m.Zones {
			if z.ID == "" || z.Label == "" || ids[z.ID] {
				t.Errorf("%s: zone %+v has no id or label, or is there twice", m.Product, z)
			}
			ids[z.ID] = true
			used |= 1 << z.index
			for _, effect := range []byte{effectStatic, effectBreathing, effectCycle} {
				for speed := 1; speed <= MaxSpeed; speed++ {
					p := effectPacket(z, effect, Color{}, MaxBrightness, speed)
					if err := check(p[:]); err != nil {
						t.Errorf("%s, %s: %v", m.Product, z.ID, err)
					}
				}
			}
		}
		if len(m.Zones) == 0 || bits.OnesCount8(used) != len(m.Zones) || used&^zoneBits != 0 {
			t.Errorf("%s: %d zones on bits %02x, the allowlist has %02x", m.Product, len(m.Zones), used, zoneBits)
		}
	}
	if zoneBits != 0x78 {
		t.Errorf("the allowlist's zones changed to %02x", zoneBits)
	}
}

func TestModelsIsACopy(t *testing.T) {
	Models()[0].Zones[0].Label = "changed"
	m := master(t)
	m.Zones[1].Label = "changed"
	if m = master(t); m.Zones[0].Label == "changed" || m.Zones[1].Label == "changed" {
		t.Errorf("the table changed: %+v", m.Zones)
	}
}
