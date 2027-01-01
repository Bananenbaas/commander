// SPDX-License-Identifier: GPL-2.0-or-later

package guestdevices

import (
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/guest"
	"github.com/Bananenbaas/commander/screen/internal/module"
)

const (
	changeWait  = 500 * time.Millisecond
	changeMost  = 5 * time.Second
	changeAgain = 3 * time.Second
	lookAgain   = time.Minute
	lookWait    = 10 * time.Second
	lookForgets = 10 * time.Minute
	listWait    = 5 * time.Second
	idleWait    = time.Minute
)

var errLate = fmt.Errorf("no answer within %v", lookWait)

type owned struct {
	on, isKnown bool
	numbers     []usb
}

type usb struct{ vendor, product uint16 }

var unlisted usb

type core struct {
	file  string
	now   time.Time
	deeds []deed
	wakes time.Time

	begun, paused, stopped bool

	asked, ending bool
	running, off  bool
	missing       string
	awaited       bool
	idleAt        time.Time
	reason        string

	devices map[string]*owned
	there   there

	endings   map[usb]int
	forgiven  map[usb]time.Time
	isLighter bool

	plugged   map[usb]bool
	cantLook  bool
	looking   bool
	lookNext  bool
	firstOf   time.Time
	lookAt    time.Time
	lookLater time.Time
	lookRetry time.Time
	lookLate  time.Time

	listing  bool
	listNext bool
	listAt   time.Time
	onList   []usb

	log rarely
}

func newCore(file string) *core {
	c := &core{file: file, devices: map[string]*owned{}, plugged: map[usb]bool{}, endings: map[usb]int{}, forgiven: map[usb]time.Time{}, log: rarely{}}
	c.there = newThere(c)
	return c
}

func (c *core) step(now time.Time, what happened) []deed {
	c.now, c.deeds = now, nil
	if _, isFile := what.(fileThere); c.stopped && isFile {
		c.do(fileDone{})
	}
	if !c.stopped {
		c.handle(what)
		c.settles()
	}
	if at := c.next(); !at.Equal(c.wakes) {
		c.wakes = at
		c.do(wakeAt{at})
	}
	return c.deeds
}

func (c *core) do(d deed) { c.deeds = append(c.deeds, d) }

func (c *core) note(format string, args ...any) {
	c.do(note{"devices: " + fmt.Sprintf(format, args...)})
}

func (c *core) next() time.Time {
	var first time.Time
	if c.stopped {
		return first
	}
	for _, at := range []time.Time{c.idleAt, c.lookAt, c.lookLater, c.lookRetry, c.lookLate, c.listAt} {
		if !at.IsZero() && (first.IsZero() || at.Before(first)) {
			first = at
		}
	}
	return first
}

func (c *core) isDue(at *time.Time) bool {
	if at.IsZero() || at.After(c.now) {
		return false
	}
	*at = time.Time{}
	return true
}

func (c *core) handle(what happened) {
	switch w := what.(type) {
	case begun:
		c.begins(w.units)
	case tick:
		c.ticks()
	case pluggedChanged:
		c.changes()
	case plugged:
		c.looked(w)
	case switched:
		c.switches(w.on)
	case became:
		c.becomes(w.now)
	case found:
		if c.running {
			c.finds(w)
		}
	case gone:
		c.there.gone(w.at)
	case listed:
		c.isListed(w)
	case blamed:
		c.blames(w.usb)
	case fileThere:
		c.awaited = true
		c.forgives(func(usb) bool { return true })
		c.misses("")
		c.triesAgain()
		if c.running {
			c.isAwaited()
		}
	case pauseAsked:
		c.paused = true
	case resumed:
		c.paused = false
	case stopAsked:
		c.stopped = true
	case stopEnded:
		c.hasEnded(w.ok)
	}
}

func (c *core) begins(units []known) {
	c.begun = true
	for _, u := range units {
		c.devices[u.id] = &owned{on: u.on, isKnown: true}
	}
	c.looks()
}

