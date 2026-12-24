// SPDX-License-Identifier: GPL-2.0-or-later

package g703

import (
	"errors"
	"fmt"
	"slices"
)

// Source: hidpp20_adjustable_dpi_get_dpi_list in src/hidpp20.c, libratbag (MIT)
const stepMark = 0xe000

type DPIChoices struct {
	Values         []uint16
	Min, Max, Step uint16
}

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

func (c DPIChoices) Known() bool {
	return c.Values != nil || c.Step != 0
}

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

// Source: hidpp20drv_read_report_rate_8060 in src/driver-hidpp20.c, libratbag (MIT)
func RatesMillis(flags byte) []byte {
	var out []byte
	for n := range 8 {
		if flags&(1<<n) != 0 {
			out = append(out, byte(n+1))
		}
	}
	return out
}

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
