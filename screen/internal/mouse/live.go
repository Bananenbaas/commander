// SPDX-License-Identifier: GPL-2.0-or-later

package mouse

import (
	"slices"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/g703"
	"github.com/Bananenbaas/commander/screen/internal/hidpp"
)

// LiveDelay is how long the live send waits after a select. Sent at once
// after a write and a select, the mouse still showed entries 0 and 1 on
// each other's lamps; sent 1.5 seconds later, on the right ones (measured
// on 2026-12-02, each way twice).
const LiveDelay = 1500 * time.Millisecond

// liveZones are the LED entries sent live after a select, by zone of the
// RGB effects: entry 0 to zone 0 (the scroll wheel), entry 1 to zone 1
// (the logo).
var liveZones = []struct {
	zone  byte
	entry int
}{{0, g703.EntryWheel}, {1, g703.EntryLogo}}

// sendLive sends the lighting in use of the profile sector data to the
// mouse's zones, as G HUB does (8071 function 1), after a select. Right
// after a select our G703 shows entries 0 and 1 on each other's lamps until
// it has rested and is touched again (measured on 2026-12-02); this puts
// them on the right lamps at once. The mouse keeps nothing of it. A zone
// whose mode is not off, one colour, colour cycle or breathing, or whose
// effect the mouse does not list, is not sent. Every failure is logged and
// nothing more: what was saved is in the mouse. A mouse that stops
// answering is not asked again.
func (o *Owner) sendLive(d *hidpp.Device, data []byte) {
	p, err := g703.Parse(data)
	if err != nil {
		o.logf("mouse: the lighting was not sent live: %v", err)
		return
	}
	o.sleep(LiveDelay)
	for _, z := range liveZones {
		l := p.LED(z.entry)
		if !l.Known() {
			o.logf("mouse: zone %d not sent live: entry %d has mode %02x", z.zone, z.entry, l.Mode)
			continue
		}
		ids, err := d.ZoneEffects(z.zone)
		if err != nil {
			o.logf("mouse: zone %d not sent live: its effects could not be read: %v", z.zone, err)
			if gone(err) {
				return
			}
			continue
		}
		// The ids of the effects are the modes of the LED entries.
		at := slices.Index(ids, uint16(l.Mode))
		if at < 0 {
			o.logf("mouse: zone %d not sent live: it does not list effect %04x", z.zone, l.Mode)
			continue
		}
		raw, err := l.Bytes()
		if err != nil {
			o.logf("mouse: zone %d not sent live: %v", z.zone, err)
			continue
		}
		var params [hidpp.ZoneEffectParams]byte
		copy(params[:], raw[1:])
		if l.Mode == g703.LEDFixed {
			// G HUB sends a one colour with 02 after R G B, as measured;
			// the profile entry has 00 there.
			params[3] = 0x02
		}
		if err := d.SetZoneEffect(z.zone, byte(at), params); err != nil {
			o.logf("mouse: zone %d could not be sent live: %v", z.zone, err)
			if gone(err) {
				return
			}
			continue
		}
		o.logf("mouse: entry %d sent live to zone %d", z.entry, z.zone)
	}
}