func (c *core) ticks() {
	if c.isDue(&c.lookLate) {
		c.sees(plugged{nil, errLate})
	}
	if c.isDue(&c.lookAt) {
		c.firstOf = time.Time{}
		c.looks()
	}
	if c.isDue(&c.lookLater) {
		c.looks()
	}
	if c.isDue(&c.lookRetry) {
		c.looks()
	}
	if c.isDue(&c.listAt) {
		c.lists()
	}
}

func (c *core) changes() {
	if c.firstOf.IsZero() {
		c.firstOf = c.now
	}
	c.lookAt = c.now.Add(changeWait)
	if most := c.firstOf.Add(changeMost); most.Before(c.lookAt) {
		c.lookAt = most
	}
	c.lookLater = c.now.Add(changeWait + changeAgain)
}

func (c *core) looks() {
	if c.looking {
		c.lookNext = true
		return
	}
	c.looking, c.lookLate = true, c.now.Add(lookWait)
	c.do(look{})
}

func (c *core) looked(w plugged) {
	c.looking, c.lookLate = false, time.Time{}
	c.sees(w)
	if c.lookNext {
		c.lookNext = false
		c.looks()
	}
}

func (c *core) sees(w plugged) {
	c.lookRetry = time.Time{}
	before := c.plugged
	if w.err != nil {
		c.lookRetry = c.now.Add(lookAgain)
		if !c.cantLook {
			c.note("what is plugged in can't be listed: %v", w.err)
		}
		c.plugged = maps.Clone(before)
		c.plugged[unlisted] = before[unlisted]
	} else {
		c.plugged = map[usb]bool{}
		for _, p := range w.list {
			n := usb{p.Vendor, p.Product}
			c.plugged[n] = before[n]
		}
	}
	if c.cantLook = w.err != nil; !c.cantLook {
		c.forgives(func(n usb) bool {
			_, was := before[n]
			_, isThere := c.plugged[n]
			if was && isThere || c.now.Sub(c.forgiven[n]) < lookForgets {
				return false
			}
			c.forgiven[n] = c.now
			return true
		})
	}
	for n := range c.plugged {
		if _, was := before[n]; !was {
			c.triesAgain()
			break
		}
	}
	if !c.running {
		c.takesUnplugged()
	}
	c.lists()
}

func (c *core) switches(on map[string]bool) {
	turnedOn := false
	for id, isOn := range on {
		d := c.devices[id]
		if d == nil {
			continue
		}
		if d.isKnown && isOn && !d.on {
			turnedOn = true
			c.forgives(func(n usb) bool {
				return slices.Contains(d.numbers, n) || len(d.numbers) == 0 && madeBy(id, device.Plugged{Vendor: n.vendor})
			})
		}
		d.on, d.isKnown = isOn, true
	}
	if turnedOn {
		c.triesAgain()
	}
}

func (c *core) triesAgain() {
	if c.off && c.asked && c.needs() != "" {
		c.off = false
		c.do(again{})
	}
}

func (c *core) becomes(n guest.Now) {
	if !c.asked {
		return
	}
	if c.isLighter && n.Phase == module.Stopped {
		if c.isLighter = false; !n.Off || c.needs() != "" {
			n.Off = false
			c.do(again{})
		}
	}
	wasRunning := c.running
	c.running, c.off = n.Phase == module.Running, n.Off
	switch {
	case c.running && !wasRunning:
		c.misses("")
		c.listAt = time.Time{}
		c.lists()
	case c.off && (n.Cause == guest.CauseMissing || n.Cause == guest.CauseChanged):
		if c.needs() != "" {
			c.misses(c.file)
		}
	case c.off:
		c.misses("")
		c.losesAll()
	}
	if !c.running {
		c.takesUnplugged()
	}
}

