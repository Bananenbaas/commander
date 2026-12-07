// SPDX-License-Identifier: GPL-2.0-or-later

package appdata

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
)

// TestLogDetailRoundTrip: "Log detail" is Normal until it is saved, comes
// back as saved, keeps the other settings and refuses an unknown level.
func TestLogDetailRoundTrip(t *testing.T) {
	roaming, _ := setDirs(t)
	if got, err := LoadLogDetail(); err != nil || got != LogNormal {
		t.Fatalf("LoadLogDetail = %q, %v; want normal", got, err)
	}
	if err := SaveTheme("dark"); err != nil {
		t.Fatal(err)
	}
	if err := SaveFollow("kb7"); err != nil {
		t.Fatal(err)
	}
	path, _ := settingsPath()
	if raw, _ := os.ReadFile(path); strings.Contains(string(raw), "log_detail") {
		t.Errorf("a settings file written before the choice names it:\n%s", raw)
	}
	for _, l := range []string{LogDetailed, LogNormal, LogDetailed} {
		if err := SaveLogDetail(l); err != nil {
			t.Fatalf("SaveLogDetail(%q): %v", l, err)
		}
		if got, err := LoadLogDetail(); err != nil || got != l {
			t.Fatalf("LoadLogDetail = %q, %v; want %q", got, err, l)
		}
	}
	if raw, _ := os.ReadFile(path); !strings.Contains(string(raw), `log_detail = "detailed"`) {
		t.Errorf("settings file lacks log_detail = \"detailed\":\n%s", raw)
	}
	if th, _ := LoadTheme(); th != "dark" {
		t.Errorf("theme = %q, want it kept", th)
	}
	if f, _ := LoadFollow(); f != "kb7" {
		t.Errorf("follow = %q, want it kept", f)
	}
	// Another setting saved later keeps the level.
	if err := SaveCheckUpdates(true); err != nil {
		t.Fatal(err)
	}
	if got, _ := LoadLogDetail(); got != LogDetailed {
		t.Errorf("LoadLogDetail = %q after saving another setting, want detailed", got)
	}
	if err := SaveLogDetail("verbose"); err == nil || !strings.Contains(err.Error(), "verbose") {
		t.Fatalf("SaveLogDetail(verbose) = %v, want an error naming the value", err)
	}
	if got, _ := LoadLogDetail(); got != LogDetailed {
		t.Errorf("an unknown level changed the setting to %q", got)
	}
	_ = roaming
}

// TestLogDetailOldSettings: a settings file written before the setting
// existed, or with a value Commander does not know, loads as Normal.
func TestLogDetailOldSettings(t *testing.T) {
	roaming, _ := setDirs(t)
	writeSettings(t, roaming, "folder = 'C:\\cfg'\ncheck_updates = true\ntheme = \"dark\"\n")
	if got, err := LoadLogDetail(); err != nil || got != LogNormal {
		t.Fatalf("an old settings file: %q, %v; want normal", got, err)
	}
	writeSettings(t, roaming, "theme = \"dark\"\nlog_detail = \"everything\"\n")
	if got, err := LoadLogDetail(); err != nil || got != LogNormal {
		t.Fatalf("an unknown value: %q, %v; want normal", got, err)
	}
}

// TestDetailf: detailed lines are written only while the level is Detailed
// and there is a writer; at Normal nothing is formatted.
func TestDetailf(t *testing.T) {
	var got []string
	SetDetailLog(func(format string, args ...any) { got = append(got, fmt.Sprintf(format, args...)) })
	t.Cleanup(func() { SetDetailLog(nil); SetLogDetail(LogNormal) })

	SetLogDetail(LogNormal)
	formatted := false
	Detailf("%v", stringer(func() string { formatted = true; return "x" }))
	if Detailed() || len(got) != 0 || formatted {
		t.Fatalf("at Normal: detailed %v, lines %q, formatted %v", Detailed(), got, formatted)
	}
	SetLogDetail(LogDetailed)
	Detailf("one %d", 1)
	if !Detailed() || len(got) != 1 || got[0] != "one 1" {
		t.Fatalf("at Detailed: %v %q", Detailed(), got)
	}
	SetLogDetail("verbose") // unknown: Normal
	Detailf("two")
	if Detailed() || len(got) != 1 {
		t.Fatalf("an unknown level writes: %q", got)
	}
	SetLogDetail(LogDetailed)
	SetDetailLog(nil)
	Detailf("three")
	if Detailed() || len(got) != 1 {
		t.Fatalf("without a writer: %v %q", Detailed(), got)
	}
}

// TestDetailfConcurrent: the level can change while other goroutines write
// (run with -race where cgo is there).
func TestDetailfConcurrent(t *testing.T) {
	var mu sync.Mutex
	n := 0
	SetDetailLog(func(string, ...any) { mu.Lock(); n++; mu.Unlock() })
	t.Cleanup(func() { SetDetailLog(nil); SetLogDetail(LogNormal) })
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				if j%50 == 0 {
					SetLogDetail([]string{LogNormal, LogDetailed}[(i+j)%2])
				}
				Detailf("line %d", j)
				_ = Detailed()
			}
		}(i)
	}
	wg.Wait()
}

type stringer func() string

func (s stringer) String() string { return s() }
