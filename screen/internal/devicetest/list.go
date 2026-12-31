// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/deviceread"
)

type job struct {
	dev      Device
	color    bool
	name     string
	ids      string
	why      string
	group    []device.HIDCollection
	path     string
	gate     *gate
	next     int
	refused  int
	started  bool
	changed  bool
	back     bool
	over     bool
	looked   bool
	read     bool
	unread   string
	silent   bool
	asked    bool
	told     string
	second   bool
	works    bool
	answers  Answers
	before   *before
	touched  []bool
	shown    []bool
	results  []string
	selected bool
	reason   string
	brief    map[int]string
	keys     map[string]int
	receiver bool
	unnamed  bool
	unsure   bool
	passed   bool

	lightsBack string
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

func (sys System) jobsFrom(cs []device.HIDCollection) []*job {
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
		plain := sys.plainJob(group)
		found := false
		for _, d := range sys.Devices {
			if !d.is(group[0]) {
				continue
			}
			plain.name, plain.unnamed = d.Name, false
			for _, c := range group {
				if !d.named(c, group) {
					plain.why = d.OtherName
					continue
				}
				if !d.takes(c) {
					continue
				}
				if _, err := newGate(d, c); err != nil {
					plain.why = err.Error()
					continue
				}
				found = true
				j := &job{dev: d, color: true, name: d.Name, ids: plain.ids, group: group, path: c.Path, answers: Answers{}, before: newBefore(), touched: make([]bool, len(d.Zones)), shown: make([]bool, len(d.Zones)), results: make([]string, len(d.Zones))}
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
			maker := sys.BoardMaker
			if sys.Dry {
				maker = exampleMaker(k.vendor)
			}
			plain.board(maker)
			reads = append(reads, plain)
		}
	}
	byName := func(a, b *job) int {
		return cmp.Or(cmp.Compare(strings.ToLower(a.name), strings.ToLower(b.name)), cmp.Compare(a.ids, b.ids))
	}
	length := map[*job]int{}
	for _, j := range colors {
		for _, o := range colors {
			if o == j || j.dev.Watch != nil && o.dev.Watch == j.dev.Watch {
				length[j] += o.dev.steps()
			}
		}
	}
	slices.SortStableFunc(colors, func(a, b *job) int {
		return cmp.Or(cmp.Compare(length[a], length[b]), cmp.Compare(a.dev.Vendor, b.dev.Vendor), byName(a, b))
	})
	slices.SortStableFunc(reads, byName)
	number(colors)
	number(reads)
	return append(colors, reads...)
}

func nameOf(group []device.HIDCollection) string {
	return strings.TrimSpace(printable(deviceread.Group(group)[0].Name))
}

func (sys System) windowsNames(group []device.HIDCollection) string {
	var names []string
	for _, c := range group {
		if n := sys.words(c.Name); n != "" && !slices.Contains(names, n) {
			names = append(names, n)
		}
	}
	return strings.Join(names, ", ")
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

func find(j *job, cs []device.HIDCollection) (device.HIDCollection, bool) {
	for _, c := range cs {
		if c.Path == j.path && j.dev.takes(c) && j.dev.named(c, cs) {
			return c, true
		}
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

func (j *job) skipped(i int) bool {
	return j.results[i] == textEmptyChannel || j.results[i] == textNoStrips
}

func (r *runner) strips(j *job) error {
	title := textHasStrips
	if j.dev.Zones[j.next].Name == textLightStrip {
		title = textHasStrip
	}
	q := Question{
		Text: title, Prompt: title + "\n" + textYesNo, Dry: "y",
		Read: func(line string) Answer {
			switch strings.ToLower(line) {
			case "y", "yes":
				return Answer{Result: textYes}
			case "n", "no":
				return Answer{Result: textNo}
			}
			return Answer{}
		},
	}
	a, err := r.question(q)
	if err != nil {
		return err
	}
	j.selected = true
	if a.Result == textNo {
		for i, z := range j.dev.Zones {
			if z.Strip {
				j.results[i] = textNoStrips
			}
		}
	}
	return nil
}
