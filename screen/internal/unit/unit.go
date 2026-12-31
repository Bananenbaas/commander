// SPDX-License-Identifier: GPL-2.0-or-later

package unit

import (
	"context"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/battery"
	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/module"
)

type Link interface {
	Use(ctx context.Context, see func(Status)) error
	Apply(ctx context.Context, rev int64, looks []layout.UnitLight) error
	Release(wait time.Duration) bool
}

type Status struct {
	Connected, Held, ByWindows bool
	Refusal                    device.Refusal
	Rev                        int64
	Read                       Readings
}

type Readings struct {
	Firmware   string
	ReportRate int
	HasBattery bool
	Battery    battery.Level
}

func (s Status) Ready() bool {
	return s.Connected && !s.Held && s.Refusal.Kind == device.NotRefused
}

type Host struct {
	Add      func(module.Module) error
	Remember func(layout.Unit) error
	Logf     func(string, ...any)
}

type View struct {
	Unit       layout.Unit
	Status     Status
	Game, File string
}

func (v View) Holder() module.Holder {
	if v.Status.ByWindows {
		return module.WindowsLighting
	}
	return module.Holder{Program: v.Unit.Software, Stays: v.Unit.SoftwareStays}
}
