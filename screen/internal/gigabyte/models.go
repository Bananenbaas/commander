// SPDX-License-Identifier: GPL-2.0-or-later

package gigabyte

import (
	"slices"
	"strings"
)

type Model struct {
	Product string
	Maker   string
	Zones   []Zone
}

type Zone struct {
	ID    string
	Label string
	index byte
	strip bool
}

var models = []Model{
	{
		Product: "X570 AORUS MASTER",
		Maker:   "Gigabyte",
		Zones: []Zone{
			{ID: "d_led", Label: "Fans and strips (D_LED1, D_LED2)", index: 5, strip: true},
			{ID: "io_cover", Label: "I/O cover", index: 6, strip: true},
			{ID: "pcie", Label: "PCIe lights", index: 3},
			{ID: "led_c", Label: "Fans and strips (LED_C1, LED_C2)", index: 4},
		},
	},
}

func Models() []Model {
	out := slices.Clone(models)
	for i := range out {
		out[i].Zones = slices.Clone(out[i].Zones)
	}
	return out
}

func ModelOf(product string) (Model, bool) {
	product = strings.TrimSpace(product)
	for _, m := range Models() {
		if m.Product == product {
			return m, true
		}
	}
	return Model{}, false
}

func (m Model) Name() string { return m.Maker + " " + m.Product }

func (m Model) Lead() string { return m.Name() + " · motherboard" }
