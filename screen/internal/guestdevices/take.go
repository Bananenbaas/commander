// SPDX-License-Identifier: GPL-2.0-or-later

package guestdevices

import (
	"strconv"
	"strings"

	"github.com/Bananenbaas/commander/screen/internal/guest"
	"github.com/Bananenbaas/commander/screen/internal/layout"
)

func unitOf(f guest.Found) layout.Unit {
	u := layout.Unit{ID: f.Key, Maker: f.Maker, Name: f.Name, Kind: string(f.Kind), Access: string(f.Access)}
	if f.Software != nil {
		u.Software, u.SoftwareStays = f.Software.Name, f.Software.Stays
	}
	for _, p := range f.Parts {
		u.Parts = append(u.Parts, partOf(p))
	}
	return u
}

func usbOf(text string) (n usb, ok bool) {
	vendor, product, _ := strings.Cut(text, ":")
	v, noVendor := strconv.ParseUint(vendor, 16, 16)
	p, noProduct := strconv.ParseUint(product, 16, 16)
	return usb{uint16(v), uint16(p)}, noVendor == nil && noProduct == nil
}

func partOf(p guest.Part) layout.UnitPart {
	switch p := p.(type) {
	case guest.LightingPart:
		out := layout.UnitPart{Part: string(p.Part), V: int(p.V), Scope: string(p.Scope)}
		for _, z := range p.Zones {
			out.Zones = append(out.Zones, layout.UnitZone{ID: z.ID, Label: z.Label, Untried: z.Untried})
		}
		for _, e := range p.Effects {
			out.Effects = append(out.Effects, layout.UnitEffect{ID: string(e.ID), Colors: int(e.Colors), Brightness: e.Brightness})
		}
		return out
	case guest.ButtonsPart:
		return layout.UnitPart{Part: string(p.Part), V: int(p.V), Scope: string(p.Scope)}
	case guest.ScreenPart:
		return layout.UnitPart{Part: string(p.Part), V: int(p.V), Scope: string(p.Scope)}
	case guest.BatteryPart:
		return layout.UnitPart{Part: string(p.Part), V: int(p.V)}
	case guest.DPIPart:
		return layout.UnitPart{Part: string(p.Part), V: int(p.V), Scope: string(p.Scope)}
	case guest.SoftwarePart:
		return layout.UnitPart{Part: string(p.Part), V: int(p.V)}
	}
	return layout.UnitPart{}
}

func wantedOf(rev int64, looks []layout.UnitLight) guest.Wanted {
	lights := guest.LightingWanted{Part: guest.PartLighting, Zones: []guest.ZoneWanted{}}
	for _, l := range looks {
		z := guest.ZoneWanted{ID: l.ID, Effect: guest.EffectName(l.Effect)}
		for _, c := range l.Colors {
			z.Colors = append(z.Colors, guest.Color(strings.ToLower(c)))
		}
		if l.Brightness > 0 {
			bright := guest.Percent(l.Brightness)
			z.Brightness = &bright
		}
		lights.Zones = append(lights.Zones, z)
	}
	return guest.Wanted{Rev: guest.Count(rev), Parts: []guest.PartWanted{lights}}
}
