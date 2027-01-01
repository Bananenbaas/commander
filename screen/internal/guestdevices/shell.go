// SPDX-License-Identifier: GPL-2.0-or-later

package guestdevices

import (
	"time"

	"github.com/Bananenbaas/commander/screen/internal/guest"
	"github.com/Bananenbaas/commander/screen/internal/module"
	"github.com/Bananenbaas/commander/screen/internal/panics"
)

const endWait = 10 * time.Second

func (d *Devices) add(what happened) { d.addNow(func() happened { return what }) }

func (d *Devices) addNow(what func() happened) {
	if d.p == nil {
		return
	}
	d.mu.Lock()
	d.waits = append(d.waits, what())
	d.mu.Unlock()
	select {
	case d.rings <- struct{}{}:
	default:
	}
}

func (d *Devices) taken() []happened {
	d.mu.Lock()
	defer d.mu.Unlock()
	waits := d.waits
	d.waits = nil
	return waits
}

func (d *Devices) bars(on bool) {
	d.gate.Lock()
	defer d.gate.Unlock()
	if !d.isOver() {
		d.barred = on
	}
}

func (d *Devices) ends() {
	d.gate.Lock()
	defer d.gate.Unlock()
	if !d.isOver() {
		d.barred = true
		close(d.over)
	}
}

func (d *Devices) isOver() bool {
	select {
	case <-d.over:
		return true
	default:
		return false
	}
}

func (d *Devices) live() {
	defer func() { d.noTick() }()
	d.begins()
	for {
		select {
		case <-d.over:
			return
		case <-d.rings:
			for _, what := range d.taken() {
				if d.isOver() {
					return
				}
				d.takes(what)
			}
		case <-d.timer:
			d.takes(tick{})
		}
	}
}

func (d *Devices) begins() {
	units, errs := d.o.Units()
	for _, err := range errs {
		d.o.Logf("devices: a remembered device was left out: %v", err)
	}
	d.units.Remembered(units)
	b := begun{}
	for _, u := range units {
		b.units = append(b.units, known{u.ID, d.o.Registry.On(module.ID(u.ID))})
		d.knows(u.ID)
	}
	d.takes(b)
}

func (d *Devices) knows(id string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.ids[id] = true
}

func (d *Devices) takes(what happened) {
	deeds := d.c.step(time.Now(), what)
	d.needs.Store(d.c.reason != "")
	for _, deed := range deeds {
		d.does(deed)
	}
	if _, ok := what.(plugged); ok && !d.isSeen {
		d.isSeen = true
		close(d.looked)
	}
}

func (d *Devices) does(what deed) {
	switch w := what.(type) {
	case wakeAt:
		d.wakes(w.at)
	case look:
		panics.Go(func() {
			list, err := d.o.Plugged(vendors())
			d.add(plugged{list, err})
		})
	case start:
		d.starts(d.p.Start)
	case again:
		d.starts(func() { d.p.Start(); d.p.Again() })
	case skip:
		d.p.Skip(w.numbers)
	case list:
		d.p.DevicesChanged()
	case end:
		panics.Go(func() { d.add(stopEnded{d.p.Stop(guest.WhyQuit, endWait)}) })
	case put:
		l := &link{p: d.p, at: w.at, name: w.unit.Name, logf: d.o.Logf}
		if err := d.units.Found(w.unit, l); err != nil {
			d.o.Logf("devices: %s: not added: %v", w.unit.ID, err)
		}
		d.knows(w.unit.ID)
		d.Switched()
	case take:
		d.units.Gone(w.id)
	case lose:
		d.units.Lost(w.id, w.why)
	case tell:
		d.missing.Store(&w.missing)
		d.o.Changed()
	case fileDone:
		d.mu.Lock()
		files := d.files
		d.files = nil
		d.mu.Unlock()
		for _, there := range files {
			close(there)
		}
	case note:
		d.o.Logf("%s", w.text)
	}
}

func (d *Devices) starts(start func()) {
	d.gate.Lock()
	defer d.gate.Unlock()
	if !d.barred {
		start()
	}
}

func (d *Devices) wakes(at time.Time) {
	d.noTick()
	d.timer, d.noTick = nil, func() {}
	if at.IsZero() {
		return
	}
	t := time.NewTimer(time.Until(at))
	d.timer, d.noTick = t.C, func() { t.Stop() }
}
