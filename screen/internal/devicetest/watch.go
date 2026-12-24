// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import (
	"errors"
	"fmt"
	"slices"
	"time"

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
	of     *Watch
	looked bool
	last   time.Time
	first  map[string][]byte
	open   []*watchedDevice
}

type watchedDevice struct {
	dev  Device
	path string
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
	w.open, w.looked = nil, false
}

func (r *runner) watchWait() time.Duration {
	if r.watching == nil || len(r.watching.of.Devices) == 0 {
		return 0
	}
	return max(r.watching.last.Add(watchEvery).Sub(r.sys.Now()), time.Millisecond)
}

func (r *runner) checkWatched() error {
	w := r.watching
	if w == nil || len(w.of.Devices) == 0 {
		return nil
	}
	if r.rep.err != nil {
		return r.rep.err
	}
	w.last = r.sys.Now()
	err := r.readWatched(w)
	var blocked *BlockedError
	if err == nil {
		return nil
	}
	if errors.As(err, &blocked) {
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
	r.lost[w.of] = true
	r.say("")
	r.both(text)
	r.note("Cause: %s", r.outside(err.Error()))
	return errTrouble
}

func (r *runner) readWatched(w *watching) error {
	if !w.looked {
		if err := r.openWatched(w); err != nil {
			return err
		}
	}
	for _, d := range w.open {
		answer, err := r.readOne(w, d)
		if err != nil {
			return fmt.Errorf("%s: %w", d.dev.Name, err)
		}
		if w.first[d.path] == nil {
			w.first[d.path] = answer
		}
		if err := w.of.Judge(w.first[d.path], answer); err != nil {
			return &alarm{err: fmt.Errorf("%s: %w", d.dev.Name, err)}
		}
	}
	return nil
}

func (r *runner) openWatched(w *watching) error {
	cs, err := r.sys.List()
	if err != nil {
		return err
	}
	if w.of.Unread != nil {
		for _, c := range cs {
			if w.of.Unread(c) {
				r.needed[w.of] = true
				return fmt.Errorf("%04x:%04x: %w, because the test doesn't know this cooler", c.Vendor, c.Product, errNoReading)
			}
		}
	}
	for _, d := range w.of.Devices {
		present, opened := false, false
		for _, c := range cs {
			if !d.is(c) {
				continue
			}
			present = true
			r.needed[w.of] = true
			g, err := newGate(d, c)
			if err != nil {
				continue
			}
			o := &watchedDevice{dev: d, path: c.Path, gate: g}
			err = g.open(r.sys.Open, hooks{
				guard: watchGuardFor(r.running, w.of.Programs),
				note:  func(e exchange) { r.watchedExchange(w, o, e) },
				sleep: r.sys.Sleep,
				now:   r.sys.Now,
			})
			if err != nil {
				return err
			}
			opened = true
			w.open = append(w.open, o)
			if w.first[c.Path] == nil {
				r.note("%s Watching the %s (%04x:%04x)", r.clock(), d.Name, d.Vendor, d.Product)
				for _, l := range collectionLines(c) {
					r.note("%s", l)
				}
			}
		}
		if present && !opened {
			return fmt.Errorf("%s: %w", d.Name, ErrNotListed)
		}
	}
	w.looked = true
	return nil
}

func (r *runner) watchedExchange(w *watching, d *watchedDevice, e exchange) {
	if r.sys.Dry || w.first[d.path] == nil {
		r.exchange(e)
		return
	}
	d.last = append(d.last, e)
}

func (r *runner) readOne(w *watching, d *watchedDevice) (answer []byte, err error) {
	rd := d.dev.Reads[0]
	d.last = nil
	for range watchTries {
		answer, err = d.gate.read(rd)
		if err == nil {
			err = rd.Check(answer)
		}
		var blocked *BlockedError
		if errors.As(err, &blocked) {
			return nil, err
		}
		if err == nil {
			for _, f := range rd.Facts(answer) {
				r.note("%s %s", r.clock(), f)
			}
			return answer, nil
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
			text = w.Urgent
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
