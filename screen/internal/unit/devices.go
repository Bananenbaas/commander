// SPDX-License-Identifier: GPL-2.0-or-later

package unit

import (
	"sync"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/layout"
)

type Devices struct {
	h Host

	mu   sync.Mutex
	list map[string]*Device
}

func New(h Host) *Devices {
	if h.Remember == nil {
		h.Remember = func(layout.Unit) error { return nil }
	}
	if h.Logf == nil {
		h.Logf = func(string, ...any) {}
	}
	return &Devices{h: h, list: map[string]*Device{}}
}

func (d *Devices) Remembered(list []layout.Unit) {
	for _, u := range list {
		u, _, err := layout.TakeUnit(u)
		if err != nil {
			d.h.Logf("a remembered device was left out: %v", err)
			continue
		}
		if dev, isNew := d.device(u); isNew {
			if err := d.add(dev); err != nil {
				d.h.Logf("%s: not added: %v", u.ID, err)
			}
		}
	}
}

func (d *Devices) Found(u layout.Unit, l Link) error {
	u, left, err := layout.TakeUnit(u)
	if err != nil {
		return err
	}
	for _, what := range left {
		d.h.Logf("%s: Commander doesn't know this yet: %s", u.ID, what)
	}
	if !u.Shown() {
		part, _ := u.Lighting()
		d.h.Logf("%s: Commander has no page yet for a %s with %d lighting zones and access %s", u.ID, u.Kind, len(part.Zones), u.Access)
	}
	dev, isNew := d.device(u)
	if dev == nil {
		return nil
	}
	dev.replace(u, l)
	if isNew {
		if err := d.add(dev); err != nil {
			return err
		}
	}
	if err := d.h.Remember(u); err != nil {
		d.h.Logf("%s: not remembered: %v", u.ID, err)
	}
	return nil
}

func (d *Devices) Gone(id string) {
	if dev := d.known(id); dev != nil {
		dev.gone()
	}
}

func (d *Devices) Lost(id string, why device.Refusal) {
	if dev := d.known(id); dev != nil {
		dev.isLost(why)
	}
}

func (d *Devices) known(id string) *Device {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.list[id]
}

func (d *Devices) device(u layout.Unit) (dev *Device, isNew bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if dev := d.list[u.ID]; dev != nil || !u.Shown() {
		return dev, false
	}
	dev = newDevice(u)
	d.list[u.ID] = dev
	return dev, true
}

func (d *Devices) add(dev *Device) error {
	err := d.h.Add(dev)
	if err != nil {
		d.mu.Lock()
		delete(d.list, string(dev.info.ID))
		d.mu.Unlock()
	}
	return err
}
