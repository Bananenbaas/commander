// SPDX-License-Identifier: GPL-2.0-or-later

package guestdevices

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

const endsMost = 2

func (n usb) String() string { return fmt.Sprintf("%04x:%04x", n.vendor, n.product) }

func (c *core) isOut(n usb) bool { return c.endings[n] >= endsMost }

func (c *core) isLeftOut(id string) bool {
	return c.isThere(id) && slices.ContainsFunc(c.devices[id].numbers, c.isOut)
}

func (c *core) blames(text string) {
	n, ok := usbOf(text)
	if !ok || !c.asked {
		return
	}
	if c.endings[n]++; c.endings[n] != endsMost {
		return
	}
	c.isLighter = true
	names := []string{text}
	for _, id := range slices.Sorted(maps.Keys(c.devices)) {
		if slices.Contains(c.devices[id].numbers, n) {
			names = append(names, id)
		}
	}
	c.note("%s is left out: the program ended twice while it worked on it", strings.Join(names, " "))
	c.skips()
}

func (c *core) skips() {
	var numbers []string
	for n := range c.endings {
		if c.isOut(n) {
			numbers = append(numbers, n.String())
		}
	}
	slices.Sort(numbers)
	c.do(skip{numbers})
	c.lists()
}

func (c *core) forgives(which func(usb) bool) {
	was := len(c.endings)
	maps.DeleteFunc(c.endings, func(n usb, _ int) bool { return c.isOut(n) && which(n) })
	if len(c.endings) == was {
		return
	}
	c.skips()
	passed := c.passed
	c.passed = nil
	for _, w := range passed {
		if c.running {
			c.finds(w)
		}
	}
}

func (c *core) losesLeftOut() {
	for _, id := range slices.Sorted(maps.Keys(c.devices)) {
		if c.there.spots[id] == nil && c.isLeftOut(id) {
			c.there.loses(id)
		}
	}
}
