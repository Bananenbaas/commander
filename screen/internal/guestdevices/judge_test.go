// SPDX-License-Identifier: GPL-2.0-or-later

package guestdevices

import (
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/guest"
	"github.com/Bananenbaas/commander/screen/internal/module"
)

type judge struct {
	begun, paused, stopped bool
	asked                  bool
	endings                int
	looking, listing       int
	lookedAt               time.Time
	isLate                 bool
	off                    bool
	mayTryAgain            bool
	numbers                map[uint16]bool
	onList                 []uint16
	on                     map[string]bool
	wantedAt               time.Time
	places                 map[guest.Place]string
	run                    int
	links                  map[string]guest.Place
	missing                string
	wasMissing             bool
	waits                  bool
	running, cantLook      bool
	known                  map[string]map[string]bool
	lost                   map[string]bool
	blame                  judgedBlame
}

func newJudge() judge {
	return judge{
		numbers: map[uint16]bool{}, on: map[string]bool{}, places: map[guest.Place]string{}, links: map[string]guest.Place{},
		known: map[string]map[string]bool{}, lost: map[string]bool{}, blame: newJudgedBlame(),
	}
}

func (j *judge) mayBeThere(id string) bool {
	_, isLinked := j.links[id]
	if j.cantLook && (isLinked || j.lost[id]) {
		return true
	}
	for n, wasListed := range j.numbers {
		if j.known[id][fmt.Sprintf("1532:%04x", n)] || n != 0 && j.known[id] == nil && !wasListed {
			return true
		}
	}
	return false
}

func (j *judge) learns(e found) {
	if j.known[e.f.Key] == nil {
		j.known[e.f.Key] = map[string]bool{}
	}
	j.known[e.f.Key][e.f.USB] = true
}

func (w *world) judgeAway() {
	j := &w.j
	for id := range j.lost {
		if !j.running && !j.mayBeThere(id) {
			w.finds("%s is lost, and it isn't plugged in", id)
		}
	}
	for id := range j.links {
		if !j.running && !j.mayBeThere(id) {
			w.finds("%s keeps its last state, and it isn't plugged in", id)
		}
	}
	for id := range j.on {
		if j.asked && j.off && !j.wasMissing && !j.lost[id] && j.mayBeThere(id) {
			w.finds("%s is plugged in, the program is off, and nothing says so", id)
		}
	}
}

func (w *world) finds(format string, args ...any) { panic(wrong(fmt.Sprintf(format, args...))) }

func (w *world) judgeBefore(what happened) {
	j := &w.j
	if w.isWanted() {
		j.wantedAt = w.now
	}
	j.mayTryAgain = false
	w.judgeBlameBefore(what)
	switch e := what.(type) {
	case begun:
		j.begun = true
		for _, u := range e.units {
			j.on[u.id] = u.on
		}
	case tick:
		if j.looking > 0 && !j.isLate && w.now.Sub(j.lookedAt) >= lookWait {
			j.isLate = true
			j.sees(plugged{nil, errNo})
		}
	case plugged:
		j.looking--
		j.sees(e)
	case switched:
		for id, on := range e.on {
			was, isKnown := j.on[id]
			j.mayTryAgain = j.mayTryAgain || isKnown && on && !was
			j.on[id] = on
		}
	case became:
		j.off = e.now.Off
		j.running = j.asked && e.now.Phase == module.Running
		j.wasMissing = j.wasMissing && !j.off || j.off && (e.now.Cause == guest.CauseMissing || e.now.Cause == guest.CauseChanged)
	case found:
		if e.at.Run > j.run {
			j.run = e.at.Run
			clear(j.places)
		}
		j.places[e.at] = e.f.Key
		if j.running && !j.blame.isOut(e.f.USB) {
			j.learns(e)
		}
	case gone:
		delete(j.places, e.at)
	case listed:
		j.listing--
		for _, n := range j.onList {
			if _, there := j.numbers[n]; there && e.err == nil {
				j.numbers[n] = true
			}
		}
	case fileThere:
		j.mayTryAgain, j.waits = true, true
	case pauseAsked:
		j.paused = true
	case resumed:
		j.paused = false
	case stopAsked:
		j.stopped = true
	case stopEnded:
		j.endings--
	}
}

func (j *judge) sees(e plugged) {
	j.cantLook = e.err != nil
	now := map[uint16]bool{}
	if e.err != nil {
		now = maps.Clone(j.numbers)
		now[0] = j.numbers[0]
	}
	for _, p := range e.list {
		now[p.Product] = j.numbers[p.Product]
	}
	for n := range now {
		_, before := j.numbers[n]
		j.mayTryAgain = j.mayTryAgain || !before
	}
	j.numbers = now
}

