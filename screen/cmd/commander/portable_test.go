// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// exeIn makes a folder with an empty commander.exe, and config next to it
// when withConfig is set, and returns the program's path.
func exeIn(t *testing.T, withConfig bool) string {
	t.Helper()
	dir := t.TempDir()
	exe := filepath.Join(dir, "commander.exe")
	if err := os.WriteFile(exe, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	if withConfig {
		if err := os.Mkdir(filepath.Join(dir, "config"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return exe
}

func TestPortableConfig(t *testing.T) {
	exe := exeIn(t, true)
	if got, want := portableConfig(exe), filepath.Join(filepath.Dir(exe), "config"); got != want {
		t.Errorf("with config: %q, want %q", got, want)
	}
	if got := portableConfig(exeIn(t, false)); got != "" {
		t.Errorf("without config: %q, want none", got)
	}
	if got := portableConfig(""); got != "" {
		t.Errorf("without a program: %q, want none", got)
	}
	// A file named config is not the folder.
	exe = exeIn(t, false)
	if err := os.WriteFile(filepath.Join(filepath.Dir(exe), "config"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if got := portableConfig(exe); got != "" {
		t.Errorf("with a file named config: %q, want none", got)
	}
}

func TestPortableHome(t *testing.T) {
	config := filepath.Join(t.TempDir(), "config")
	if got, want := portableHome(config), filepath.Join(config, "commander"); got != want {
		t.Errorf("portableHome = %q, want %q", got, want)
	}
}

// The order of parseStart: --window, a folder argument, config next to the
// program, the settings.
func TestParseStartPortable(t *testing.T) {
	exe := exeIn(t, true)
	config := portableConfig(exe)
	other := t.TempDir()
	never := func() (string, error) {
		t.Error("the settings were read")
		return "", errors.New("read")
	}
	saved := func() (string, error) { return other, nil }

	// No argument: the folder next to the program, without the settings.
	st, err := parseStart(nil, config, never)
	if err != nil || !st.portable || st.dir != config || st.fromArg {
		t.Errorf("no argument: %+v, %v", st, err)
	}
	// After an update the restart names config itself: still portable, and
	// the folder is the one found next to the program.
	for _, arg := range []string{config, config + string(filepath.Separator), strings.ToUpper(config)} {
		st, err = parseStart([]string{arg, "--updated-from", "v0.1.0"}, config, never)
		if err != nil || !st.portable || st.dir != config || !st.fromArg || st.updatedFrom != "v0.1.0" {
			t.Errorf("argument %q: %+v, %v", arg, st, err)
		}
	}
	// A folder argument for another folder wins and is not portable.
	st, err = parseStart([]string{other}, config, never)
	if err != nil || st.portable || st.dir != other || !st.fromArg {
		t.Errorf("other folder: %+v, %v", st, err)
	}
	// The window finds config the same way.
	st, err = parseStart([]string{"--window"}, config, never)
	if err != nil || !st.window || !st.portable || st.dir != config {
		t.Errorf("window: %+v, %v", st, err)
	}
	// Without config next to the program nothing changes.
	st, err = parseStart(nil, "", saved)
	if err != nil || st.portable || st.dir != other {
		t.Errorf("not portable: %+v, %v", st, err)
	}
	st, err = parseStart([]string{"--window"}, "", never)
	if err != nil || !st.window || st.portable || st.dir != "" {
		t.Errorf("window, not portable: %+v, %v", st, err)
	}
}

func TestSamePath(t *testing.T) {
	dir := t.TempDir()
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{dir, dir, true},
		{dir, dir + string(filepath.Separator), true},
		{dir, strings.ToUpper(dir), true},
		{dir, filepath.Join(dir, "x", ".."), true},
		{dir, filepath.Join(dir, "x"), false},
	} {
		if got := samePath(c.a, c.b); got != c.want {
			t.Errorf("samePath(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}
