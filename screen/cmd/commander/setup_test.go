// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/appdata"
	"github.com/Bananenbaas/commander/screen/internal/autostart"
)

func TestParseSetup(t *testing.T) {
	on, off := true, false
	never := func() (string, error) {
		t.Error("the settings were read")
		return "", nil
	}
	good := []struct {
		args []string
		want setupArgs
	}{
		{[]string{"--setup", `D:\cfg`, "--start-with-windows", "on", "--check-updates", "off"},
			setupArgs{dir: `D:\cfg`, autostart: &on, checkUpdates: &off}},
		{[]string{"--check-updates", "on", "--setup", `D:\My config`, "--start-with-windows", "off"},
			setupArgs{dir: `D:\My config`, autostart: &off, checkUpdates: &on}},
		{[]string{"--setup", `D:\cfg`}, setupArgs{dir: `D:\cfg`}},
		{[]string{"--setup", `D:\cfg`, "--start-with-windows", "off", "--moved-from", `D:\Old folder`},
			setupArgs{dir: `D:\cfg`, autostart: &off, movedFrom: `D:\Old folder`}},
	}
	for _, c := range good {
		// The folder next to the program does not count for the installer.
		st, err := parseStart(c.args, `C:\portable\config`, never)
		if err != nil || st.setup == nil || st.portable || st.dir != "" {
			t.Errorf("parseStart(%q) = %+v, %v", c.args, st, err)
			continue
		}
		got := *st.setup
		if got.dir != c.want.dir || got.movedFrom != c.want.movedFrom || !sameChoice(got.autostart, c.want.autostart) || !sameChoice(got.checkUpdates, c.want.checkUpdates) {
			t.Errorf("parseStart(%q) setup = %+v, want %+v", c.args, got, c.want)
		}
	}
	for _, args := range [][]string{
		{"--setup"},
		{"--setup", ""},
		{"--setup", `D:\a`, "--setup", `D:\b`},
		{"--setup", `D:\a`, "--start-with-windows"},
		{"--setup", `D:\a`, "--start-with-windows", "yes"},
		{"--setup", `D:\a`, "--start-with-windows", "on", "--start-with-windows", "off"},
		{"--setup", `D:\a`, "--check-updates", "ON"},
		{"--setup", `D:\a`, `D:\b`},
		{"--setup", `D:\a`, "--window"},
		{"--setup", `D:\a`, "--moved-from"},
		{"--setup", `D:\a`, "--moved-from", ""},
		{"--setup", `D:\a`, "--moved-from", `D:\b`, "--moved-from", `D:\c`},
		{"--setup", `D:\a`, "--updated-from", "v0.1.0"},
		{"--start-with-windows", "on", "--setup"},
		{`D:\a`, "--setup", `D:\b`},
	} {
		if st, err := parseStart(args, "", never); !errors.Is(err, errBadSetup) {
			t.Errorf("parseStart(%q) = %+v, %v; want errBadSetup", args, st, err)
		}
	}
}

func sameChoice(a, b *bool) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// fakeRun stands in for the Run value: the program it names and the folder.
type fakeRun struct {
	exe, dir string
	set      bool
}

func (r *fakeRun) deps(t *testing.T, exe string) setupDeps {
	return setupDeps{
		exe:              exe,
		saveFolder:       appdata.SaveFolder,
		saveCheckUpdates: appdata.SaveCheckUpdates,
		enabled: func(e string) (bool, error) {
			return r.set && strings.EqualFold(r.exe, e), nil
		},
		enable: func(e, d string) error {
			r.exe, r.dir, r.set = e, d, true
			return nil
		},
		disable: func() error {
			r.exe, r.dir, r.set = "", "", false
			return nil
		},
		logf: t.Logf,
	}
}

// useSettings gives the test settings of its own, in %APPDATA%.
func useSettings(t *testing.T) string {
	t.Helper()
	roaming := t.TempDir()
	t.Setenv("APPDATA", roaming)
	t.Setenv("LOCALAPPDATA", t.TempDir())
	return filepath.Join(roaming, "Commander", "settings.toml")
}

// The setup switch writes the folder, the update check and the Run value,
// and makes a folder that is not there yet.
func TestRunSetupWritesWhatItShould(t *testing.T) {
	settings := useSettings(t)
	dir := filepath.Join(t.TempDir(), "Commander config")
	exe := filepath.Join(t.TempDir(), "commander.exe")
	on, off := true, false
	var r fakeRun
	if err := runSetup(setupArgs{dir: dir + string(filepath.Separator), autostart: &on, checkUpdates: &on}, r.deps(t, exe)); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		t.Fatalf("the folder was not made: %v", err)
	}
	if got, err := appdata.LoadFolder(); err != nil || got != dir {
		t.Errorf("folder = %q, %v; want %q", got, err, dir)
	}
	if got, err := appdata.LoadCheckUpdates(); err != nil || !got {
		t.Errorf("check_updates = %v, %v; want on", got, err)
	}
	if !r.set || r.exe != exe || r.dir != dir {
		t.Errorf("Run value %+v, want %s with %s", r, exe, dir)
	}
	raw, err := os.ReadFile(settings)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("settings:\n%s", raw)

	// Off removes the Run value of this program and saves the update check
	// off; the folder stays as it is.
	if err := runSetup(setupArgs{dir: dir, autostart: &off, checkUpdates: &off}, r.deps(t, exe)); err != nil {
		t.Fatal(err)
	}
	if r.set {
		t.Errorf("Run value still there: %+v", r)
	}
	if got, _ := appdata.LoadCheckUpdates(); got {
		t.Error("check_updates still on")
	}
}

