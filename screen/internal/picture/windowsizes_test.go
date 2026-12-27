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
	for table, c := range map[string]struct {
		on     func(Style) Style
		beside map[string]Style
	}{
		"ROOM": {func(s Style) Style { return s }, map[string]Style{
			"frame and text": {Title: "Gear"},
			"frame":          {HideTitle: true},
			"text":           {Title: "Gear", NoFrame: true},
			"nothing else":   {HideTitle: true, NoFrame: true},
		}},
		"KEY_ROOM": {Style.OnPad, map[string]Style{
			"frame and text":           {Title: "Gear"},
			"frame and name and value": {Title: "Gear\nDown"},
			"frame":                    {HideTitle: true},
			"text":                     {Title: "Gear", NoFrame: true},
			"name and value":           {Title: "Gear\nDown", NoFrame: true},
			"nothing else":             {HideTitle: true, NoFrame: true},
		}},
	} {
		said := sizesOf(t, string(script), table)
		for beside, s := range c.beside {
			s.HasSymbol = true
			s = c.on(s)
			sizes, ok := said[beside]
			if !ok {
				t.Fatalf("%s has no sizes for %q", table, beside)
			}
			percent := func(s Style) int {
				return int(math.Round(100 * float64(placementOf(s).symbol.Dx()) / float64(s.Shape.bounds().Dx()*ss)))
			}
			own := s
			if table == "ROOM" && beside == "frame and text" {
				own.SymbolSize = 60
			}
			if got := percent(own); got != sizes[0] {
				t.Errorf("%s, %s: the icon is drawn at %d%% by itself, the window says %d%%", table, beside, got, sizes[0])
			}
			s.SymbolSize = 100
			if got := percent(s); got != sizes[1] {
				t.Errorf("%s, %s: the icon is drawn at %d%% at most, the window says %d%%", table, beside, got, sizes[1])
			}
		}
		if len(said) != len(c.beside) {
			t.Errorf("%s has %d kinds of sizes, want %d", table, len(said), len(c.beside))
		}
	}
}

func sizesOf(t *testing.T, script, table string) map[string][2]int {
	t.Helper()
	block := regexp.MustCompile(`(?s)var ` + table + ` = \{(.*?)\r?\n  \};`).FindStringSubmatch(script)
	if block == nil {
		t.Fatalf("the window has no %s", table)
	}
	said := map[string][2]int{}
	for _, m := range regexp.MustCompile(`"([a-z ]+)": \{ own: (\d+), most: (\d+) \}`).FindAllStringSubmatch(block[1], -1) {
		own, _ := strconv.Atoi(m[2])
		most, _ := strconv.Atoi(m[3])
		said[m[1]] = [2]int{own, most}
	}
	return said
}
