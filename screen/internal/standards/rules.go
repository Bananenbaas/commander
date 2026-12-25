// SPDX-License-Identifier: GPL-2.0-or-later

package standards

import "slices"

const (
	listRule    = 1
	licenseLine = "SPDX-License-Identifier: GPL-2.0-or-later"
	licenseTOML = "# " + licenseLine
)

type rule struct {
	number int
	check  func(*tree) []Finding
	byHand bool
}

var rules = []rule{
	{number: 3, check: checkSizes},
	{number: 4, check: checkLayers},
	{number: 12, check: checkColors},
	{number: 15, check: checkForbidden, byHand: true},
}

func hasCheck(number int) bool {
	return slices.ContainsFunc(rules, func(r rule) bool { return r.number == number })
}

func byHand(number int) bool {
	return slices.ContainsFunc(rules, func(r rule) bool { return r.number == number && r.byHand })
}

func (t *tree) findings() []Finding {
	var out []Finding
	for _, r := range rules {
		out = append(out, r.check(t)...)
	}
	return out
}
