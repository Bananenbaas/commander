// SPDX-License-Identifier: GPL-2.0-or-later

package guestdevices

import (
	"fmt"
	"maps"
	"slices"

	"github.com/Bananenbaas/commander/screen/internal/guest"
	"github.com/Bananenbaas/commander/screen/internal/module"
)

type badness struct {
	bad      map[string]bool
	links    map[string]guest.Place
	skip     []string
	named    map[string]bool
	nameless int
}

func numberText(product uint16) string { return fmt.Sprintf("1532:%04x", product) }

func newBadness(pick func(...int) int) badness {
	b := badness{bad: map[string]bool{}, links: map[string]guest.Place{}, named: map[string]bool{}}
	for _, product := range []uint16{keyboard, twin, mouse, pad, headset} {
		b.bad["use "+numberText(product)] = pick(0, 0, 0, 0, 0, 1) == 1
		b.bad["list "+numberText(product)] = pick(0, 0, 0, 0, 0, 0, 0, 1) == 1
	}
	return b
}

func (w *world) somethingBreaksOrHeals() {
	names := slices.Sorted(maps.Keys(w.bad))
	name := names[w.r.IntN(len(names))]
	w.bad[name] = !w.bad[name] && w.chance(40)
}

func (w *world) used() (numbers []string) {
	for _, id := range slices.Sorted(maps.Keys(w.links)) {
		at := w.links[id]
		one, isThere := w.units[at.Unit]
		if isThere && w.on[id] && w.life == running && at.Run == w.run {
			numbers = append(numbers, numberText(one.product))
		}
	}
	return numbers
}

func (w *world) deviceGoes() bool {
	for _, usb := range w.used() {
		if w.bad["use "+usb] {
			w.falls(usb)
			return true
		}
	}
	return false
}

func (w *world) listEndsIt() bool {
	for _, product := range slices.Sorted(maps.Keys(w.plugged)) {
		if usb := numberText(product); w.bad["list "+usb] && !slices.Contains(w.skip, usb) {
			w.falls(usb)
			return true
		}
	}
	return false
}

func (w *world) somebodyEndsIt() {
	used := w.used()
	if len(used) == 0 || w.chance(70) {
		w.dies(guest.CauseEnded)
		return
	}
	w.falls(used[w.r.IntN(len(used))])
}

func (w *world) falls(usb string) {
	w.trace("%12s    %s ends the program", "", usb)
	if w.j.blame.isOut(usb) {
		w.finds("%s ended the program twice, and it is still used", usb)
	}
	w.named[usb] = true
	w.dies(guest.CauseEnded, blamed{usb})
}

func (w *world) startsAnew() { w.crashes, w.nameless, w.named = 0, 0, map[string]bool{} }

type judgedBlame struct {
	ends    map[string]int
	usbs    map[guest.Place]string
	skip    []string
	early   []found
	isAgain bool
}

func newJudgedBlame() judgedBlame {
	return judgedBlame{ends: map[string]int{}, usbs: map[guest.Place]string{}}
}

func (o *judgedBlame) isOut(usb string) bool { return o.ends[usb] >= 2 }

func (o *judgedBlame) isTriedAgain(usb string) {
	if o.isOut(usb) {
		delete(o.ends, usb)
	}
}

func (w *world) judgeBlameBefore(what happened) {
	j, o := &w.j, &w.j.blame
	if j.stopped {
		return
	}
	switch e := what.(type) {
	case blamed:
		if j.asked {
			o.ends[e.usb]++
			o.isAgain = o.isAgain || o.ends[e.usb] == 2
		}
	case plugged:
		now := map[string]bool{}
		for _, p := range e.list {
			now[numberText(p.Product)] = true
		}
		for usb := range maps.Clone(o.ends) {
			if e.err == nil && !now[usb] {
				o.isTriedAgain(usb)
			}
		}
	case switched:
		for id, on := range e.on {
			if was, isKnown := j.on[id]; isKnown && on && !was {
				for usb := range j.known[id] {
					o.isTriedAgain(usb)
				}
			}
		}
	case fileThere:
		for usb := range maps.Clone(o.ends) {
			o.isTriedAgain(usb)
		}
	case found:
		o.usbs[e.at] = e.f.USB
		if o.isOut(e.f.USB) && j.running {
			o.early = append(o.early, e)
		}
	case gone:
		o.early = slices.DeleteFunc(o.early, func(f found) bool { return f.at == e.at })
	case became:
		if e.now.Phase == module.Running {
			o.early = nil
		}
	}
	for _, e := range o.early {
		if !o.isOut(e.f.USB) && j.running {
			j.learns(e)
		}
	}
	o.early = slices.DeleteFunc(o.early, func(e found) bool { return !o.isOut(e.f.USB) })
}

func (w *world) judgeBlameAfter(what happened) {
	j, o := &w.j, &w.j.blame
	if j.stopped {
		return
	}
	skip := slices.DeleteFunc(slices.Sorted(maps.Keys(o.ends)), func(usb string) bool { return !o.isOut(usb) })
	if !slices.Equal(skip, o.skip) {
		w.finds("the program is told to skip %q, and %q ended it twice", o.skip, skip)
	}
	if e, isNow := what.(became); isNow && j.asked && e.now.Phase == module.Stopped {
		if o.isAgain && (w.isWanted() || !e.now.Off) {
			w.finds("a device is left out, and the others don't begin with a clean count")
		}
		o.isAgain = false
	}
	for id := range j.known {
		if _, isLinked := j.links[id]; j.running && !isLinked && !j.lost[id] && w.isLeftOut(id) {
			w.finds("%s is left out, and its page doesn't say so", id)
		}
	}
}

func (w *world) isLeftOut(id string) bool {
	for n := range w.j.numbers {
		if usb := numberText(n); w.j.known[id][usb] && w.j.blame.isOut(usb) {
			return true
		}
	}
	return false
}

func (w *world) judgeLost(id string) {
	isOut := false
	for usb := range w.j.known[id] {
		isOut = isOut || w.j.blame.isOut(usb)
	}
	if !w.j.off && !isOut {
		w.finds("%s is lost, and the program isn't off, and nothing named it twice", id)
	}
}

func (w *world) judgeBlameQuiet() {
	if w.life == off && w.why == guest.CauseEnded && w.nameless == 0 && len(w.named) < 4 && w.isWanted() && !w.j.paused {
		w.finds("everything is off, and only %v ended it", w.named)
	}
}
