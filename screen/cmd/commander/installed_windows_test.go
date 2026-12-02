// SPDX-License-Identifier: GPL-2.0-or-later

//go:build windows

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/windows/registry"
)

// useTestUninstallKey points setAppsListVersion at a scratch key under HKCU
// and removes it afterwards.
func useTestUninstallKey(t *testing.T) string {
	t.Helper()
	path := fmt.Sprintf(`Software\Commander-uninstall-test-%d-%d`, os.Getpid(), time.Now().UnixNano())
	old := uninstallKey
	uninstallKey = path
	t.Cleanup(func() {
		uninstallKey = old
		registry.DeleteKey(registry.CURRENT_USER, path)
	})
	return path
}

func TestSetAppsListVersion(t *testing.T) {
	path := useTestUninstallKey(t)
	app := filepath.Join(t.TempDir(), "Commander")
	exe := filepath.Join(app, "commander.exe")

	// No entry: a portable or bare Commander.
	if ok, err := setAppsListVersion(exe, "v0.2.0"); ok || err != nil {
		t.Fatalf("without an entry: %v, %v", ok, err)
	}
	k, _, err := registry.CreateKey(registry.CURRENT_USER, path, registry.ALL_ACCESS)
	if err != nil {
		t.Fatal(err)
	}
	defer k.Close()
	if err := k.SetStringValue("DisplayVersion", "0.2.0-beta.1"); err != nil {
		t.Fatal(err)
	}
	// An entry without InstallLocation, or for another folder, is not this
	// program's.
	if ok, err := setAppsListVersion(exe, "v0.2.0"); ok || err != nil {
		t.Fatalf("without InstallLocation: %v, %v", ok, err)
	}
	if err := k.SetStringValue("InstallLocation", filepath.Join(t.TempDir(), "Other")+`\`); err != nil {
		t.Fatal(err)
	}
	if ok, err := setAppsListVersion(exe, "v0.2.0"); ok || err != nil {
		t.Fatalf("for another folder: %v, %v", ok, err)
	}
	if v, _, _ := k.GetStringValue("DisplayVersion"); v != "0.2.0-beta.1" {
		t.Fatalf("DisplayVersion = %q, want it unchanged", v)
	}
	// Inno Setup writes the folder with a backslash at the end.
	if err := k.SetStringValue("InstallLocation", app+`\`); err != nil {
		t.Fatal(err)
	}
	if ok, err := setAppsListVersion(exe, "v0.2.0-beta.2"); !ok || err != nil {
		t.Fatalf("installed: %v, %v", ok, err)
	}
	if v, _, _ := k.GetStringValue("DisplayVersion"); v != "0.2.0-beta.2" {
		t.Errorf("DisplayVersion = %q, want 0.2.0-beta.2", v)
	}
}
