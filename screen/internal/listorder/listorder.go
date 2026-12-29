// SPDX-License-Identifier: GPL-2.0-or-later

package listorder

import (
	"cmp"
	"slices"
)

func Sorted[T any](items []T, id func(T) string, saved []string) []T {
	place := map[string]int{}
	for i, s := range once(saved) {
		place[s] = i
	}
	at := func(item T) int {
		if i, ok := place[id(item)]; ok {
			return i
		}
		return len(place)
	}
	out := slices.Clone(items)
	slices.SortStableFunc(out, func(a, b T) int { return cmp.Compare(at(a), at(b)) })
	return out
}

func Placed(saved, all, shown []string) []string {
	out := once(slices.Concat(saved, all))
	moved := slices.DeleteFunc(once(shown), func(id string) bool { return !slices.Contains(out, id) })
	next := 0
	for i, id := range out {
		if slices.Contains(moved, id) {
			out[i] = ""
		}
	}
	for i, id := range out {
		if id == "" && next < len(moved) {
			out[i] = moved[next]
			next++
		}
	}
	return out
}

func once(ids []string) []string {
	out := make([]string, 0, len(ids))
	seen := map[string]bool{}
	for _, id := range ids {
		if id != "" && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}
