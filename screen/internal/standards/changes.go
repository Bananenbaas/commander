// SPDX-License-Identifier: GPL-2.0-or-later

package standards

import (
	"fmt"
	"maps"
	"slices"
)

func changes(before, now []Exception) []string {
	old := byKey(before)
	var out []string
	for _, e := range now {
		was, listed := old[e.key()]
		if listed && e.Number <= was.Number {
			continue
		}
		how := "new, " + number(e.Number)
		if listed {
			how = "raised from " + number(was.Number) + " to " + number(e.Number)
			if e.Reason == was.Reason {
				how += " without a new reason"
			}
		}
		out = append(out, fmt.Sprintf("%s: rule %d, %s, %s (%s: %s)", how, e.Rule, e.Place, e.What, e.Date, e.Reason))
	}
	return out
}

func dataChanges(before, now []Data) []string {
	var out []string
	for _, d := range now {
		if !slices.ContainsFunc(before, func(b Data) bool { return b.File == d.File }) {
			out = append(out, fmt.Sprintf("new data file, without a limit to its size: %s (%s: %s)", d.File, d.Date, d.Reason))
		}
	}
	return out
}

func layerChanges(before, now layers) []string {
	var out []string
	for _, layer := range slices.Sorted(maps.Keys(now.uses)) {
		for _, u := range now.uses[layer] {
			if u != "nothing" && !slices.Contains(before.uses[layer], u) {
				out = append(out, fmt.Sprintf("layers.md: %s may now use %s", layer, u))
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(now.homes)) {
		was, is := before.homes[name], now.homes[name]
		switch {
		case was == (home{}):
			out = append(out, fmt.Sprintf("layers.md: %s is new in %s", name, is))
		case was != is:
			out = append(out, fmt.Sprintf("layers.md: %s went from %s to %s", name, was, is))
		}
	}
	for _, name := range now.free {
		if !slices.Contains(before.free, name) {
			out = append(out, fmt.Sprintf("layers.md: %s may now name every device", name))
		}
	}
	for _, device := range before.devices {
		if !slices.Contains(now.devices, device) {
			out = append(out, fmt.Sprintf("layers.md: %s is no longer a device id, so every package may name it", device))
		}
	}
	return out
}

func (h home) String() string {
	if h.group == "" {
		return h.layer
	}
	return h.layer + ", " + h.group
}
