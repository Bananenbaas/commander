// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import (
	"strings"
	"testing"
)

func TestAReplayThatEndsHalfwayTellsWhatWasSeen(t *testing.T) {
	for name, tt := range map[string]struct {
		keys []string
		want string
	}{
		"before any answer": {nil, "Other colors; started, but not finished"},
		"after red":         {[]string{"2"}, "Other colors: green; started, but not finished"},
		"after two, photo":  {[]string{"2", "1"}, "Other colors: green, red; started, but not finished (photo taken)"},
	} {
		b := newBench(t, featureDevice())
		answer := "3"
		if strings.Contains(name, "photo") {
			answer = "3p"
		}
		b.press("1", "", "", "", "", "", answer).press(tt.keys...).press("stop", "n", "")
		b.run()
		wants(t, name, b.report.String(), "\n  Header 1: "+strings.TrimPrefix(tt.want, "Other colors: ")+"\n", "\n  Header 1: "+tt.want+"\n")
	}
}
