// SPDX-License-Identifier: GPL-2.0-or-later

package kb7

import (
	"context"
	"sync"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/module"
	"github.com/Bananenbaas/commander/screen/internal/procs"
)

const ID module.ID = "kb7"

const Name = "KB7"

const Lead = "Turtle Beach Command Series · touchscreen, per-key lighting, volume mixer"

const Places = 5

type Module struct{}

func (Module) Info() module.Info {
	return module.Info{
		ID:     ID,
		Name:   Name,
		Lead:   Lead,
		Order:  10,
		Places: Places,
		Vendor: module.Vendor{Name: "Swarm II", Processes: procs.Swarm},
		Models: []module.Model{{VID: device.VendorID, PID: device.ProductID, Name: "Turtle Beach Command Series KB7", Kind: "keyboard"}},
	}
}

func (m Module) Identify(list []device.HIDCollection) []module.Model {
	return module.Match(m.Info().Models, list)
}

func (Module) Start(_ context.Context, h module.Host) (module.Instance, error) {
	if h.Keyboard != nil {
		h.Keyboard.SwitchOn()
	}
	return &instance{keyboard: h.Keyboard}, nil
}

type instance struct {
	keyboard module.Switcher
	ask      sync.Once
	off      <-chan struct{}
}

func (*instance) Reload() {}

func (i *instance) Stop(wait time.Duration) bool {
	if i.keyboard == nil {
		return true
	}
	i.ask.Do(func() { i.off = i.keyboard.SwitchOff() })
	t := time.NewTimer(wait)
	defer t.Stop()
	select {
	case <-i.off:
		return true
	case <-t.C:
		return false
	}
}
