// SPDX-License-Identifier: GPL-2.0-or-later

package standards

import "fmt"

type counter struct {
	rule     int
	perFile  bool
	at       map[key]int
	findings []Finding
}

func newCounter(rule int) *counter { return &counter{rule: rule, at: map[key]int{}} }

func (c *counter) add(f *file, line int, what, says, fix string) {
	k := key{c.rule, c.placeOf(f), what}
	i, seen := c.at[k]
	if !seen {
		i = len(c.findings)
		c.at[k] = i
		c.findings = append(c.findings, Finding{
			Rule: c.rule, Place: k.place, What: what, At: fmt.Sprintf("%s:%d", f.rel, line), Times: true, Says: says, Fix: fix,
		})
	}
	c.findings[i].Number++
	c.findings[i].spots = append(c.findings[i].spots, spot{f.rel, line})
}

func (c *counter) placeOf(f *file) string {
	if c.perFile {
		return f.rel
	}
	return placeOf(f)
}

func (c *counter) once(f *file, line int, what, says, fix string) {
	if _, seen := c.at[key{c.rule, c.placeOf(f), what}]; !seen {
		c.add(f, line, what, says, fix)
	}
}
