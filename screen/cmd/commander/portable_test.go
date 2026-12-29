// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/appdata"
	"github.com/Bananenbaas/commander/screen/internal/module"
)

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

func TestParseStartPortable(t *testing.T) {
	exe := exeIn(t, true)
	config := portableConfig(exe)
	other := t.TempDir()
	never := func() (string, error) {
		t.Error("the settings were read")
		return "", errors.New("read")
	}
	saved := func() (string, error) { return other, nil }

	st, err := parseStart(nil, config, never)
	if err != nil || !st.portable || st.dir != config || st.fromArg {
		t.Errorf("no argument: %+v, %v", st, err)
	}
	for _, arg := range []string{config, config + string(filepath.Separator), strings.ToUpper(config)} {
		st, err = parseStart([]string{arg, "--updated-from", "v0.1.0"}, config, never)
		if err != nil || !st.portable || st.dir != config || !st.fromArg || st.updatedFrom != "v0.1.0" {
			t.Errorf("argument %q: %+v, %v", arg, st, err)
		}
	}
	st, err = parseStart([]string{other}, config, never)
	if err != nil || st.portable || st.dir != other || !st.fromArg {
		t.Errorf("other folder: %+v, %v", st, err)
	}
	st, err = parseStart([]string{"--window"}, config, never)
	if err != nil || !st.window || !st.portable || st.dir != config {
		t.Errorf("window: %+v, %v", st, err)
	}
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

func TestTakeOverSettings(t *testing.T) {
	useSettings(t)
	exe := exeIn(t, true)
	config := portableConfig(exe)
	file := filepath.Join(portableHome(config), "settings.toml")
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("theme = \"dark\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	theme := func() string {
		t.Helper()
		got, err := appdata.LoadTheme()
		if err != nil {
			t.Fatal(err)
		}
		return got
	}

	takeOverSettings(exe, config, t.Logf, config)
	if got := theme(); got != "system" {
		t.Errorf("a portable Commander: theme %q, want system", got)
	}
	takeOverSettings(exe, "", t.Logf, "", t.TempDir())
	if got := theme(); got != "system" {
		t.Errorf("settings in another folder: theme %q, want system", got)
	}
	takeOverSettings("", "", t.Logf, config)
	if got := theme(); got != "system" {
		t.Errorf("without a program: theme %q, want system", got)
	}
	takeOverSettings(exe, "", t.Logf, t.TempDir(), strings.ToUpper(config))
	if got := theme(); got != "dark" {
		t.Errorf("installed with its settings in config: theme %q, want dark", got)
	}
	if got, err := appdata.LoadFolder(); err != nil || got != strings.ToUpper(config) {
		t.Errorf("folder %q, %v; want %q as it was given", got, err, strings.ToUpper(config))
	}
}

func TestTakeOverSettingsChecksDevices(t *testing.T) {
	useSettings(t)
	exe := exeIn(t, true)
	config := portableConfig(exe)
	file := filepath.Join(portableHome(config), "settings.toml")
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	long := strings.Repeat("x", module.MaxName+1)
	text := "battery_tray = \"g703\"\n[devices]\noff = [\"evil\", \"motherboard\"]\norder = [\"evil\", \"g703\", \"kb7\", \"g703\"]\n" +
		"names = { evil = \"Evil\", kb7 = \"" + long + "\", g703 = \"a\\nb\", displaypad = \" Pad \" }\n"
	if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	takeOverSettings(exe, "", t.Logf, config)
	off, names, order, err := appdata.LoadDevices()
	if err != nil || !slices.Equal(off, []string{"motherboard"}) || !maps.Equal(names, map[string]string{"displaypad": "Pad"}) {
		t.Errorf("devices off %q, names %q, %v", off, names, err)
	}
	if !slices.Equal(order, []string{"g703", "kb7"}) {
		t.Errorf("order %q", order)
	}
	if got, err := appdata.LoadBatteryTray(); err != nil || got != "g703" {
		t.Errorf("battery %q, %v; want g703", got, err)
	}
}

func TestTakeOverAtSetupAfterAMove(t *testing.T) {
	useSettings(t)
	old := exeIn(t, true)
	config := portableConfig(old)
	file := filepath.Join(portableHome(config), "settings.toml")
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("theme = \"dark\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(old); err != nil {
		t.Fatal(err)
	}
	if err := appdata.SaveFolder(config); err != nil {
		t.Fatal(err)
	}
	sa := setupArgs{dir: t.TempDir(), movedFrom: filepath.Dir(old) + string(filepath.Separator)}
	if err := takeOverAtSetup(sa, exeIn(t, false), "", t.Logf); err != nil {
		t.Error(err)
	}
	if got, err := appdata.LoadTheme(); err != nil || got != "dark" {
		t.Errorf("theme %q, %v; want dark", got, err)
	}
	if err := takeOverAtSetup(sa, exeIn(t, false), "", t.Logf); err != nil {
		t.Errorf("with nothing left to take over: %v", err)
	}
	if err := os.WriteFile(file, []byte("theme = \n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := appdata.SaveFolder(config); err != nil {
		t.Fatal(err)
	}
	if err := takeOverAtSetup(sa, exeIn(t, false), "", t.Logf); err == nil {
		t.Error("settings that can't be read count as taken over")
	}
}

func TestTheSetupHearsWhatFailed(t *testing.T) {
	bad := errors.New("no")
	for _, c := range []struct {
		choices, preferences error
		want                 int
	}{{nil, nil, 0}, {bad, nil, 1}, {bad, bad, 1}, {nil, bad, setupLostPreferences}} {
		if got := setupCode(c.choices, c.preferences); got != c.want {
			t.Errorf("setupCode(%v, %v) = %d, want %d", c.choices, c.preferences, got, c.want)
		}
	}
	if want := fmt.Sprintf("LOST_PREFERENCES = %d;", setupLostPreferences); !strings.Contains(installerFile(t, "commander.iss"), want) {
		t.Errorf("commander.iss lacks %s", want)
	}
}
