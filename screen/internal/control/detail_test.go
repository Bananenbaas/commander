// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/appdata"
)

// TestDetailedSaveLines: at Detailed a save says what it was asked to
// change, by field, and how it ended; values that could be private (names,
// pictures, programs, raw bytes) are told by their field name only. At
// Normal nothing is written.
func TestDetailedSaveLines(t *testing.T) {
	var lines []string
	appdata.SetDetailLog(func(f string, a ...any) { lines = append(lines, fmt.Sprintf(f, a...)) })
	t.Cleanup(func() { appdata.SetDetailLog(nil); appdata.SetLogDetail(appdata.LogNormal) })
	args := json.RawMessage(`{"device":"kb7","profile":2,"version":"ca56886ef931c0df","buttons":[{"title":"Secret"},{}]}`)
	mouse := json.RawMessage(`{"device":"g703","profile":{"base":"0a0b0c0d","dpi":[800]}}`)
	game := json.RawMessage(`{"id":"layout:C:\\Games\\Private.exe","name":"My game","program":"Private.exe","kb7":3}`)

	appdata.SetLogDetail(appdata.LogNormal)
	detailAsked("saveDeviceProfile", args)
	detailAnswered("saveDeviceProfile", map[string]any{"ok": true}, nil)
	if len(lines) != 0 {
		t.Fatalf("at Normal: %q", lines)
	}

	appdata.SetLogDetail(appdata.LogDetailed)
	detailAsked("saveDeviceProfile", args)
	detailAnswered("saveDeviceProfile", map[string]any{"ok": true, "change": "buttons", "backups": []string{"backup/x.toml"}}, nil)
	detailAsked("saveMouse", mouse)
	detailAnswered("saveMouse", map[string]any{"ok": false, "changed": true}, nil)
	detailAsked("saveGameProfile", game)
	detailAnswered("saveGameProfile", map[string]any{"ok": false, "errors": []int{1}}, nil)
	detailAsked("deviceProfile", args) // reads are not told
	want := []string{
		`window: saveDeviceProfile asked: buttons (2), device "kb7", profile 2, version`,
		`window: saveDeviceProfile: saved; the change is buttons, 1 backup(s) made`,
		`window: saveMouse asked: device "g703", profile (base dpi)`,
		`window: saveMouse: not saved, the file changed since the window read it`,
		`window: saveGameProfile asked: id, kb7 3, name, program`,
		`window: saveGameProfile: not saved, a field was refused`,
	}
	if strings.Join(lines, "\n") != strings.Join(want, "\n") {
		t.Fatalf("detailed lines:\n%s\nwant:\n%s", strings.Join(lines, "\n"), strings.Join(want, "\n"))
	}
	for _, l := range lines {
		for _, private := range []string{"Secret", "My game", "Private", "0a0b", "ca5688"} {
			if strings.Contains(l, private) {
				t.Errorf("%q tells %q", l, private)
			}
		}
	}
}
