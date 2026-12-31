// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/appdata"
	"github.com/Bananenbaas/commander/screen/internal/ownfiles"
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
		"procedure RemoveUpdateFiles":       {"RemoveDevicesFiles(Dir);", "'update_new'", "'update_old'", "RemoveUpdateNote(AddBackslash(Dir) + 'commander.exe.update');", "RemoveUpdateNote(AddBackslash(Dir) + 'commander.exe.update.tmp');"},
		"procedure RemovePrevious":          {"RemoveUpdateFiles(Dir);"},
		"procedure CurUninstallStepChanged": {"RemoveUpdateFiles(ExpandConstant('{app}'));"},
		"procedure RemoveNoted":             {"if SameDir(ExtractFileDir(Path), Dir) and FileExists(Path) and not DeleteFile(Path) then"},
		"procedure RemoveDevicesFiles": {
			"SettingValue('devices_files', V)", "Pos('|', S)", "Pos('*', Path)",
			"RemoveDevicesFile(Path, Sum, Dir);",
		},
		"procedure RemoveDevicesFile": {
			"if IsDevicesFile(Name) and SameDir(ExtractFileDir(Path), Dir) and FileExists(Path) and\n    (IsDownload or HasSum(Path, Sum)) then\n    RemoveNoted(Path, Dir);",
			"IsDownload := Copy(Name, Length(Name) - 3, 4) <> '.exe';",
		},
		"procedure RemoveUpdateNote": {`(Copy(Text, 1, Length(UPDATE_NOTE)) = UPDATE_NOTE) and not DeleteFile(Path)`},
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
	if n := strings.Count(iss, "DeleteFile("); n != 6 {
		t.Errorf("commander.iss deletes a file in %d places, want 6: CanSaveIn, SharesFiles, RemoveNoted, RemoveUpdateNote, RemovePrevious, RemovePreviousFile", n)
	}
	note, err := json.Marshal(ownfiles.Journal{})
	if start := `UPDATE_NOTE = '{"state":';`; err != nil || !strings.Contains(iss, start) || !strings.HasPrefix(string(note), `{"state":`) {
		t.Errorf("the Setup knows a note by %s, and Commander writes %s", start, note)
	}
}

func TestInstallerRemovesTheOldProgramBeforeItsOtherFiles(t *testing.T) {
	part := installerPart(t, "procedure RemovePrevious")
	program := strings.Index(part, "if not DeleteFile(AddBackslash(Dir) + 'commander.exe') then begin\n    Log(")
	if program < 0 || !strings.Contains(part[program:], "nothing else is removed');\n    Exit;\n  end;\n  RemoveUpdateFiles(Dir);") {
		t.Error("a move that can't remove the old commander.exe takes its other files")
	}
	if strings.Contains(part, "['commander.exe'") {
		t.Error("the old program is removed twice")
	}
}

func TestInstallerRefusesAFolderWithAnotherSecondFile(t *testing.T) {
	iss := installerFile(t, "commander.iss")
	for _, want := range []string{"#ifndef DevicesFile\n  #define DevicesFile \"\"\n#endif", "#ifndef DevicesSum\n  #define DevicesSum \"\"\n#endif"} {
		if !strings.Contains(iss, want) {
			t.Errorf("commander.iss lacks %s", want)
		}
	}
	other := installerPart(t, "function HasOtherDevicesFile")
	if !strings.Contains(other, "Path := AddBackslash(Dir) + '{#DevicesFile}';") || !strings.Contains(other, "Result := ('{#DevicesFile}' <> '') and FileExists(Path) and not HasSum(Path, '{#DevicesSum}');") {
		t.Errorf("HasOtherDevicesFile is%s", other)
	}
	if page := installerPart(t, "function ProgramFolderProblem"); !strings.Contains(page, "(not SameDir(Dir, PreviousDir) and (HasOurNames(Dir) or HasOtherDevicesFile(Dir)))") {
		t.Error("the page for the program folder accepts a folder with another commander-devices")
	}
	if before := installerPart(t, "function ProblemBeforeInstall"); !strings.Contains(before, "else if HasOtherDevicesFile(App) then\n    Result := FOLDER_CHANGED") {
		t.Error("another commander-devices that came after that page is written over")
	}
	sum := installerPart(t, "function HasSum")
	for _, want := range []string{"Result := False;", "Result := CompareText(GetSHA256OfFile(Path), Sum) = 0;", "except"} {
		if !strings.Contains(sum, want) {
			t.Errorf("HasSum lacks %s", want)
		}
	}
	workflow, err := os.ReadFile(filepath.Join("..", "..", "..", ".github", "workflows", "release.yml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"\"/DDevicesFile=$($devices[0].Name)\"", "\"/DDevicesSum=$sum\""} {
		if !strings.Contains(string(workflow), want) {
			t.Errorf("release.yml doesn't give the Setup %s", want)
		}
	}
}

func TestInstallerCanReadTheNotedSecondFiles(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	files := []appdata.DevicesFile{{Path: `D:\My games\commander-devices-0.5.0.exe`, Sum: sumOf(oldProgram)}, {Path: `C:\Commander\commander-devices-0.6.0.exe.new-7`}}
	if err := appdata.ChangeDevicesFiles(func([]appdata.DevicesFile) []appdata.DevicesFile { return files }); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(os.Getenv("APPDATA"), "Commander", "settings.toml"))
	if err != nil {
		t.Fatal(err)
	}
	top, _, _ := strings.Cut("\n"+string(raw), "\n[")
	want := "\ndevices_files = \"" + strings.ReplaceAll(files[0].Path+"*"+files[0].Sum+"|"+files[1].Path, `\`, `\\`) + "\"\n"
	if !strings.Contains(top+"\n", want) {
		t.Errorf("the settings hold\n%s\nwithout %s before the first table", raw, want)
	}
}
