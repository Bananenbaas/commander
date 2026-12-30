// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/appdata"
	"github.com/Bananenbaas/commander/screen/internal/update"
)

func installerPart(t *testing.T, head string) string {
	t.Helper()
	_, part, ok := strings.Cut(installerFile(t, "commander.iss"), "\n"+head+"(")
	if !ok {
		t.Fatalf("commander.iss has no %s", head)
	}
	part, _, _ = strings.Cut(part, "\nend;")
	return part
}

func TestInstallerBringsTheSecondFileFirst(t *testing.T) {
	iss := installerFile(t, "commander.iss")
	second := strings.Index(iss, "Source: \"{#SourceDir}\\commander-devices-*.exe\"; DestDir: \"{app}\"; Flags: ignoreversion\n")
	first := strings.Index(iss, "Source: \"{#SourceDir}\\commander-windows-amd64.exe\"")
	if second < 0 || first < second {
		t.Error("a Setup that breaks off can leave a new commander.exe without its commander-devices")
	}
	if strings.Contains(installerPart(t, "function HasOurNames"), "commander-devices") {
		t.Error("a commander-devices that stayed behind makes the Setup refuse the default folder")
	}
}

func TestInstallerRemovesTheNotedSecondFiles(t *testing.T) {
	for head, wants := range map[string][]string{
		"procedure RemoveUpdateFiles":       {"RemoveDevicesFiles(Dir);", "'update_new'", "'update_old'"},
		"procedure RemovePrevious":          {"RemoveUpdateFiles(Dir);"},
		"procedure CurUninstallStepChanged": {"RemoveUpdateFiles(ExpandConstant('{app}'));"},
		"procedure RemoveNoted":             {"if SameDir(ExtractFileDir(Path), Dir) and FileExists(Path) and not DeleteFile(Path) then"},
		"procedure RemoveDevicesFiles": {
			"SettingValue('devices_files', V)", "Pos('|', S)",
			"if IsDevicesFile(ExtractFileName(Path)) then\n      RemoveNoted(Path, Dir);",
		},
	} {
		part := installerPart(t, head)
		for _, want := range wants {
			if !strings.Contains(part, want) {
				t.Errorf("%s lacks %s", head, want)
			}
		}
	}
	iss := installerFile(t, "commander.iss")
	if !strings.Contains(iss, "DEVICES_PREFIX = 'commander-devices-';") || !update.IsSecondName("commander-devices-0.5.0.exe") {
		t.Error("the Setup looks for another name than the updater")
	}
	if n := strings.Count(iss, "DeleteFile("); n != 4 {
		t.Errorf("commander.iss deletes a file in %d places, want 4: CanSaveIn, SharesFiles, RemoveNoted, RemovePreviousFile", n)
	}
}

func TestInstallerCanReadTheNotedSecondFiles(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	files := []string{`D:\My games\commander-devices-0.5.0.exe`, `C:\Commander\commander-devices-0.6.0.exe.new`}
	if err := appdata.ChangeDevicesFiles(func([]string) []string { return files }); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(os.Getenv("APPDATA"), "Commander", "settings.toml"))
	if err != nil {
		t.Fatal(err)
	}
	top, _, _ := strings.Cut("\n"+string(raw), "\n[")
	want := "\ndevices_files = \"" + strings.ReplaceAll(strings.Join(files, "|"), `\`, `\\`) + "\"\n"
	if !strings.Contains(top+"\n", want) {
		t.Errorf("the settings hold\n%s\nwithout %s before the first table", raw, want)
	}
}
