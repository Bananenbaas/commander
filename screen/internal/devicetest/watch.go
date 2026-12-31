// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/answer"
	"github.com/Bananenbaas/commander/screen/internal/device"
)

const (
	watchEvery = 5 * time.Second
	watchTries = 2
)

var (
	errTrouble   = errors.New("devicetest: a device that is watched is in trouble")
	errNoReading = errors.New("no reading")
)

type Watch struct {
	Programs []Program
	Devices  []Device
	Unread   func(device.HIDCollection) bool
	Judge    func(first, now []byte) error
	Silent   string
	Alarm    string
	Again    string
	Urgent   string
	IfUsed   string
	NotYet   string
	Later    string
}

type watching struct {
	of    *Watch
	last  time.Time
	first map[string][]byte
	open  []*watchedDevice
}

type watchedDevice struct {
	dev  Device
	c    device.HIDCollection
	gate *gate
	last []exchange
}

type alarm struct{ err error }

func (a *alarm) Error() string { return a.err.Error() }
func (a *alarm) Unwrap() error { return a.err }

func watched(devs []Device) []Device {
	var seen []*Watch
	var out []Device
	for _, d := range devs {
		if d.Watch != nil && !slices.Contains(seen, d.Watch) {
			seen = append(seen, d.Watch)
			out = append(out, d.Watch.Devices...)
		}
	}
	return out
}

func (r *runner) watch(w *Watch) {
	if r.watching != nil && r.watching.of == w {
		return
	}
	r.unwatch()
	if w != nil {
		r.watching = &watching{of: w, first: map[string][]byte{}}
		r.owed = w
		r.still = slices.DeleteFunc(r.still, func(s *Watch) bool { return s == w })
	}
}

func (r *runner) unwatch() {
	if r.watching != nil {
		r.release(r.watching)
		r.watching = nil
	}
}

func (r *runner) release(w *watching) {
	for _, d := range w.open {
		if err := d.gate.close(); err != nil {
			r.note("The %s couldn't be closed: %s", d.dev.Name, r.outside(err.Error()))
		}
	}
	w.open = nil
}

func (r *runner) watchWait() time.Duration {
	if r.watching == nil || len(r.watching.of.Devices) == 0 {
		return 0
	}
	return max(r.watching.last.Add(watchEvery).Sub(r.sys.Now()), time.Millisecond)
}

func (r *runner) watchGuard(w *Watch) error {
	if w == nil || len(w.Devices) == 0 {
		return nil
	}
	if r.watching == nil || r.watching.of != w {
		return errTrouble
	}
	return r.checkWatched(false)
}

func (r *runner) checkWatched(now bool) error {
	w := r.watching
	if w == nil || len(w.of.Devices) == 0 {
		return nil
	}
	if r.rep.err != nil {
		return r.rep.err
	}
	if err := r.readWatched(w, now); err != nil {
		return r.notWatched(w, err)
	}
	return r.rep.err
}

func (r *runner) readLately(w *Watch) bool {
	return w == nil || len(w.Devices) == 0 || r.sys.Now().Sub(r.watching.last) < watchEvery
}

func (r *runner) notWatched(w *watching, err error) error {
	var blocked *BlockedError
	if errors.As(err, &blocked) {
		w.last = r.sys.Now()
		r.release(w)
		return err
	}
	for _, d := range w.open {
		for _, e := range d.last {
			r.exchange(e)
		}
	}
	text := w.of.Silent
	var a *alarm
	if errors.As(err, &a) {
		text = w.of.Alarm
	}
	r.unwatch()
	r.lost[w.of], r.needed[w.of] = true, true
	r.say("")
	r.both(text)
	r.note("Cause: %s", r.outside(err.Error()))
	return errTrouble
}

func (r *runner) readWatched(w *watching, now bool) error {
	for left := watchTries; ; left-- {
		opened, err := r.openWatched(w)
		if err != nil {
			return err
		}
		if !now && !opened && r.sys.Now().Sub(w.last) < watchEvery {
			return nil
		}
		if left == 0 {
			return errNoReading
		}
		now = false
		w.last = r.sys.Now()
		if err := r.readAll(w); err != nil {
			return err
		}
	}
}

func (r *runner) readAll(w *watching) error {
	for _, d := range w.open {
		answer, err := r.readOne(w, d)
		if err != nil {
			return fmt.Errorf("%s: %w", d.dev.Name, err)
		}
		if w.first[d.c.Path] == nil {
			w.first[d.c.Path] = answer
		}
		if err := w.of.Judge(w.first[d.c.Path], answer); err != nil {
			return &alarm{err: fmt.Errorf("%s: %w", d.dev.Name, err)}
		}
	}
	return nil
}

