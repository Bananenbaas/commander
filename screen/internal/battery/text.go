// SPDX-License-Identifier: GPL-2.0-or-later

package battery

import (
	"fmt"
	"strings"
)

// LevelText is a known level in words: "95%" or "95%, charging"; "" for a
// level that is not known. Every text that says a level takes it from here:
// the tooltips and the line under the heading of a device's page.
func LevelText(l Level) string {
	if !l.Known() {
		return ""
	}
	if l.Charging {
		return fmt.Sprintf("%d%%, charging", l.Percent)
	}
	return fmt.Sprintf("%d%%", l.Percent)
}

// IconTip is the tooltip of the battery icon of the device named name:
// "G703 battery: 95%", "G703 battery: 95%, charging" or "G703 battery: unknown".
func IconTip(name string, l Level) string {
	if !l.Known() {
		return name + " battery: unknown"
	}
	return name + " battery: " + LevelText(l)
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
		b.WriteString(" · " + s.Name + " " + LevelText(s.Level))
	}
	return b.String()
}
