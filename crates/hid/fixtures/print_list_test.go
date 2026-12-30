// SPDX-License-Identifier: GPL-2.0-or-later

package device

import (
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestPrintTheListOfCollections(t *testing.T) {
	file := os.Getenv("HID_LIST")
	if file == "" {
		t.Skip("HID_LIST isn't set")
	}
	listed, err := ListHID()
	if err != nil {
		t.Fatal(err)
	}
	place := func(number int) string {
		if number < 0 {
			return "none"
		}
		return strconv.Itoa(number)
	}
	var lines []string
	for _, c := range listed {
		line := fmt.Sprintf("%04x:%04x interface %s number %s", c.Vendor, c.Product, place(c.Interface), place(c.Number))
		if c.Unread {
			lines = append(lines, line+" unread")
			continue
		}
		var numbers []string
		ids := c.ReportIDs(FeatureReport)
		slices.Sort(ids)
		for _, id := range ids {
			numbers = append(numbers, strconv.Itoa(int(id)))
		}
		lines = append(lines, fmt.Sprintf("%s usage %04x:%04x input %d output %d feature %d numbers [%s]",
			line, c.UsagePage, c.Usage, c.InputLen, c.OutputLen, c.FeatureLen, strings.Join(numbers, ", ")))
	}
	slices.Sort(lines)
	if err := os.WriteFile(file, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}
