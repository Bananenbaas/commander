// SPDX-License-Identifier: GPL-2.0-or-later

package battery

import (
	"fmt"
	"strings"
)

func LevelText(l Level) string {
	if !l.Known() {
		return ""
	}
	if l.Charging {
		return fmt.Sprintf("%d%%, charging", l.Percent)
	}
	return fmt.Sprintf("%d%%", l.Percent)
}

func IconTip(name string, l Level) string {
	if !l.Known() {
		return name + " battery: unknown"
	}
	return name + " battery: " + LevelText(l)
}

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
