// SPDX-License-Identifier: GPL-2.0-or-later

package plugin

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

func watchChildren(t *testing.T, dir string, lg *logs) func() {
	t.Helper()
	files, err := os.ReadDir(dir)
	if err != nil {
		t.Error(err)
	}
	var children []windows.Handle
	for _, file := range files {
		pid, err := strconv.ParseUint(file.Name(), 10, 32)
		if err != nil {
			t.Error(err)
			continue
		}
		h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
		if err != nil {
			t.Errorf("opening child %d: %v", pid, err)
			continue
		}
		children = append(children, h)
	}
	return func() {
		if len(children) != 2 {
			t.Errorf("found %d running children, want 2; log:\n%s", len(children), lg)
		}
		for _, h := range children {
			result, err := windows.WaitForSingleObject(h, 30000)
			windows.CloseHandle(h)
			if err != nil || result != windows.WAIT_OBJECT_0 {
				t.Errorf("waiting for the plugin's child: %d, %v", result, err)
			}
		}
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
