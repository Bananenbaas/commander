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
		ids := fmt.Sprintf("%04x:%04x", k.vendor, k.product)
		plain := &job{name: cmp.Or(hidePersonal(nameOf(group), sys.Personal), ids), ids: ids, group: group}
		found := false
		for _, d := range sys.Devices {
			if !d.is(group[0]) {
				continue
			}
			plain.name = d.Name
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
	return append(colors, reads...)
}

func nameOf(group []device.HIDCollection) string {
	return clean(deviceread.Group(group)[0].Name)
}

func windowsNames(group []device.HIDCollection) string {
	var names []string
	for _, c := range group {
		if n := clean(c.Name); n != "" && !slices.Contains(names, n) {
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

func (r *runner) connections(j *job) error {
	n := j.dev.Channels
	title := fmt.Sprintf(textChannels, n)
	if j.dev.Headers {
		title = textHeaders
	}
	var chosen []int
	q := Question{
		Text: title, Prompt: title + "\n" + textConnections, Dry: "all",
		Read: func(line string) Answer {
			switch strings.ToLower(line) {
			case "?", "i don't know", "i dont know", "unknown":
				chosen = pick("all", n)
				return Answer{Result: "all (unknown)"}
			case "none":
				return Answer{Result: "none"}
			}
			chosen = pick(line, n)
			if len(chosen) == 0 {
				return Answer{}
			}
			var values []string
			for _, i := range chosen {
				values = append(values, fmt.Sprint(i+1))
			}
			return Answer{Result: strings.Join(values, " ")}
		},
	}
	if _, err := r.question(q); err != nil {
		return err
	}
	j.selected = true
	for i := range n {
		if !slices.Contains(chosen, i) {
			j.results[i] = textEmptyChannel
			r.note("%s: %s", j.dev.Zones[i].Name, textEmptyChannel)
		}
	}
	return nil
}
