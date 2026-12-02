// SPDX-License-Identifier: GPL-2.0-or-later

package battery

import (
	"fmt"
	"strings"
)

// IconTip is the tooltip of the battery icon of the device named name:
// "G703 battery: 95%", "G703 battery: 95%, charging" or "G703 battery: not
// known".
func IconTip(name string, l Level) string {
	switch {
	case !l.Known():
		return name + " battery: not known"
	case l.Charging:
		return fmt.Sprintf("%s battery: %d%%, charging", name, l.Percent)
	}
	return fmt.Sprintf("%s battery: %d%%", name, l.Percent)
}

// TipPart is what the tooltip of Commander's icon adds for the batteries:
// " · G703 95%" or " · G703 95%, charging" for each device whose level is
// known, nothing for the others.
func TipPart(states []State) string {
	var b strings.Builder
	for _, s := range states {
		if !s.Level.Known() {
			continue
		}
		fmt.Fprintf(&b, " · %s %d%%", s.Name, s.Level.Percent)
		if s.Level.Charging {
			b.WriteString(", charging")
		}
	}
	return b.String()
}
