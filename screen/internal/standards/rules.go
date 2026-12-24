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
}

var rules = []rule{
	{3, checkSizes},
	{4, checkLayers},
	{12, checkColors},
	{15, checkForbidden},
}

func hasCheck(number int) bool {
	return slices.ContainsFunc(rules, func(r rule) bool { return r.number == number })
}

func (t *tree) findings() []Finding {
	var out []Finding
	for _, r := range rules {
		out = append(out, r.check(t)...)
	}
	return out
}
