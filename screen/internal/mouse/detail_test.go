// SPDX-License-Identifier: GPL-2.0-or-later

package mouse_test

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/appdata"
	"github.com/Bananenbaas/commander/screen/internal/g703"
	"github.com/Bananenbaas/commander/screen/internal/mouse/mousetest"
)

// TestDetailedSave: at Detailed a save says the sector it wrote, that the
// read back is the same, the select and the reload, each with its time; at
// Normal none of it.
func TestDetailedSave(t *testing.T) {
	for _, level := range []string{appdata.LogNormal, appdata.LogDetailed} {
		var lines []string
		appdata.SetDetailLog(func(f string, a ...any) { lines = append(lines, fmt.Sprintf(f, a...)) })
		appdata.SetLogDetail(level)
		fm := measured(t)
		o := mousetest.Owner(t, fm)
		e := readEdit(t, o)
		e.Buttons[g703.ButtonBack] = scrollLock
		if _, err := o.Save(e); err != nil {
			t.Fatal(err)
		}
		appdata.SetDetailLog(nil)
		appdata.SetLogDetail(appdata.LogNormal)
		got := regexp.MustCompile(`\d+ms`).ReplaceAllString(strings.Join(lines, "\n"), "Nms")
		want := ""
		if level == appdata.LogDetailed {
			want = "mouse: wrote sector 0001 in Nms, and the read back is the same\n" +
				"mouse: selected sector 0001 as the profile in Nms, acknowledged\n" +
				"mouse: the onboard mode was set to host mode and back in Nms, and the mouse confirmed both"
		}
		if got != want {
			t.Fatalf("at %s:\n%s\nwant:\n%s", level, got, want)
		}
	}
}
