// SPDX-License-Identifier: GPL-2.0-or-later

package guestdevices

import (
	"slices"

	"github.com/Bananenbaas/commander/screen/internal/battery"
	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/guest"
	"github.com/Bananenbaas/commander/screen/internal/unit"
)

type hears struct {
	last      unit.Status
	onlyReads bool
}

func (h *hears) status(s guest.Status) unit.Status {
	switch s.State {
	case guest.StateOpening, guest.StatePaused:
	case guest.StateReady:
		h.onlyReads = has(s, guest.ReasonFirmware)
		h.last = unit.Status{}
		return unit.Status{Connected: true, Rev: int64(s.Rev), OnlyReads: h.onlyReads, Read: readings(s)}
	case guest.StateStopping, guest.StateStillStopping, guest.StateClosed:
		h.last = unit.Status{}
		return h.last
	default:
		h.last = trouble(s)
	}
	st := h.last
	st.OnlyReads = h.onlyReads
	return st
}

func trouble(s guest.Status) unit.Status {
	refused := func(kind device.RefusalKind) unit.Status {
		return unit.Status{Refusal: device.Refusal{Kind: kind}}
	}
	switch {
	case s.State == guest.StateHeld && has(s, guest.ReasonMakerSoftware):
		return unit.Status{Held: true}
	case s.State == guest.StateHeld && has(s, guest.ReasonWindowsLighting):
		return unit.Status{Held: true, ByWindows: true}
	case s.State == guest.StateSilent:
		return refused(device.Silent)
	case s.State == guest.StateRefused && has(s, guest.ReasonNotIdentified):
		return refused(device.Incomplete)
	case s.State == guest.StateRefused && len(s.Reasons) == 0:
		st := refused(device.Failed)
		st.TakesOther = true
		return st
	}
	return refused(device.Failed)
}

func has(s guest.Status, reason guest.ReasonName) bool {
	return slices.ContainsFunc(s.Reasons, func(r guest.Reason) bool { return r.Reason == reason })
}

func readings(s guest.Status) unit.Readings {
	var r unit.Readings
	if s.Firmware != nil {
		r.Firmware = *s.Firmware
	}
	for _, p := range s.Parts {
		switch p := p.(type) {
		case guest.BatteryNow:
			r.HasBattery, r.Battery = true, battery.Level{Percent: int(p.Percent), Charging: p.Charging}
		case guest.LightingNow:
			r.Lights = &unit.Lights{Zones: p.Zones}
		}
	}
	return r
}
