// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"fmt"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/appdata"
)

// TestLogSettings: a Commander at Normal writes no line about the level at
// its start; the choice in the window is saved, in use at once and logged
// at both levels; the limit and "No limit" are saved and logged.
func TestLogSettings(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("LOCALAPPDATA", t.TempDir())
	var lines []string
	logf := func(f string, a ...any) { lines = append(lines, fmt.Sprintf(f, a...)) }
	t.Cleanup(func() {
		appdata.SetDetailLog(nil)
		appdata.SetLogDetail(appdata.LogNormal)
		appdata.SetLogLimit(appdata.DefaultLogLimitMB, false)
	})

	startLogSettings(logf)
	if len(lines) != 0 || appdata.Detailed() {
		t.Fatalf("a start at Normal: %q, detailed %v", lines, appdata.Detailed())
	}
	if err := setLogDetail(appdata.LogDetailed, logf); err != nil {
		t.Fatal(err)
	}
	if !appdata.Detailed() || lines[len(lines)-1] != "log detail: detailed" {
		t.Fatalf("after Detailed: %v %q", appdata.Detailed(), lines)
	}
	lines = nil
	startLogSettings(logf) // as Commander starts again
	if len(lines) != 1 || lines[0] != "log detail: detailed" {
		t.Fatalf("a start at Detailed: %q", lines)
	}
	if err := setLogDetail(appdata.LogNormal, logf); err != nil {
		t.Fatal(err)
	}
	if appdata.Detailed() || lines[len(lines)-1] != "log detail: normal" {
		t.Fatalf("after Normal: %v %q", appdata.Detailed(), lines)
	}
	if err := setLogDetail("verbose", logf); err == nil {
		t.Fatal("an unknown level was saved")
	}

	if err := setLogLimit(16, logf); err != nil {
		t.Fatal(err)
	}
	if lines[len(lines)-1] != "maximum log size: 16 MB" {
		t.Fatalf("lines %q", lines)
	}
	if err := setLogLimit(200, logf); err == nil {
		t.Fatal("200 MB was saved")
	}
	if err := setLogNoLimit(true, logf); err != nil {
		t.Fatal(err)
	}
	if mb, none, _ := appdata.LoadLogLimit(); mb != 16 || !none || lines[len(lines)-1] != "maximum log size: no limit" {
		t.Fatalf("No limit: %d %v %q", mb, none, lines)
	}
	if err := setLogNoLimit(false, logf); err != nil {
		t.Fatal(err)
	}
	if lines[len(lines)-1] != "maximum log size: 16 MB" {
		t.Fatalf("lines %q", lines)
	}
}
