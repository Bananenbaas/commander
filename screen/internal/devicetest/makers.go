// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import (
	"strings"

	"github.com/Bananenbaas/commander/screen/internal/gigabyte"
	"github.com/Bananenbaas/commander/screen/internal/procs"
)

var (
	asusPrograms = []Program{
		{Name: "Armoury Crate", Prefixes: []string{"armourycrate", "armourysocketserver"}},
		{Name: "ASUS Aura", Exact: []string{"lightingservice", "auraservice", "aura"}},
	}
	msiPrograms = []Program{
		{Name: "MSI Center", Exact: []string{"msi.center", "msicenter", "msi.centralserver", "msi_central_service"}},
		{Name: "Mystic Light", Exact: []string{"mystic_light", "mysticlight", "ledkeeper2"}},
		{Name: "Dragon Center", Exact: []string{"dragoncenter", "dragoncenter_service"}},
	}
	asrockPrograms = []Program{{Name: "ASRock Polychrome", Prefixes: []string{"asrpolychrome", "asrrgbled"}}}
	deckPrograms   = []Program{{Name: textDeckSoftware, Exact: files(procs.StreamDeck)}}
)

var makerPrograms = map[uint16][]Program{
	0x046d: {
		{Name: textGHUB, Exact: files(procs.GHub)},
		{Name: "Logitech Gaming Software", Exact: []string{"lcore"}},
	},
	0x1038:          {{Name: "SteelSeries GG", Prefixes: []string{"steelseriesgg", "steelseriesengine"}}},
	0x10f5:          {{Name: "Swarm II", Exact: files(procs.Swarm)}},
	0x3282:          {{Name: "Base Camp", Exact: files(procs.BaseCamp)}},
	0x0fd9:          deckPrograms,
	0x0cf2:          lianLiPrograms,
	0x26ce:          asrockPrograms,
	0x0b05:          asusPrograms,
	0x1462:          msiPrograms,
	0x0db0:          msiPrograms,
	gigabyte.Vendor: {gigabyteFusion, gigabyteCenter},
	nzxtVendor:      nzxtPrograms,
	razerVendor:     razerPrograms,
}

var makerServices = map[uint16][]Program{
	0x046d:      {{Name: "Logitech LampArray Service", Prefixes: []string{"logi_lamparray_service"}}},
	razerVendor: razerServices,
}

func files(names []string) []string {
	var out []string
	for _, name := range names {
		out = append(out, strings.ToLower(strings.ReplaceAll(strings.TrimSuffix(name, ".exe"), " ", "")))
	}
	return out
}