func (c *core) misses(name string) {
	if c.missing != name {
		c.missing = name
		c.do(tell{name})
	}
}

func (c *core) losesAll() {
	for _, id := range slices.Sorted(maps.Keys(c.devices)) {
		if c.isThere(id) {
			c.there.loses(id)
		}
	}
}

func (c *core) takesUnplugged() {
	for _, id := range slices.Sorted(maps.Keys(c.there.spots)) {
		if !c.isThere(id) {
			c.there.takes(id)
		}
	}
}

func (c *core) isThere(id string) bool {
	numbers := c.devices[id].numbers
	for n, wasListed := range c.plugged {
		canBe := !wasListed && madeBy(id, device.Plugged{Vendor: n.vendor, Product: n.product})
		if slices.Contains(numbers, n) || len(numbers) == 0 && canBe {
			return true
		}
	}
	return c.cantLook && c.there.spots[id] != nil
}

func (c *core) finds(w found) {
	id, ok := c.there.found(w)
	if !ok {
		return
	}
	if c.devices[id] == nil {
		c.devices[id] = &owned{}
	}
	if n, ok := usbOf(w.f.USB); ok && !slices.Contains(c.devices[id].numbers, n) {
		c.devices[id].numbers = append(c.devices[id].numbers, n)
	}
}

func (c *core) lists() {
	switch {
	case !c.running:
	case c.listing:
		c.listNext = true
	default:
		c.listing, c.onList = true, slices.Collect(maps.Keys(c.plugged))
		c.do(list{})
	}
}

func (c *core) isListed(w listed) {
	c.listing = false
	if w.err == nil {
		for _, n := range c.onList {
			if _, there := c.plugged[n]; there {
				c.plugged[n] = true
			}
		}
		c.there.listed(w.run)
		c.isAwaited()
	} else if c.running {
		c.listAt = c.now.Add(listWait)
	}
	if c.listNext {
		c.listNext = false
		c.lists()
	}
}

func (c *core) hasEnded(ok bool) {
	switch {
	case !c.ending:
	case !ok:
		c.do(end{})
	default:
		c.ending, c.off = false, false
		c.misses("")
	}
}

func (c *core) ends() {
	c.asked, c.ending, c.running, c.idleAt, c.listAt = false, true, false, time.Time{}, time.Time{}
	c.listNext, c.isLighter = false, false
	c.do(end{})
	c.there.takesAll()
}

func (c *core) needs() string {
	for _, id := range slices.Sorted(maps.Keys(c.devices)) {
		if d := c.devices[id]; (d.on || !d.isKnown) && c.canBeThere(id) {
			return id + " is on"
		}
	}
	for _, wasListed := range c.plugged {
		if !wasListed {
			return "something new is plugged in"
		}
	}
	return ""
}

func (c *core) canBeThere(id string) bool {
	for n := range c.plugged {
		if n == unlisted || madeBy(id, device.Plugged{Vendor: n.vendor, Product: n.product}) {
			return true
		}
	}
	return false
}

func (c *core) settles() {
	if !c.begun {
		return
	}
	c.reason = c.needs()
	if c.reason == "" {
		c.misses("")
	}
	wants := c.reason != "" && !c.paused
	switch {
	case c.asked && c.paused:
		c.ends()
	case wants && !c.asked && !c.ending:
		c.asked = true
		c.note("the program is needed: %s", c.reason)
		c.do(start{})
	case wants:
		c.idleAt = time.Time{}
	case c.asked && c.idleAt.IsZero():
		c.idleAt = c.now.Add(idleWait)
	case c.asked && !c.idleAt.After(c.now):
		c.note("the program isn't needed anymore")
		c.ends()
	}
	if !wants || c.off {
		c.isAwaited()
	}
	if c.running {
		c.losesLeftOut()
	}
}

func (c *core) isAwaited() {
	if c.awaited {
		c.awaited = false
		c.do(fileDone{})
	}
}