func (r *runner) see(w *Watch, cs []device.HIDCollection) {
	if r.seen[w] == nil {
		r.seen[w] = map[string]string{}
	}
	for _, c := range cs {
		for _, d := range w.Devices {
			if d.is(c) {
				r.seen[w][c.Path] = d.Name
			}
		}
		if w.Unread != nil && w.Unread(c) {
			r.seen[w][c.Path] = fmt.Sprintf("%04x:%04x", c.Vendor, c.Product)
		}
	}
}

func (r *runner) openWatched(w *watching) (opened bool, err error) {
	cs, err := r.sys.List()
	if err != nil {
		return false, err
	}
	r.see(w.of, cs)
	if w.of.Unread != nil {
		for _, c := range cs {
			if w.of.Unread(c) {
				r.needed[w.of] = true
				return false, fmt.Errorf("%04x:%04x: %w, because the test doesn't know this cooler", c.Vendor, c.Product, errNoReading)
			}
		}
	}
	for path, name := range r.seen[w.of] {
		if slices.ContainsFunc(cs, func(c device.HIDCollection) bool { return c.Path == path }) {
			continue
		}
		if err := watchGuardFor(r.running, w.of.Programs)(); err != nil {
			return false, err
		}
		return false, fmt.Errorf("%s: %w", name, errGone)
	}
	for _, d := range w.of.Devices {
		for _, c := range cs {
			if !d.is(c) {
				continue
			}
			r.needed[w.of] = true
			if slices.ContainsFunc(w.open, func(o *watchedDevice) bool { return o.c.Path == c.Path }) {
				continue
			}
			g, err := newGate(d, c)
			if err != nil {
				continue
			}
			o := &watchedDevice{dev: d, c: c, gate: g}
			err = g.open(r.sys.Open, hooks{
				guard: watchGuardFor(r.running, w.of.Programs),
				note:  func(e exchange) { r.watchedExchange(w, o, e) },
				sleep: r.sys.Sleep,
				now:   r.sys.Now,
			})
			if err != nil {
				return false, err
			}
			opened = true
			w.open = append(w.open, o)
			if w.first[c.Path] == nil {
				r.note("%s Watching the %s (%04x:%04x)", r.clock(), d.Name, d.Vendor, d.Product)
				if !r.listed[c.Path] {
					for _, l := range collectionLines(c) {
						r.note("%s", l)
					}
				}
			}
		}
		for _, c := range cs {
			if d.is(c) && !slices.ContainsFunc(w.open, func(o *watchedDevice) bool { return sameDevice(o.c, c) }) {
				return false, fmt.Errorf("%s: %w", d.Name, ErrNotListed)
			}
		}
	}
	return opened, nil
}

func (r *runner) watchedExchange(w *watching, d *watchedDevice, e exchange) {
	if r.sys.Dry || w.first[d.c.Path] == nil {
		r.exchange(e)
		return
	}
	d.last = append(d.last, e)
}

func (r *runner) readOne(w *watching, d *watchedDevice) (read []byte, err error) {
	rd := d.dev.Reads[0]
	d.last = nil
	for range watchTries {
		var a answer.Answer
		a, err = d.gate.read(rd)
		var blocked *BlockedError
		if errors.As(err, &blocked) {
			return nil, err
		}
		if err == nil {
			for _, f := range rd.facts(a) {
				r.note("%s %s", r.clock(), f)
			}
			return a.Bytes(), nil
		}
	}
	return nil, err
}

func (r *runner) runs(w *Watch) bool {
	names, err := r.running()
	return err == nil && len(programsIn(names, w.Programs)) > 0
}

func (r *runner) startAgain(w *Watch, wait bool) error {
	defer r.unwatch()
	r.owed = nil
	runs := r.runs(w)
	needed := r.needed[w] || r.sys.Dry
	text, last := w.IfUsed, false
	if needed {
		text = w.Again
	}
	if r.lost[w] {
		text = w.Urgent
	}
	for !runs {
		r.say("")
		r.both(text)
		if !wait {
			return nil
		}
		before := r.lost[w]
		if err := r.wait(textNext); err != nil {
			return err
		}
		runs = r.runs(w)
		switch {
		case before != r.lost[w]:
			text, needed = w.Urgent, true
		case !needed || r.sys.Dry || runs:
			return nil
		case last:
			r.still = append(r.still, w)
			return nil
		default:
			text, last = w.NotYet, true
		}
	}
	return nil
}
