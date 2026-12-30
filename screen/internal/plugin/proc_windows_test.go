// SPDX-License-Identifier: GPL-2.0-or-later

package plugin

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"golang.org/x/sys/windows"
)

func watchChildren(t *testing.T, dir string, lg *logs) func() {
	t.Helper()
	files, err := os.ReadDir(dir)
	if err != nil {
		t.Error(err)
	}
	if len(files) != 2 {
		t.Errorf("found %d child records; log:\n%s", len(files), lg)
	}
	for _, file := range files {
		checkChildStopped(t, file.Name())
	}
	return func() {}
}

func checkChildStopped(t *testing.T, name string) {
	t.Helper()
	pid, err := strconv.ParseUint(name, 10, 32)
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err == windows.ERROR_INVALID_PARAMETER {
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(h)
	if result, err := windows.WaitForSingleObject(h, 10_000); err != nil || result != windows.WAIT_OBJECT_0 {
		t.Errorf("child %d still runs: %d, %v", pid, result, err)
	}
}

func TestSwitchOffStopsChild(t *testing.T) {
	dir := fakeDir(t, "withchild", true)
	m, lg := start(t, dir, Options{})
	waitFor(t, "the hello", lg, func() bool { _, err := m.Danger(gearOfFake); return err == nil })
	defer os.Remove(filepath.Join(pluginDir(dir), ManifestFile))
	if err := setOn(m, false, false); err != nil {
		t.Fatal(err)
	}
	files, err := os.ReadDir(filepath.Join(pluginDir(dir), DataFolder))
	if err != nil || len(files) != 1 {
		t.Fatal(files, err)
	}
	checkChildStopped(t, files[0].Name())
}

func ownProgram(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_BREAKAWAY_FROM_JOB}
}

func TestSwitchOffLeavesAProgramOfItsOwn(t *testing.T) {
	dir := fakeDir(t, "opensprogram", true)
	m, lg := start(t, dir, Options{})
	waitFor(t, "the hello", lg, func() bool { _, err := m.Danger(gearOfFake); return err == nil })
	files, err := os.ReadDir(filepath.Join(pluginDir(dir), DataFolder))
	if err != nil || len(files) != 1 {
		t.Fatal(files, err)
	}
	pid, err := strconv.ParseUint(files[0].Name(), 10, 32)
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(h)
	err = setOn(m, false, false)
	result, waitErr := windows.WaitForSingleObject(h, 0)
	if removeErr := os.Remove(filepath.Join(pluginDir(dir), ManifestFile)); removeErr != nil {
		t.Error(removeErr)
	}
	if err != nil || waitErr != nil || result != uint32(windows.WAIT_TIMEOUT) {
		t.Errorf("the program after the switch: %d, %v, %v", result, waitErr, err)
	}
	if result, err := windows.WaitForSingleObject(h, 30000); err != nil || result != windows.WAIT_OBJECT_0 {
		t.Errorf("the program at the end: %d, %v", result, err)
	}
}

func TestWindowsRefusals(t *testing.T) {
	for errno, want := range map[windows.Errno]string{
		windows.ERROR_ACCESS_DENIED:                         StatusRefused,
		windows.ERROR_VIRUS_INFECTED:                        StatusRefused,
		windows.ERROR_ELEVATION_REQUIRED:                    StatusRefused,
		windows.ERROR_ACCESS_DISABLED_NO_SAFER_UI_BY_POLICY: StatusRefused,
		windows.ERROR_ACCESS_DISABLED_BY_POLICY:             StatusRefused,
		windows.ERROR_BAD_EXE_FORMAT:                        "",
		windows.ERROR_EXE_MACHINE_TYPE_MISMATCH:             "",
		windows.ERROR_SHARING_VIOLATION:                     "",
	} {
		err := &os.PathError{Op: "fork/exec", Path: "p.exe", Err: errno}
		if got := startCause(err); got != want {
			t.Errorf("%d: %q, want %q", errno, got, want)
		}
	}
}

func TestRemovalWhileAFileIsHeld(t *testing.T) {
	m, store := fakeUpdate(t, true, true, "normal")
	waitFor(t, "running", &logs{}, func() bool { return info(m, "fake").Status == StatusRunning })
	save := filepath.Join(pluginDir(m.o.Dir), DataFolder, "save")
	f, err := OpenHeld(save)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	before := store.get("fake")
	if err := m.RemovePlugin(t.Context(), "fake"); err == nil || !strings.HasPrefix(err.Error(), "Could not remove. ") {
		t.Fatal(err)
	}
	if store.get("fake") != before || !info(m, "fake").On || read(t, save) != "mine" {
		t.Fatal("the locked plugin changed")
	}
	waitFor(t, "running again", &logs{}, func() bool { return info(m, "fake").Status == StatusRunning })
}
