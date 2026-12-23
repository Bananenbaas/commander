// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"context"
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
	detailAnswered("saveDeviceProfile", map[string]any{"ok": true, "change": "buttons", "backups": []string{"backup/changed/x.toml"}}, nil)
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

// TestPanickedCallIsNotLoggedAsOk: a call that panics is logged as that at
// every level, never as one that took some time and was ok, and the panic
// goes on.
func TestPanickedCallIsNotLoggedAsOk(t *testing.T) {
	var normal, detailed []string
	d := (&fake{}).deps(writeFolder(t))
	d.Logf = func(f string, a ...any) { normal = append(normal, fmt.Sprintf(f, a...)) }
	s := newService(t, d)
	appdata.SetDetailLog(func(f string, a ...any) { detailed = append(detailed, fmt.Sprintf(f, a...)) })
	t.Cleanup(func() { appdata.SetDetailLog(nil); appdata.SetLogDetail(appdata.LogNormal) })
	appdata.SetLogDetail(appdata.LogDetailed)

	func() {
		defer func() {
			if r := recover(); r != "boom" {
				t.Errorf("the panic was %v, want it unchanged", r)
			}
		}()
		s.logged("saveSettings", json.RawMessage(`{}`), func() (any, error) { panic("boom") })
		t.Error("the call did not panic")
	}()
	if len(normal) != 1 || !strings.HasPrefix(normal[0], "window: saveSettings panicked after ") {
		t.Errorf("normal lines %q, want one line that the call panicked", normal)
	}
	for _, l := range detailed {
		if strings.Contains(l, ": ok") || strings.Contains(l, "took") || strings.Contains(l, ": done") {
			t.Errorf("a panicked call is logged as finished: %q", l)
		}
	}
}

// TestCallsAreLogged: a call that fails writes its whole error at Normal;
// at Detailed every call writes its name, how long it took and its result.
func TestCallsAreLogged(t *testing.T) {
	var normal, detailed []string
	d := (&fake{}).deps(writeFolder(t))
	d.Logf = func(f string, a ...any) { normal = append(normal, fmt.Sprintf(f, a...)) }
	s := newService(t, d)
	appdata.SetDetailLog(func(f string, a ...any) { detailed = append(detailed, fmt.Sprintf(f, a...)) })
	t.Cleanup(func() { appdata.SetDetailLog(nil); appdata.SetLogDetail(appdata.LogNormal) })

	appdata.SetLogDetail(appdata.LogNormal)
	_, err := s.Handle(context.Background(), "saveSettings", json.RawMessage(`{"theme":"pink"}`))
	if err == nil {
		t.Fatal("a bad theme was taken")
	}
	if _, err := s.Handle(context.Background(), "alive", nil); err != nil {
		t.Fatal(err)
	}
	var failed []string
	for _, l := range normal {
		if strings.HasPrefix(l, "window: saveSettings failed after ") {
			failed = append(failed, l)
		}
	}
	if len(failed) != 1 || !strings.HasSuffix(failed[0], ` ms: saveSettings: unknown theme "pink"`) {
		t.Errorf("normal lines %q, want one line with the whole error of the failed call", normal)
	}
	for _, l := range normal {
		if strings.Contains(l, "alive") {
			t.Errorf("at Normal a call that worked is logged: %q", l)
		}
	}
	if len(detailed) != 0 {
		t.Errorf("detailed lines at Normal: %q", detailed)
	}

	appdata.SetLogDetail(appdata.LogDetailed)
	if _, err := s.Handle(context.Background(), "alive", nil); err != nil {
		t.Fatal(err)
	}
	if len(detailed) != 1 || !strings.HasPrefix(detailed[0], "window: alive took ") || !strings.HasSuffix(detailed[0], " ms: ok") {
		t.Errorf("detailed lines %q, want the call with its time and result", detailed)
	}
}
