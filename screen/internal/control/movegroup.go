// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"errors"
	"fmt"
	"slices"
)

type buttonPlace struct {
	Page     int `json:"page"`
	Position int `json:"position"`
}

type groupRefused struct {
	why, name, says string
	room            int
}

func (g groupRefused) Error() string { return "the buttons don't fit: " + g.why }

func (g groupRefused) answer() map[string]any {
	out := map[string]any{"ok": false, "why": g.why}
	if g.name != "" {
		out["name"] = g.name
	}
	if g.says != "" {
		out["says"] = g.says
	}
	if g.room > 0 {
		out["room"] = g.room
	}
	return out
}

func refusedFor(b buttonJSON, err error) error {
	var none errNoPlace
	var noStep errNoStep
	var outside errOutside
	switch {
	case errors.As(err, &none):
		return groupRefused{why: "taken"}
	case errors.As(err, &noStep):
		return groupRefused{why: "step", name: b.Title}
	case errors.As(err, &outside):
		return groupRefused{why: "file", says: outside.reason()}
	}
	return err
}

func isOnlyAValue(b buttonJSON, states []string) bool {
	return b.Plugin != "" && len(b.Steps) == 0 && !slices.Contains(states, b.State)
}

func (a placeArgs) chosen(states []string, values bool) (group []buttonJSON, skipped int, err error) {
	if len(a.Group) == 0 {
		return nil, 0, errors.New("no buttons were chosen")
	}
	seen := map[buttonPlace]bool{}
	for _, at := range a.Group {
		if seen[at] || at.Page != a.Group[0].Page {
			return nil, 0, errors.New("the buttons are not all different and on one page")
		}
		seen[at] = true
		i := slices.IndexFunc(a.Source, func(b buttonJSON) bool { return b.Page == at.Page && b.Position == at.Position })
		if i < 0 {
			return nil, 0, fmt.Errorf("there is no button at page %d position %d", at.Page, at.Position)
		}
		if !values && isOnlyAValue(a.Source[i], states) {
			skipped++
			continue
		}
		group = append(group, a.Source[i])
	}
	if len(group) == 0 {
		return nil, 0, groupRefused{why: "step"}
	}
	return group, skipped, nil
}

func (a placeArgs) landing(group []buttonJSON, target []buttonJSON) (page int, spots []int, err error) {
	if a.To.Page != nil {
		if len(a.To.Positions) != len(group) {
			return 0, nil, errors.New("each button needs a spot")
		}
		return *a.To.Page, a.To.Positions, nil
	}
	var pages []int
	free := map[int][]int{}
	room := 0
	for _, p := range placesOf(a.To.Device) {
		if !slices.Contains(pages, p[0]) {
			pages = append(pages, p[0])
		}
		if !slices.ContainsFunc(target, func(b buttonJSON) bool { return b.Page == p[0] && b.Position == p[1] }) {
			free[p[0]] = append(free[p[0]], p[1])
			room++
		}
	}
	for _, page := range pages {
		if len(free[page]) >= len(group) {
			return page, landOn(free[page], group, a.To.Columns), nil
		}
	}
	if room == 0 {
		return 0, nil, groupRefused{why: "full"}
	}
	return 0, nil, groupRefused{why: "room", room: room}
}

func landOn(free []int, group []buttonJSON, columns int) []int {
	first := group[0].Position
	at := max(slices.Index(free, first), 0)
	filled := append(slices.Clone(free[at:]), free[:at]...)[:len(group)]
	if columns < 1 {
		return filled
	}
	down, right := free[at]/columns-first/columns, free[at]%columns-first%columns
	var shape []int
	for _, b := range group {
		column := b.Position%columns + right
		spot := (b.Position/columns+down)*columns + column
		if column < 0 || column >= columns || !slices.Contains(free, spot) {
			return filled
		}
		shape = append(shape, spot)
	}
	return shape
}

func (s *Service) placeGroup(a placeArgs, target []buttonJSON, states []string, values bool) (map[string]any, error) {
	group, skipped, err := a.chosen(states, values)
	if err != nil {
		return nil, err
	}
	page, spots, err := a.landing(group, target)
	if err != nil {
		return nil, err
	}
	if a.Replace && len(group) == 1 {
		target = slices.DeleteFunc(slices.Clone(target), func(b buttonJSON) bool { return b.Page == page && b.Position == spots[0] })
	}
	source := a.Source
	var arrivals []map[string]any
	for i, b := range group {
		got, err := place(a.Mode, a.Device, b.Page, b.Position, source, a.To.Device, target, states, false, &[2]int{page, spots[i]})
		if err != nil {
			return nil, refusedFor(b, err)
		}
		source, target = got.source, got.target
		arrivals = append(arrivals, map[string]any{
			"page": page, "position": spots[i], "labelDropped": got.labelDropped, "lightDropped": got.lightDropped,
			"titleCut": s.shortenTitle(&target[len(target)-1], a.To.Device),
		})
	}
	return map[string]any{
		"ok": true, "source": source, "target": target, "page": page, "position": spots[0], "arrivals": arrivals, "skipped": skipped,
	}, nil
}

func (s *Service) shortenTitle(b *buttonJSON, device string) bool {
	title := s.titleThatFits(*b, device)
	cut := title != b.Title
	b.Title = title
	return cut
}
