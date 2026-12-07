// SPDX-License-Identifier: GPL-2.0-or-later

package keyboard

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/appdata"
	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/proto"
)

// detailLines collects the detailed lines while the test runs, at level.
func detailLines(t *testing.T, level string) *[]string {
	t.Helper()
	var lines []string
	appdata.SetDetailLog(func(f string, a ...any) { lines = append(lines, fmt.Sprintf(f, a...)) })
	appdata.SetLogDetail(level)
	t.Cleanup(func() { appdata.SetDetailLog(nil); appdata.SetLogDetail(appdata.LogNormal) })
	return &lines
}

// rawBytes matches two hex bytes in a row, as a raw report would show.
var rawBytes = regexp.MustCompile(`\b[0-9a-f]{2} [0-9a-f]{2}\b`)

// TestDetailedWrites: at Detailed each write says what it was, how long it
// took and whether it was acknowledged, the retry of a fresh switch says
// its step, and no line holds the bytes of a report. At Normal nothing.
func TestDetailedWrites(t *testing.T) {
	for _, level := range []string{appdata.LogNormal, appdata.LogDetailed} {
		lines := detailLines(t, level)
		tb, err := proto.ParseTable11(table11(3, 99))
		if err != nil {
			t.Fatal(err)
		}
		f := &device.Fake{}
		f.QueueFeature(ready())
		k, _ := newTest(f)
		if err := k.WriteLightsTable(tb); err != nil {
			t.Fatal(err)
		}
		bt, _ := proto.ParseTable29(blank29(2))
		if err := k.WriteButtons(bt); err != nil {
			t.Fatal(err)
		}
		e := &device.Fake{Echo: true}
		ke, _ := newTest(e)
		if err := ke.Upload(3, picture()); err != nil {
			t.Fatal(err)
		}
		s := &switcher{Fake: &device.Fake{}, active: 2}
		ks, _ := newTest(s)
		if err := ks.SwitchProfileFresh(1); err != nil {
			t.Fatal(err)
		}
		if level == appdata.LogNormal {
			if len(*lines) != 0 {
				t.Fatalf("at Normal: %q", *lines)
			}
			continue
		}
		want := []string{
			"KB7: wrote the stored lighting of profile 3 in 150ms, acknowledged",
			"KB7: wrote the button table of profile 2 in 0ms (the KB7 does not acknowledge it)",
			"KB7: wrote a picture to picture slot 3 in 0ms, acknowledged",
			"KB7: wrote the switch to profile 2; not acknowledged within 0ms", // the fake clock stands still while reading
			"KB7: the switch to profile 2, the step before the switch to profile 1, was not confirmed in time; the KB7 was most likely on it already, so the switch to profile 1 is sent",
			"KB7: wrote the switch to profile 1 in 0ms, acknowledged",
		}
		if strings.Join(*lines, "\n") != strings.Join(want, "\n") {
			t.Fatalf("detailed lines:\n%s\nwant:\n%s", strings.Join(*lines, "\n"), strings.Join(want, "\n"))
		}
		for _, l := range *lines {
			if rawBytes.MatchString(l) {
				t.Errorf("a detailed line holds raw bytes: %q", l)
			}
		}
	}
}