// Off leaves the Run value of another Commander, such as a bare exe the
// user used before installing, alone.
func TestRunSetupOffLeavesAnotherProgram(t *testing.T) {
	useSettings(t)
	dir := t.TempDir()
	other := filepath.Join(t.TempDir(), "commander-windows-amd64.exe")
	r := fakeRun{exe: other, dir: `D:\old`, set: true}
	off := false
	if err := runSetup(setupArgs{dir: dir, autostart: &off}, r.deps(t, filepath.Join(t.TempDir(), "commander.exe"))); err != nil {
		t.Fatal(err)
	}
	if !r.set || r.exe != other || r.dir != `D:\old` {
		t.Errorf("Run value of another program changed: %+v", r)
	}
	// On moves it to the installed program.
	on := true
	installed := filepath.Join(t.TempDir(), "commander.exe")
	if err := runSetup(setupArgs{dir: dir, autostart: &on}, r.deps(t, installed)); err != nil {
		t.Fatal(err)
	}
	if !r.set || r.exe != installed || r.dir != dir {
		t.Errorf("Run value %+v, want the installed program", r)
	}
}

func TestRunSetupInAnotherFolderThanBefore(t *testing.T) {
	useSettings(t)
	dir := t.TempDir()
	old := t.TempDir()
	oldExe := filepath.Join(old, "commander.exe")
	exe := filepath.Join(t.TempDir(), "commander.exe")
	on, off := true, false

	r := fakeRun{exe: oldExe, dir: dir, set: true}
	if err := runSetup(setupArgs{dir: dir, autostart: &off, movedFrom: old + `\`}, r.deps(t, exe)); err != nil {
		t.Fatal(err)
	}
	if r.set {
		t.Errorf("off: Windows still starts %s", r.exe)
	}

	r = fakeRun{exe: oldExe, dir: dir, set: true}
	if err := runSetup(setupArgs{dir: dir, autostart: &on, movedFrom: old}, r.deps(t, exe)); err != nil {
		t.Fatal(err)
	}
	if !r.set || r.exe != exe {
		t.Errorf("on: Run value %+v, want %s", r, exe)
	}

	bare := filepath.Join(t.TempDir(), "commander-windows-amd64.exe")
	r = fakeRun{exe: bare, dir: dir, set: true}
	if err := runSetup(setupArgs{dir: dir, autostart: &off, movedFrom: old}, r.deps(t, exe)); err != nil {
		t.Fatal(err)
	}
	if !r.set || r.exe != bare {
		t.Errorf("off: Run value of another program changed: %+v", r)
	}
}

// Choices that were not given are left as they are.
func TestRunSetupLeavesWhatIsNotGiven(t *testing.T) {
	useSettings(t)
	if err := appdata.SaveCheckUpdates(true); err != nil {
		t.Fatal(err)
	}
	r := fakeRun{exe: `C:\x\commander.exe`, dir: `D:\x`, set: true}
	dir := t.TempDir()
	if err := runSetup(setupArgs{dir: dir}, r.deps(t, `C:\x\commander.exe`)); err != nil {
		t.Fatal(err)
	}
	if got, _ := appdata.LoadCheckUpdates(); !got {
		t.Error("check_updates changed")
	}
	if r.dir != `D:\x` {
		t.Errorf("Run value changed: %+v", r)
	}
	if got, _ := appdata.LoadFolder(); got != dir {
		t.Errorf("folder = %q, want %q", got, dir)
	}
}

// A relative folder is refused before anything is written; a step that
// fails does not keep the others from being tried.
func TestRunSetupErrors(t *testing.T) {
	settings := useSettings(t)
	var r fakeRun
	on := true
	if err := runSetup(setupArgs{dir: "relative", autostart: &on, checkUpdates: &on}, r.deps(t, "")); err == nil {
		t.Fatal("a relative folder was taken")
	}
	if _, err := os.Stat(settings); !os.IsNotExist(err) || r.set {
		t.Fatalf("something was written for a relative folder: %v, %+v", err, r)
	}
	d := r.deps(t, "")
	err := runSetup(setupArgs{dir: t.TempDir(), autostart: &on, checkUpdates: &on}, d)
	if !errors.Is(err, errNoExe) {
		t.Fatalf("without the program: %v, want errNoExe", err)
	}
	if got, _ := appdata.LoadCheckUpdates(); !got {
		t.Error("the update check was not saved next to the failing step")
	}
}

// The Run value the setup switch writes starts the program on the folder.
func TestSetupRunValue(t *testing.T) {
	exe := `C:\Users\p\AppData\Local\Programs\Commander\commander.exe`
	dir := `D:\Bananenbaas\kb7-commander-sc`
	got, gotDir, ok := autostart.Parse(autostart.Command(exe, dir))
	if !ok || got != exe || gotDir != dir {
		t.Errorf("Run value parses as %q, %q, %v", got, gotDir, ok)
	}
}
