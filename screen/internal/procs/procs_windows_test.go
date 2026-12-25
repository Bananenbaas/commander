// SPDX-License-Identifier: GPL-2.0-or-later

//go:build windows

package procs

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestRunningOnlyNeedsTheNames(t *testing.T) {
	was := system
	t.Cleanup(func() { system = was })
	system.processes = func() ([]process, error) {
		return []process{{id: 4, name: "System"}, {id: 8, name: "made-up-game.exe"}}, nil
	}
	got, err := Running([]string{"Made-Up-Game.exe", "no-such-process-kb7.exe"})
	if err != nil || !got["Made-Up-Game.exe"] || got["no-such-process-kb7.exe"] {
		t.Errorf("got %v, %v", got, err)
	}
	system.processes = func() ([]process, error) { return nil, errors.New("no list") }
	if _, err := Running([]string{"Made-Up-Game.exe"}); err == nil {
		t.Error("a list that fails gave an answer")
	}
}

func TestRunningFindsSelf(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	name := filepath.Base(exe)
	got, err := Running([]string{name, "no-such-process-kb7.exe"})
	if err != nil {
		t.Fatal(err)
	}
	if !got[name] || got["no-such-process-kb7.exe"] {
		t.Fatalf("got %v", got)
	}
}
