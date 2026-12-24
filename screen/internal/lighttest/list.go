// SPDX-License-Identifier: GPL-2.0-or-later

package lighttest

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/Bananenbaas/commander/screen/internal/device"
)

type job struct {
	dev     Device
	color   bool
	name    string
	ids     string
	why     string
	group   []device.HIDCollection
	path    string
	gate    *gate
	first   int
	next    int
	refused int
	started bool
	changed bool
	back    bool
	looked  bool
	second  bool
	works   bool
	answers Answers
	before  *before
	touched []bool
	shown   []bool
	results []string
}

func (j *job) label() string {
	if j.name == j.ids {
		return j.ids
	}
	return j.name + " (" + j.ids + ")"
}

func (j *job) kind() string {
	if !j.color {
		return textReadOnly
	}
	return cmp.Or(j.dev.Does, textColors)
}

func (j *job) what() string { return j.whatOf(j.next) }

func (j *job) whatOf(zone int) string {
	if j.dev.Zones[zone].Guide != nil {
		return textCommand
	}
	return textColor
}

func (j *job) step(zone int) int {
	n := j.first
	for _, z := range j.dev.Zones[:zone] {
		n += len(z.Shows)
	}
	return n
}

func jobsFrom(devs []Device, cs []device.HIDCollection, personal []string) []*job {
	type id struct{ vendor, product uint16 }
	groups := map[id][]device.HIDCollection{}
	var order []id
	for _, c := range cs {
		k := id{c.Vendor, c.Product}
		if _, ok := groups[k]; !ok {
			order = append(order, k)
		}
		groups[k] = append(groups[k], c)
	}
	var colors, reads []*job
	for _, k := range order {
		group := groups[k]
		ids := fmt.Sprintf("%04x:%04x", k.vendor, k.product)
		plain := &job{name: cmp.Or(hidePersonal(nameOf(group), personal), ids), ids: ids, group: group}
		found := false
		for _, d := range devs {
			if !d.is(group[0]) {
				continue
			}
			plain.name = d.Name
			if !d.named(group) {
				plain.why = d.OtherName
				continue
			}
			for _, c := range group {
				if !d.takes(c) {
					continue
				}
				if _, err := newGate(d, c); err != nil {
					plain.why = err.Error()
					continue
				}
				found = true
				j := &job{dev: d, color: true, name: d.Name, ids: ids, group: group, path: c.Path, answers: Answers{}, before: newBefore(), touched: make([]bool, len(d.Zones)), shown: make([]bool, len(d.Zones)), results: make([]string, len(d.Zones))}
				for i := range j.results {
					j.results[i] = textNotTested
				}
				colors = append(colors, j)
			}
			if plain.why == "" {
				plain.why = ErrNotListed.Error()
			}
		}
		if !found {
			reads = append(reads, plain)
		}
	}
	byName := func(a, b *job) int {
		return cmp.Or(cmp.Compare(strings.ToLower(a.name), strings.ToLower(b.name)), cmp.Compare(a.ids, b.ids))
	}
	slices.SortStableFunc(colors, byName)
	slices.SortStableFunc(reads, byName)
	number(colors)
	return append(colors, reads...)
}

func nameOf(group []device.HIDCollection) string {
	for _, c := range group {
		if c.Name != "" && !strings.HasPrefix(strings.ToUpper(c.Name), "HID") {
			return clean(c.Name)
		}
	}
	return clean(group[0].Name)
}

func number(jobs []*job) {
	count := map[string]int{}
	for _, j := range jobs {
		count[j.name]++
	}
	seen := map[string]int{}
	for _, j := range jobs {
		if n := j.name; count[n] > 1 {
			seen[n]++
			j.name = fmt.Sprintf("%s, number %d", n, seen[n])
		}
	}
}

func find(j *job, all []*job, cs []device.HIDCollection) (device.HIDCollection, bool) {
	taken := map[string]bool{}
	for _, o := range all {
		if o != j && o.color {
			taken[o.path] = true
		}
	}
	if !j.dev.named(cs) {
		return device.HIDCollection{}, false
	}
	var free []device.HIDCollection
	for _, c := range cs {
		if !j.dev.takes(c) {
			continue
		}
		if c.Path == j.path {
			return c, true
		}
		if !taken[c.Path] {
			free = append(free, c)
		}
	}
	if len(free) == 1 {
		return free[0], true
	}
	return device.HIDCollection{}, false
}

func pick(s string, n int) []int {
	s = strings.TrimSpace(s)
	seen := make([]bool, n+1)
	for _, f := range strings.Fields(strings.ReplaceAll(s, ",", " ")) {
		if strings.EqualFold(s, "all") {
			for i := range seen {
				seen[i] = true
			}
			break
		}
		var v int
		if _, err := fmt.Sscan(f, &v); err != nil || fmt.Sprint(v) != f || v < 1 || v > n {
			return nil
		}
		seen[v] = true
	}
	var picked []int
	for v := 1; v <= n; v++ {
		if seen[v] {
			picked = append(picked, v-1)
		}
	}
	return picked
}
