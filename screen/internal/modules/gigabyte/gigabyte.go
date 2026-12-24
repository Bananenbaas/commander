// SPDX-License-Identifier: GPL-2.0-or-later

package gigabyte

import (
	"context"
	"errors"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/folder"
	board "github.com/Bananenbaas/commander/screen/internal/gigabyte"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/module"
	"github.com/Bananenbaas/commander/screen/internal/panics"
	"github.com/Bananenbaas/commander/screen/internal/procs"
	"github.com/Bananenbaas/commander/screen/internal/store"
)

const ID = module.ID(folder.Motherboard)

type Module struct {
	Model   board.Model
	Open    func() (board.Device, error)
	Present func() (bool, error)
	Shown   func([]string) (map[string]bool, error)
}

func (m Module) Info() module.Info {
	return module.Info{
		ID:     ID,
		Name:   m.Model.Product,
		Lead:   m.Model.Lead(),
		Order:  40,
		Vendor: module.Vendor{Name: "RGB Fusion", Processes: procs.RGBFusion},
		Models: []module.Model{{VID: board.Vendor, PID: board.Product, Name: m.Model.Name(), Kind: "motherboard", Usage: board.Usage}},
	}
}

func (m Module) Identify(list []device.HIDCollection) []module.Model {
	if _, err := board.Find(list); err != nil {
		return nil
	}
	return m.Info().Models
}

func (m Module) Here(pc module.PC) (module.Module, bool) {
	model, ok := board.ModelOf(pc.Board)
	if !ok {
		return nil, false
	}
	m.Model = model
	return m, true
}

func (m Module) Start(ctx context.Context, h module.Host) (module.Instance, error) {
	if m.Model.Product == "" {
		return nil, errors.New("motherboard: no board given")
	}
	open, present := m.Open, m.Present
	if open == nil {
		open = board.Open
	}
	if present == nil {
		present = board.Present
	}
	logf := h.Logf
	if logf == nil {
		logf = func(string, ...any) {}
	}
	report := h.Report
	if report == nil {
		report = func(any) {}
	}
	ctx, cancel := context.WithCancel(ctx)
	i := &instance{model: m.Model, cancel: cancel, done: make(chan struct{}), logf: logf, report: report}
	i.owner = board.NewOwner(board.Deps{
		Open:    open,
		Present: present,
		Load:    loader(h.Dir, m.Model, logf),
		Running: h.Running,
		Shown:   m.Shown,
		Status:  func(s board.Status) { report(s) },
		Logf:    logf,
	})
	go func() {
		defer panics.Log()
		defer close(i.done)
		if err := i.owner.Run(ctx); err != nil {
			logf("motherboard: %v", err)
		}
	}()
	return i, nil
}

func loader(dir string, m board.Model, logf func(string, ...any)) func() ([]board.ZoneLook, error) {
	told := map[string]bool{}
	return func() ([]board.ZoneLook, error) {
		f, err := store.MotherboardSettings(dir)
		if err != nil {
			return nil, err
		}
		looks, unknown, err := looksOf(m, f.Zones(m.Product))
		for _, id := range unknown {
			if !told[id] {
				told[id] = true
				logf("motherboard: %s has part %q, which Commander doesn't know; it stays in the file and isn't sent", layout.MotherboardSettingsFile, id)
			}
		}
		return looks, err
	}
}

func looksOf(m board.Model, zones []layout.BoardZone) (looks []board.ZoneLook, unknown []string, err error) {
	saved := map[string]layout.BoardZone{}
	for _, z := range zones {
		saved[z.ID] = z
	}
	for _, zone := range m.Zones {
		z, ok := saved[zone.ID]
		if !ok {
			continue
		}
		delete(saved, zone.ID)
		rgb, err := z.RGB()
		if err != nil {
			return nil, nil, err
		}
		looks = append(looks, board.ZoneLook{Zone: zone, Look: board.Look{
			Effect:     board.Effect(z.Effect),
			Color:      board.Color{R: rgb[0], G: rgb[1], B: rgb[2]},
			Brightness: z.Brightness,
			Speed:      z.Speed,
		}})
	}
	for _, z := range zones {
		if _, ok := saved[z.ID]; ok {
			unknown = append(unknown, z.ID)
		}
	}
	return looks, unknown, nil
}

type instance struct {
	owner  *board.Owner
	model  board.Model
	cancel context.CancelFunc
	done   chan struct{}
	logf   func(string, ...any)
	report func(any)
}

func (i *instance) Lighting() (*board.Owner, board.Model) { return i.owner, i.model }

func (i *instance) Reload() { i.owner.Reload() }

func (i *instance) DevicesChanged() { i.owner.DevicesChanged() }

func (i *instance) Resumed() { i.owner.Resumed() }

func (i *instance) Stop(wait time.Duration) bool {
	i.cancel()
	t := time.NewTimer(wait)
	defer t.Stop()
	select {
	case <-i.done:
	case <-t.C:
		i.logf("motherboard: the loop did not stop within %v", wait)
		return false
	}
	i.report(board.Status{})
	return true
}
