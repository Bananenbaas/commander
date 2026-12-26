// SPDX-License-Identifier: GPL-2.0-or-later

package picture

import (
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"
)

func TestIconSizesInTheWindow(t *testing.T) {
	script, err := os.ReadFile(filepath.Join("..", "gui", "web", "buttons", "iconsize.js"))
	if err != nil {
		t.Fatal(err)
	}
	said := map[string][2]int{}
	for _, m := range regexp.MustCompile(`"([a-z ]+)": \{ own: (\d+), most: (\d+) \}`).FindAllStringSubmatch(string(script), -1) {
		own, _ := strconv.Atoi(m[2])
		most, _ := strconv.Atoi(m[3])
		said[m[1]] = [2]int{own, most}
	}
	percent := func(s Style) int { return int(math.Round(100 * float64(placementOf(s).symbol.Dx()) / float64(W*ss))) }
	for beside, s := range map[string]Style{
		"frame and text": {Title: "Gear"},
		"frame":          {HideTitle: true},
		"text":           {Title: "Gear", NoFrame: true},
		"nothing else":   {HideTitle: true, NoFrame: true},
	} {
		s.HasSymbol = true
		sizes, ok := said[beside]
		if !ok {
			t.Fatalf("the window has no sizes for %q", beside)
		}
		own := s
		if beside == "frame and text" {
			own.SymbolSize = 60
		}
		if got := percent(own); got != sizes[0] {
			t.Errorf("%s: the icon is drawn at %d%% by itself, the window says %d%%", beside, got, sizes[0])
		}
		s.SymbolSize = 100
		if got := percent(s); got != sizes[1] {
			t.Errorf("%s: the icon is drawn at %d%% at most, the window says %d%%", beside, got, sizes[1])
		}
	}
	if len(said) != 4 {
		t.Errorf("the window has %d kinds of sizes, want 4", len(said))
	}
}
