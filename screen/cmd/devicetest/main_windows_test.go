// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/devicetest"
)

func TestTheReportNeverReplacesAFile(t *testing.T) {
	sys, err := realSystem()
	if err != nil {
		t.Fatal(err)
	}
	name := "devicetest-of-the-test.txt"
	w, err := sys.Report(name)
	if err != nil {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(filepath.Dir(exe), name)
	defer os.Remove(path)
	if _, err := w.Write([]byte("a line\n")); err != nil {
		t.Error(err)
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "a line\n" {
		t.Errorf("before closing: %q, %v", b, err)
	}
	if _, err := sys.Report(name); !errors.Is(err, os.ErrExist) {
		t.Errorf("a second report of the same name: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Error(err)
	}
}

func TestSummaryBeforeTheSavedLines(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "report")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	w := savedFile{f}
	if _, err := w.Write([]byte("details\n")); err != nil {
		t.Fatal(err)
	}
	if err := w.Prepend([]byte("summary\n")); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("end\n")); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(f.Name())
	if err != nil || string(b) != "summary\ndetails\nend\n" {
		t.Errorf("%s, %v", b, err)
	}
}

func TestPersonalNames(t *testing.T) {
	t.Setenv("USERNAME", "jane")
	t.Setenv("COMPUTERNAME", "JANE-PC")
	t.Setenv("USERPROFILE", `C:\Users\jane.doe`)
	names := personalNames()
	for _, want := range []string{"jane", "JANE-PC", "jane.doe"} {
		if !slices.Contains(names, want) {
			t.Errorf("%q misses %q", names, want)
		}
	}
}

func TestTheWordsOfAFullName(t *testing.T) {
	for name, want := range map[string][]string{
		"Jane Doe":              {"Jane", "Doe"},
		"Doe, Jane (Jo)":        {"Doe", "Jane"},
		"Anne-Marie de O'Neill": {"Anne-Marie", "O'Neill"},
		"Jane Green":            {"Jane"},
		"Z\u00f6e Li":           {"Z\u00f6e"},
		"":                      nil,
	} {
		if got := nameWords(name); !slices.Equal(got, want) {
			t.Errorf("%q: %q, want %q", name, got, want)
		}
	}
}

func TestHoldEnds(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	start := time.Now()
	hold(ctx)(time.Millisecond)
	cancel()
	hold(ctx)(time.Minute)
	if d := time.Since(start); d > 10*time.Second {
		t.Errorf("held for %v", d)
	}
}

func TestRunningPrograms(t *testing.T) {
	names, err := runningPrograms()
	if err != nil || len(names) == 0 {
		t.Errorf("%d programs, %v", len(names), err)
	}
}

func TestADeviceWithoutAnswersCanBeOpened(t *testing.T) {
	_, err := open(device.HIDCollection{Path: `\\?\nothing`, OutputLen: 353}, devicetest.Use{Output: true})
	if err == nil || strings.Contains(err.Error(), "0 byte input") {
		t.Errorf("%v", err)
	}
}

func TestOnlyWhatWasOpenedIsUsed(t *testing.T) {
	h, err := open(device.HIDCollection{Path: "nothing"}, devicetest.Use{})
	if err != nil {
		t.Fatal(err)
	}
	_, readErr := h.Read(time.Millisecond)
	_, countErr := h.(*handle).GetFeatureCount([]byte{1})
	for name, err := range map[string]error{
		"set feature": h.SetFeature([]byte{1}),
		"get feature": h.GetFeature([]byte{1}),
		"counted get": countErr,
		"write":       h.Write([]byte{1}),
		"read":        readErr,
		"flush":       h.Flush(),
	} {
		if !errors.Is(err, errNotOpened) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := h.Close(); err != nil {
		t.Error(err)
	}
}