func (w *world) judgeDeed(d deed) {
	j := &w.j
	switch d := d.(type) {
	case look:
		j.lookedAt, j.isLate = w.now, false
		if j.looking++; j.looking > 1 {
			w.finds("two looks at once")
		}
	case list:
		if j.listing++; j.listing > 1 {
			w.finds("two lists at once")
		}
		j.onList = slices.Collect(maps.Keys(j.numbers))
	case start:
		if j.asked || j.endings > 0 {
			w.finds("a start while the old one is there")
		}
		if !w.isWanted() {
			w.finds("a start for nothing")
		}
		w.judgeStart()
		j.asked, j.off = true, false
	case again:
		if !j.asked || !j.blame.isAgain && !(j.mayTryAgain && j.off) {
			w.finds("another try, and nothing from outside asked for it")
		}
		if !w.isWanted() && (j.off || !j.blame.isAgain) {
			w.finds("another try for nothing")
		}
		w.judgeStart()
		j.off, j.blame.isAgain = false, false
	case skip:
		j.blame.skip = d.numbers
	case end:
		if j.endings++; j.endings > 1 {
			w.finds("two ends at once")
		}
		if j.asked && !j.paused && w.now.Sub(j.wantedAt) < idleWait {
			w.finds("ended %v after it was needed", w.now.Sub(j.wantedAt))
		}
		j.asked, j.running, j.blame.isAgain = false, false, false
		clear(j.places)
	case put:
		w.judgePut(d)
	case take:
		if j.running && j.lost[d.id] && w.isLeftOut(d.id) {
			w.finds("%s is left out and plugged in, and its page forgets it", d.id)
		}
		delete(j.links, d.id)
		delete(j.lost, d.id)
	case lose:
		if !j.mayBeThere(d.id) {
			w.finds("%s is lost, and it isn't plugged in", d.id)
		}
		delete(j.links, d.id)
		j.lost[d.id] = true
		w.judgeLost(d.id)
	case tell:
		if d.missing == j.missing || d.missing != "" && !(j.off && j.wasMissing) {
			w.finds("the name of the file is told again, or without a reason: %q", d.missing)
		}
		j.missing = d.missing
	case fileDone:
		if !j.waits {
			w.finds("nobody waited for the file")
		}
		j.waits = false
	}
}

func (w *world) isWanted() bool {
	isOn := slices.Contains(slices.Collect(maps.Values(w.j.on)), true)
	for _, d := range w.asked {
		_, isKnown := w.j.on[d]
		isOn = isOn || !isKnown
	}
	return isOn && len(w.j.numbers) > 0 || slices.Contains(slices.Collect(maps.Values(w.j.numbers)), false)
}

func (w *world) judgeStart() {
	if w.j.paused || w.j.stopped || !w.j.begun {
		w.finds("a start during a pause or after a stop")
	}
}

func (w *world) judgePut(d put) {
	j := &w.j
	if j.places[d.at] != d.unit.ID {
		w.finds("%s is put at %+v, and there is %q", d.unit.ID, d.at, j.places[d.at])
	}
	if at, linked := j.links[d.unit.ID]; linked && j.places[at] != "" {
		w.finds("%s has two links, %+v and %+v", d.unit.ID, at, d.at)
	}
	if usb := j.blame.usbs[d.at]; j.blame.isOut(usb) {
		w.finds("%s is left out, and %s is put at it", usb, d.unit.ID)
	}
	delete(j.lost, d.unit.ID)
	j.links[d.unit.ID] = d.at
	w.asked = append(w.asked, d.unit.ID)
}

func (w *world) judgeAfter() {
	j := &w.j
	if j.stopped {
		return
	}
	if w.isWanted() && !j.asked && !j.paused && j.begun && j.endings == 0 {
		w.finds("it is needed, and it isn't started")
	}
	if unused := w.now.Sub(j.wantedAt); j.asked && !w.isWanted() && unused >= idleWait {
		w.finds("it still runs %v after it was needed", unused)
	}
	for id, at := range j.links {
		if at.Run == j.run && j.places[at] == "" {
			w.finds("%s is linked to %+v, and that is gone", id, at)
		}
	}
	w.judgeAway()
	if j.missing != "" && w.c.running {
		w.finds("the file is said to be missing, and it runs")
	}
	if j.missing != "" && !w.isWanted() {
		w.finds("the file is said to be missing, and nothing needs it")
	}
	if j.missing == "" && j.asked && j.off && j.wasMissing && w.isWanted() {
		w.finds("the file is missing and needed, and nothing says so")
	}
}

func (w *world) judgeQuiet() {
	j := &w.j
	if j.stopped {
		if !w.wake.IsZero() {
			w.finds("a timer after the stop")
		}
		return
	}
	if j.cantLook {
		w.finds("the last look failed, and nobody looks again")
	}
	needed := !j.paused && slices.Contains(slices.Collect(maps.Values(w.on)), true) && len(w.plugged) > 0
	if j.waits || j.looking+j.listing+j.endings > 0 {
		w.finds("somebody still waits: file %v, %d looks, %d lists, %d ends", j.waits, j.looking, j.listing, j.endings)
	}
	switch {
	case !needed && w.life != idle && !(w.life == off && w.isWanted() && !j.paused):
		w.finds("nothing needs the program, and it is %d", w.life)
	case needed && w.life != running && w.life != off:
		w.finds("the program is needed, and it is %d", w.life)
	}
	if isMissing := w.life == off && w.why == guest.CauseMissing; isMissing != (j.missing != "") {
		w.finds("the last try said %q, the program is %d, and the page says %q", w.why, w.life, j.missing)
	}
	w.judgeLinks()
	w.judgeBlameQuiet()
}

func (w *world) judgeLinks() {
	j := &w.j
	want := map[string]bool{}
	if w.life == running {
		for n := range w.plugged {
			if f, isKnown := models[n]; isKnown && !j.blame.isOut(numberText(n)) {
				want[f.Key] = true
			}
		}
	}
	if w.life == running || w.life == idle {
		for id, at := range j.links {
			one, there := w.units[at.Unit]
			if !there || at.Run != w.run || models[one.product].Key != id {
				w.finds("%s is linked to %+v of program %d, and there is %+v", id, at, w.run, one)
			}
		}
		if !maps.EqualFunc(want, j.links, func(bool, guest.Place) bool { return true }) {
			w.finds("linked %v, plugged in %v", j.links, want)
		}
	}
}
