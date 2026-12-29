// SPDX-License-Identifier: GPL-2.0-or-later

package layout

import (
	"strings"
	"testing"
)

func TestEverestErrorsHaveLines(t *testing.T) {
	for _, line := range []string{"unknown = 3", "brightness = -1", "brightness = 101", "color = 'blue'", "speed = 2", "speed = 0", "brightness = 'bright'", "direction = 'up'", "kind = 'one'", "color2 = '#abcdef'"} {
		_, err := DecodeEverestFile([]byte("[lighting]\neffect = 'off'\n" + line))
		if err == nil || !strings.Contains(err.Error(), "line 3") {
			t.Errorf("%s: %v", line, err)
		}
	}
	for _, line := range []string{"effect = 'unknown'", "effect = 'color'", "effect = 'wave'"} {
		if _, err := DecodeEverestFile([]byte("[lighting]\n" + line)); err == nil {
			t.Errorf("accepted %s", line)
		}
	}
}
