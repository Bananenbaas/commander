// SPDX-License-Identifier: GPL-2.0-or-later

//go:build windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows/registry"

	"github.com/Bananenbaas/commander/screen/internal/appdata"
)

// useTestUninstallKey points setAppsListVersion at a scratch key under HKCU
// and removes it afterward.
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

func putInstallLocation(t *testing.T, path, dir string) {
	t.Helper()
	k, _, err := registry.CreateKey(registry.CURRENT_USER, path, registry.ALL_ACCESS)
	if err != nil {
		t.Fatal(err)
	}
	defer k.Close()
	if err := k.SetStringValue("InstallLocation", dir); err != nil {
		t.Fatal(err)
	}
}

func TestIsInstalled(t *testing.T) {
	path := useTestUninstallKey(t)
	exe := exeIn(t, true)
	if ok, err := isInstalled(exe); ok || err != nil {
		t.Errorf("without an entry: %v, %v", ok, err)
	}
	putInstallLocation(t, path, t.TempDir()+`\`)
	if ok, err := isInstalled(exe); ok || err != nil {
		t.Errorf("for another folder: %v, %v", ok, err)
	}
	putInstallLocation(t, path, "")
	if ok, err := isInstalled(exe); ok || err != nil {
		t.Errorf("without a folder: %v, %v", ok, err)
	}
	putInstallLocation(t, path, filepath.Dir(exe)+`\`)
	if ok, err := isInstalled(exe); !ok || err != nil {
		t.Errorf("installed: %v, %v", ok, err)
	}
	if ok, err := isInstalled(""); ok || err != nil {
		t.Errorf("without a program: %v, %v", ok, err)
	}
}

func TestInstalledWithConfigNextToItIsNotPortable(t *testing.T) {
	path := useTestUninstallKey(t)
	exe := exeIn(t, true)
	config := filepath.Join(filepath.Dir(exe), "config")
	saved := func() (string, error) { return config, nil }

	portable, err := portableStart(exe)
	if err != nil || portable != config {
		t.Fatalf("portable: %q, %v; want %q", portable, err, config)
	}
	putInstallLocation(t, path, filepath.Dir(exe)+`\`)
	portable, err = portableStart(exe)
	if err != nil || portable != "" {
		t.Fatalf("installed: %q, %v; want none", portable, err)
	}
	for _, args := range [][]string{nil, {config}, {config, "--updated-from", "v0.1.0"}} {
		st, err := parseStart(args, portable, saved)
		if err != nil || st.portable || st.dir != config {
			t.Errorf("parseStart(%q) = %+v, %v", args, st, err)
		}
	}
	st, err := parseStart([]string{"--window"}, portable, saved)
	if err != nil || !st.window || st.portable || st.dir != "" {
		t.Errorf("the window: %+v, %v", st, err)
	}
}

func TestInstalledThroughALink(t *testing.T) {
	path := useTestUninstallKey(t)
	exe := exeIn(t, true)
	link := filepath.Join(t.TempDir(), "link")
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, filepath.Dir(exe)).CombinedOutput(); err != nil {
		t.Skipf("cannot create a junction here (%v: %s); skipping", err, out)
	}
	putInstallLocation(t, path, link+`\`)
	if ok, err := isInstalled(exe); !ok || err != nil {
		t.Errorf("the entry names a link to the folder: %v, %v", ok, err)
	}
	putInstallLocation(t, path, filepath.Dir(exe)+`\`)
	if ok, err := isInstalled(filepath.Join(link, "commander.exe")); !ok || err != nil {
		t.Errorf("started through a link: %v, %v", ok, err)
	}
}

func TestTakeOverSettingsThroughALink(t *testing.T) {
	for _, linked := range []string{"the program", "the saved folder"} {
		t.Run(linked, func(t *testing.T) {
			useSettings(t)
			exe := exeIn(t, true)
			config := portableConfig(exe)
			file := filepath.Join(portableHome(config), "settings.toml")
			if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
				t.Fatal(err)
			}
			write(t, file, "theme = \"dark\"\n")
			link := filepath.Join(t.TempDir(), "link")
			if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, filepath.Dir(exe)).CombinedOutput(); err != nil {
				t.Skipf("cannot create a junction here (%v: %s); skipping", err, out)
			}
			dir := config
			if linked == "the program" {
				exe = filepath.Join(link, "commander.exe")
			} else {
				dir = filepath.Join(link, "config")
			}
			takeOverSettings(exe, "", t.Logf, dir)
			if got, err := appdata.LoadTheme(); err != nil || got != "dark" {
				t.Errorf("theme %q, %v; want dark", got, err)
			}
			if got, err := appdata.LoadFolder(); err != nil || got != dir {
				t.Errorf("folder %q, %v; want %q", got, err, dir)
			}
		})
	}
}

func TestUnreadableEntryIsLoggedAtSetup(t *testing.T) {
	useSettings(t)
	path := useTestUninstallKey(t)
	exe := exeIn(t, true)
	k, _, err := registry.CreateKey(registry.CURRENT_USER, path, registry.ALL_ACCESS)
	if err != nil {
		t.Fatal(err)
	}
	defer k.Close()
	if err := k.SetDWordValue("InstallLocation", 1); err != nil {
		t.Fatal(err)
	}
	portable, installedErr := portableStart(exe)
	if portable == "" || installedErr == nil {
		t.Fatalf("portableStart = %q, %v; want the folder and an error", portable, installedErr)
	}
	setupMain(nil, exe, portable, installedErr, nil)
	raw, err := os.ReadFile(appdata.LogPath())
	if err != nil || !strings.Contains(string(raw), "cannot tell whether Commander is installed or portable: "+installedErr.Error()) {
		t.Errorf("log: %v\n%s", err, raw)
	}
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
