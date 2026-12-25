// SPDX-License-Identifier: GPL-2.0-or-later

package device

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

const AnyLen = -1

type Part struct {
	Name                string
	UsagePage, Usage    uint16
	InputLen, OutputLen int
	FeatureLens         []int
	ReportID            byte
	Optional            bool
}

func (p Part) matches(c HIDCollection) bool {
	length := func(want, got int) bool { return want == AnyLen || want == got }
	return !c.Unread && c.UsagePage == p.UsagePage && (p.Usage == 0 || c.Usage == p.Usage) &&
		length(p.InputLen, c.InputLen) && length(p.OutputLen, c.OutputLen) &&
		(p.FeatureLens == nil || slices.Contains(p.FeatureLens, c.FeatureLen)) &&
		(p.ReportID == 0 || slices.Contains(c.ReportIDs(FeatureReport), p.ReportID))
}

type Layout struct {
	Name            string
	Vendor, Product uint16
	Parts           []Part
	KnownReleases   []uint16
	ShowVersion     bool
	Absent          error
	Multiple        error
}

func (l *Layout) among(paths []string, describe func(string) (HIDCollection, bool)) []HIDCollection {
	var out []HIDCollection
	for _, p := range paths {
		if !matchesID(p, l.Vendor, l.Product) {
			continue
		}
		c, ok := describe(p)
		if (ok || c.Vendor != 0) && (c.Vendor != l.Vendor || c.Product != l.Product) {
			continue
		}
		if !ok {
			c = HIDCollection{Vendor: l.Vendor, Product: l.Product, Unread: true}
		}
		c.Path = p
		c.Interface, c.Number = pathPlace(p)
		out = append(out, c)
	}
	return out
}

func (l *Layout) Find(cs []HIDCollection) ([]int, error) {
	if len(cs) == 0 {
		return nil, l.Absent
	}
	if twoDevices(cs) {
		return nil, l.Multiple
	}
	idx := make([]int, len(l.Parts))
	for r, p := range l.Parts {
		idx[r] = -1
		for i, c := range cs {
			if !p.matches(c) {
				continue
			}
			if idx[r] >= 0 {
				return nil, l.Refuse("more than one "+p.Name+" collection", cs)
			}
			idx[r] = i
		}
		if idx[r] < 0 && !p.Optional {
			return nil, l.Refuse("no "+p.Name+" collection with the expected reports", cs)
		}
	}
	return idx, nil
}

func twoDevices(cs []HIDCollection) bool {
	type place struct{ iface, number int }
	seen := map[place]bool{}
	for _, c := range cs {
		p := place{c.Interface, c.Number}
		if seen[p] {
			return true
		}
		seen[p] = true
	}
	return false
}

func (l *Layout) Refuse(problem string, found []HIDCollection) *LayoutError {
	e := &LayoutError{Name: l.Name, Problem: problem, Found: slices.Clone(found), absent: l.Absent}
	slices.SortStableFunc(e.Found, func(a, b HIDCollection) int {
		return cmp.Or(cmp.Compare(a.Interface, b.Interface), cmp.Compare(a.Number, b.Number))
	})
	for _, c := range e.Found {
		if !c.Unread {
			e.Release = c.Release
			break
		}
	}
	e.Known = slices.Contains(l.KnownReleases, e.Release)
	if l.ShowVersion && e.Release != 0 {
		e.Version = fmt.Sprintf("%x.%02x", e.Release>>8, e.Release&0xff)
	}
	return e
}

type LayoutError struct {
	Name    string
	Problem string
	Found   []HIDCollection
	Release uint16
	Known   bool
	Version string
	absent  error
}

func (e *LayoutError) Error() string { return fmt.Sprintf("%v: %s", e.absent, e.Problem) }

func (e *LayoutError) Unwrap() error { return e.absent }

func (e *LayoutError) Unread() bool {
	return slices.ContainsFunc(e.Found, func(c HIDCollection) bool { return c.Unread })
}

func (e *LayoutError) Details() string {
	var b strings.Builder
	b.WriteString(e.Problem)
	if len(e.Found) == 0 {
		return b.String()
	}
	fmt.Fprintf(&b, "; release %04x lists", e.Release)
	for i, c := range e.Found {
		if i > 0 {
			b.WriteByte(',')
		}
		if c.Interface >= 0 {
			fmt.Fprintf(&b, " interface %d", c.Interface)
		}
		if c.Number >= 0 {
			fmt.Fprintf(&b, " collection %d", c.Number)
		}
		if c.Unread {
			b.WriteString(" unreadable")
			continue
		}
		fmt.Fprintf(&b, " %04x:%04x in %d out %d feature %d", c.UsagePage, c.Usage, c.InputLen, c.OutputLen, c.FeatureLen)
	}
	return b.String()
}
