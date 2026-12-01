// SPDX-License-Identifier: GPL-2.0-or-later

package g703

import (
	"errors"
	"fmt"
	"slices"
)

// stepMark is the base of a step word in a DPI list: a word above it is the
// step (the word minus stepMark), as libratbag reads the list
// (hidpp20_adjustable_dpi_get_dpi_list in src/hidpp20.c, MIT licence).
const stepMark = 0xe000

// DPIChoices is what the mouse offers: a list, or a range with a step.
type DPIChoices struct {
	Values         []uint16 // a list; nil for a range
	Min, Max, Step uint16   // a range
}

// ParseDPIList reads the words of the DPI list: a word above e000 is the
// step (the word minus e000) between the value before it and the one after.
// Without a step word the words are the list of values. A list with a step
// word is a range only as minimum, step, maximum; any other shape, an
// empty list and a zero are errors. The G703 answered 100, step 50, 25600
// on 2026-12-01.
func ParseDPIList(words []uint16) (DPIChoices, error) {
	if len(words) == 0 {
		return DPIChoices{}, errors.New("g703: an empty DPI list")
	}
	if slices.Contains(words, 0) {
		return DPIChoices{}, errors.New("g703: a DPI list holding 0")
	}
	steps := 0
	for _, w := range words {
		if w > stepMark {
			steps++
		}
	}
	if steps == 0 {
		return DPIChoices{Values: slices.Clone(words)}, nil
	}
	if len(words) != 3 || steps != 1 || words[1] <= stepMark {
		return DPIChoices{}, fmt.Errorf("g703: a DPI list of a shape not known: %04x", words)
	}
	c := DPIChoices{Min: words[0], Step: words[1] - stepMark, Max: words[2]}
	if c.Max <= c.Min {
		return DPIChoices{}, fmt.Errorf("g703: a DPI range from %d to %d", c.Min, c.Max)
	}
	return c, nil
}

// Known reports whether the choices were read.
func (c DPIChoices) Known() bool {
	return c.Values != nil || c.Step != 0
}

// Has reports whether the mouse offers the DPI value v. 0 is never offered;
// choices that are not known offer nothing.
func (c DPIChoices) Has(v uint16) bool {
	switch {
	case v == 0:
		return false
	case c.Values != nil:
		return slices.Contains(c.Values, v)
	case c.Step == 0:
		return false
	}
	return v >= c.Min && v <= c.Max && (v-c.Min)%c.Step == 0
}

// RatesMillis lists the report intervals the flags offer, shortest first:
// bit n set means n+1 ms. libratbag reads bits 0, 1, 3 and 7 of the report
// rate list as 1000, 500, 250 and 125 Hz, that is 1, 2, 4 and 8 ms
// (hidpp20drv_read_report_rate_8060 in src/driver-hidpp20.c); the other
// bits are read the same way. The G703 answered 8b on 2026-12-01: 1, 2, 4
// and 8 ms.
func RatesMillis(flags byte) []byte {
	var out []byte
	for n := range 8 {
		if flags&(1<<n) != 0 {
			out = append(out, byte(n+1))
		}
	}
	return out
}

// SetPointer sets the DPI steps and the default step together, so a step
// can be removed with the default moving off it. The rules of SetDPI and
// SetDefaultStep hold; on an error the profile is left as it was. It does
// not know which values the mouse offers: that is checked against its
// DPIChoices before.
func (p *Profile) SetPointer(steps [DPISteps]uint16, def int) error {
	if def < 0 || def >= DPISteps {
		return fmt.Errorf("g703: there is no DPI step %d", def)
	}
	if steps[def] == 0 {
		return fmt.Errorf("g703: DPI step %d is empty", def)
	}
	q := *p
	q.b[offDefault] = byte(def)
	if err := q.SetDPI(steps); err != nil {
		return err
	}
	*p = q
	return nil
}
