// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func installerFile(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "installer", name))
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(b), "\r\n", "\n")
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

const privacyStatement = "Commander contacts two services on its own: GitHub, to check for a new version of Commander, and, if you use a KB7, Turtle Beach's public list of KB7 updates. " +
	"In the Setup, \"Check for updates automatically\" is selected the first time you install Commander. " +
	"You can turn it off in Settings at any time. " +
	"With the portable zip or the single .exe file, the check is off until you turn it on in Settings or the system tray menu. " +
	"\"Check for device updates automatically\" in Settings turns the KB7 check on or off; until you choose, it follows the other one. " +
	"Each check runs once a day; the KB7 check tries again after an hour when it fails. " +
	"The requests contain only Commander's name, and for GitHub its version. " +
	"Commander doesn't send usage data or crash reports. " +
	"Commander fetches the plugin list when you select Check now for plugins in Settings or on Updates, or select Install or Update for a plugin. " +
	"If you turn on automatic plugin updates, Commander also checks the list daily and again before each download. " +
	"The setting is off at first. " +
	"GitHub Actions builds every download of this release from the public source code."

func TestInstallerScript(t *testing.T) {
	iss := installerFile(t, "commander.iss")
	for _, want := range []string{
		"AppId=Bananenbaas.Commander\n",
		"PrivilegesRequired=lowest\n",
		"DefaultDirName={autopf}\\Commander\n",
		"DisableDirPage=no\n",
		"UsePreviousAppDir=yes\n",
		"DirExistsWarning=no\n",
		"AppMutex=Commander-KB7\n",
		"CloseApplications=no\n",
		"UninstallDisplayName=Commander\n",
		"AppPublisher=Bananenbaas\n",
		`DestName: "commander.exe"`,
		`Name: "{autoprograms}\Commander"`,
		"Params := '--setup ' + QuoteArg(",
		"' --start-with-windows ' + OnOff(AutostartBox.Checked)",
		"' --check-updates ' + OnOff(UpdatesBox.Checked)",
		"Params := Params + ' --moved-from ' + QuoteArg(PreviousDir);",
		"Result := 'on'",
		"Result := 'off'",
		"SetupWindowTitle=Install %1\n",
		"WizardInfoBefore=Before you install\n",
		"InfoBeforeLabel=What Commander does with your data.\n",
		"WizardSelectDir=Program folder\n",
		"SelectDirDesc=Where Commander will be installed.\n",
		"SelectDirLabel3=Commander will be installed in this folder. If the folder doesn't exist, it will be created.\n",
		"SelectDirBrowseLabel=Commander updates itself in this folder, so choose one where you can save files.\n",
		"'There''s already a commander.exe in ' + Dir + '. Choose another folder.'",
		"if HasOtherCommander(Dir) then",
		"SameDir(Dir, ExpandConstant('{commonappdata}'))",
		"'Commander needs a folder of its own, and ' + Dir + ' is used for other things. Choose another folder.'",
		"'Commander keeps its settings in ' + DefaultFolder + '. Choose another folder for the program.'",
		"'Commander keeps its settings in ' + ExpandConstant('{userappdata}\\Commander') + '. Choose another folder for the program.'",
		"'Commander keeps its logs in ' + ExpandConstant('{localappdata}\\Commander') + '. Choose another folder for the program.'",
		"'Commander can''t save files in ' + Dir + '. Choose another folder.'",
		"'The configuration folder can''t be the program folder, ' + App + ', or contain it. Choose another folder.'",
		"'Commander will be moved from ' + PreviousDir + ' to ' + ExpandConstant('{app}') + '. Your settings are kept.'",
		"'Commander is now installed in ' + ExpandConstant('{app}') + '.'",
		"'The old program is still there: ' + PreviousExe + '. When the new one works, you can delete the old one.'",
		"'Could not save all your choices. Run the Setup again and set the configuration folder, Start with Windows, and the update check once more.'",
		"'Could not keep some of your settings, such as the theme and device names. Set them again in Commander.'",
		"'The Setup can''t check who can change files in ' + Dir + '. If people with another account on this PC can, they could replace Commander with another program.'",
		"'Use this folder for Commander?'",
		"'People with another account on this PC can change files in ' + Dir + '. They could replace Commander with another program.'",
		"['Use this folder', 'Choose another folder']",
		"FOLDER_CHANGED = 'The program folder changed since you chose it. Go back and choose it again.';",
		"'Configuration folder'",
		"'Where Commander keeps your buttons, pictures, and settings.'",
		"'If this folder doesn''t exist, the Setup creates it. If it already has your Commander settings, they''re kept. '",
		"'Commander moves files from an older version into new subfolders. Before that, it saves a copy in a subfolder named backup. Your other files stay where they are.'",
		"'Start with Windows'",
		"'Start Commander when I sign in to Windows'",
		"'You can change this later in Commander''s Settings.'",
		"WizardReady=Ready to install\n",
		"'Commander will be installed in '",
		"FinishedHeadingLabel=[name] is installed\n",
		`Description: "Start Commander now"`,
		"'Stop installing Commander?', 'Nothing has been installed yet.'",
		"['Stop', 'Continue']",
		"SetupAppRunningError=Commander is running. Quit it from its icon in the system tray, then choose OK.\n",
		"UninstallAppRunningError=Commander is running. Quit it from its icon in the system tray, then choose OK.\n",
		"'Could not create the folder ' + Dir + '. Choose another folder.'",
		"ConfirmUninstall=Uninstall Commander? This removes the program and its shortcut. Commander will no longer start with Windows.\n",
		"'Also delete your configuration folder?'",
		"' has your buttons, your pictures, and the saved default settings of your devices. If you delete it, it goes to the Recycle Bin.'",
		"'Delete folder'",
		"'Keep folder'",
		"'Also delete Commander''s settings and logs'",
		"OwnBox.Checked := False;",
		"Form.ActiveControl := KeepButton;",
		"UninstalledAll=Commander has been uninstalled.\n",
	} {
		if !strings.Contains(iss, want) {
			t.Errorf("commander.iss lacks %s", want)
		}
	}
	if strings.Contains(iss, "or ForceDirectories(Dir)) then") || !strings.Contains(iss, "not MakeConfigFolder(Dir, App) then") {
		t.Error("a configuration folder in a new program folder makes that one without its rights")
	}
	for _, own := range []string{"{userappdata}", "{localappdata}"} {
		if !strings.Contains(iss, "RecycleExcept(ExpandConstant('"+own+`\Commander'), KeptFolder);`) || strings.Contains(iss, "Recycle(ExpandConstant('"+own) {
			t.Errorf("the uninstaller can delete a kept configuration folder in %s", own)
		}
	}
	for _, no := range []string{"[InstallDelete]", "[UninstallDelete]"} {
		if strings.Contains(iss, no) {
			t.Errorf("commander.iss has %s, which deletes files whoever made them", no)
		}
	}
	for _, file := range []string{"LICENSE.txt", "OFL-*.txt", "THIRD-PARTY-NOTICES.txt"} {
		if !strings.Contains(iss, "Source: \"{#SourceDir}\\"+file+"\"") || !strings.Contains(iss, "HasFile(Dir, '"+file+"')") {
			t.Errorf("commander.iss doesn't both install %s and refuse a folder that has one", file)
		}
	}
	if n := strings.Count(iss, `{autopf}\Commander`); n != 2 {
		t.Errorf("commander.iss names the default program folder %d times, want 2: DefaultDirName and KnownDir", n)
	}
	if !strings.Contains(iss, "FolderPage := CreateInputDirPage(wpSelectDir,") {
		t.Error("the configuration folder's page doesn't follow the program folder's")
	}
	moved, err := parseSetup([]string{"--setup", `D:\My config`, "--start-with-windows", "off", "--check-updates", "on", "--moved-from", `D:\Old folder`})
	if err != nil || moved.movedFrom != `D:\Old folder` {
		t.Errorf("parseSetup after a move = %+v, %v", moved, err)
	}
	sa, err := parseSetup([]string{"--setup", `D:\My config`, "--start-with-windows", "on", "--check-updates", "off"})
	if err != nil || sa.dir != `D:\My config` || sa.autostart == nil || !*sa.autostart || sa.checkUpdates == nil || *sa.checkUpdates {
		t.Errorf("parseSetup of the installer's arguments = %+v, %v", sa, err)
	}
}

func TestInstallerRemovesTheOldProgramLast(t *testing.T) {
	iss := installerFile(t, "commander.iss")
	if strings.Contains(iss, "/VERYSILENT") {
		t.Error("the Setup runs the old uninstaller, which also removes the new shortcut and apps list entry")
	}
	step := iss[strings.Index(iss, "procedure CurStepChanged("):]
	ran, removed := strings.Index(step, "Exec(ExpandConstant('{app}\\commander.exe')"), strings.Index(step, "RemovePrevious")
	if ran < 0 || removed < ran {
		t.Error("the old program goes before the new one has run")
	}
	workflow, err := os.ReadFile(filepath.Join("..", "..", "..", ".github", "workflows", "release.yml"))
	if err != nil {
		t.Fatal(err)
	}
	fonts := regexp.MustCompile(`\.\./dist/(OFL-\w+\.txt)`).FindAllStringSubmatch(string(workflow), -1)
	if len(fonts) == 0 {
		t.Fatal("release.yml names no OFL license")
	}
	for _, font := range fonts {
		if !strings.Contains(iss, "'"+font[1]+"'") {
			t.Errorf("after a move %s stays in the old folder", font[1])
		}
	}
}

func TestInstallerTellsWhenTheChoicesAreNotSaved(t *testing.T) {
	iss := installerFile(t, "commander.iss")
	step := iss[strings.Index(iss, "procedure CurStepChanged("):]
	step = step[:strings.Index(step, "\nend;")]
	if strings.Contains(step, "if not Moved then\n    Exit;") {
		t.Error("the Setup ends without a message when it didn't move Commander")
	}
	for _, want := range []string{
		"Kept := not Ready or (Code <> LOST_PREFERENCES);",
		"Ready := Ready and ((Code = 0) or not Kept);",
		"if Ready and Kept then\n      RemovePrevious(",
		"if (not Ready or not Kept or OldStays) and not WizardSilent then",
		"SuppressibleMsgBox(FinishText(Ready, Kept, OldStays), Kind, MB_OK, IDOK);",
	} {
		if !strings.Contains(step, want) {
			t.Errorf("CurStepChanged lacks %s", want)
		}
	}
}

func scriptPart(t *testing.T, name string) string {
	t.Helper()
	iss := installerFile(t, "commander.iss")
	at := strings.Index(iss, "\nfunction "+name+"(")
	if at < 0 {
		t.Fatalf("commander.iss has no function %s", name)
	}
	part := iss[at:]
	return part[:strings.Index(part, "\nend;")]
}

func TestInstallerLooksAtTheDefaultFolderOfAFirstInstall(t *testing.T) {
	if other := scriptPart(t, "HasOtherCommander"); strings.Contains(other, "KnownDir") || !strings.Contains(other, "not SameDir(Dir, PreviousDir)") {
		t.Error("a first install writes over a commander.exe in the default folder")
	}
	if problem := scriptPart(t, "ProgramFolderProblem"); !strings.Contains(problem, "(not SameDir(Dir, PreviousDir) and (HasOurNames(Dir) or ") {
		t.Error("a first install writes over the license files of another program in the default folder")
	}
	if accepts := scriptPart(t, "AcceptsOthers"); strings.Contains(accepts, "KnownDir") || !strings.Contains(accepts, "SameDir(Dir, PreviousDir)") {
		t.Error("a first install doesn't say that others can change the default folder")
	}
}

func TestInstallerSaysWhenItCannotReadTheRights(t *testing.T) {
	if rights := scriptPart(t, "FolderRights"); !strings.Contains(rights, "if Result = '' then\n    RightsUnknown := True;") {
		t.Error("rights that can't be read count as safe")
	}
	others := scriptPart(t, "OthersCanChange")
	for _, want := range []string{"RightsUnknown := False;", "Result := RightsUnknown"} {
		if !strings.Contains(others, want) {
			t.Errorf("OthersCanChange lacks %s", want)
		}
	}
}

func TestInstallerLooksAtTheProgramFolderOnceMore(t *testing.T) {
	before := scriptPart(t, "ProblemBeforeInstall")
	for _, want := range []string{
		"AppDirIsNew := not DirExists(App);",
		"not AppDirIsNew and ChosenIsNew and not MadeWithConfig then\n    Result := FOLDER_CHANGED",
		"not CanSaveIn(App, ByOthers) then\n    Result := CantSave(App)",
		"FolderChanged(App, ByOthers) then\n    Result := FOLDER_CHANGED",
		"ToldAbout := '';",
	} {
		if !strings.Contains(before, want) {
			t.Errorf("ProblemBeforeInstall lacks %s", want)
		}
	}
	if changed := scriptPart(t, "FolderChanged"); !strings.Contains(changed, "not SameDir(App, PreviousDir) and (FolderAnswer(ByOthers) <> ChosenAnswer)") {
		t.Error("an update over the Commander that is there can be stopped by a difference nobody was asked about")
	}
	next := scriptPart(t, "NextButtonClick")
	if !strings.Contains(next, "if (CurPageID = wpReady) and not WizardSilent then begin\n    Problem := ProblemBeforeInstall(App);") {
		t.Error("Install on the last page doesn't look at the program folder")
	}
	for _, want := range []string{"ChosenIsNew := not DirExists(App);", "ChosenAnswer := FolderAnswer(ByOthers);", "MadeWithConfig := False;"} {
		if !strings.Contains(next, want) {
			t.Errorf("the page for the program folder doesn't remember %s", want)
		}
	}
}

func TestInstallerMakesTheProgramFolderBeforeItInstalls(t *testing.T) {
	iss := installerFile(t, "commander.iss")
	if strings.Contains(iss, "AfterInstall:") {
		t.Error("the program folder gets its rights when the Setup can't stop any more")
	}
	step := iss[strings.Index(iss, "procedure CurStepChanged("):]
	step = step[:strings.Index(step, "\nend;")]
	if !strings.Contains(step, "if CurStep = ssInstall then\n    PrepareProgramFolder;") {
		t.Error("the program folder isn't made in ssInstall, the last step Abort can end")
	}
	at := strings.Index(iss, "procedure PrepareProgramFolder;")
	if at < 0 {
		t.Fatal("commander.iss has no PrepareProgramFolder")
	}
	prepare := iss[at:]
	prepare = prepare[:strings.Index(prepare, "\nend;")]
	last := -1
	for _, want := range []string{
		"if WizardSilent then\n    Problem := ProblemBeforeInstall(App);",
		"Problem := MakeProgramFolder(App);",
		"Log(",
		"if not WizardSilent then\n    SuppressibleMsgBox(Problem, mbError, MB_OK, IDOK);",
		"Abort;",
	} {
		found := strings.Index(prepare, want)
		if found <= last {
			t.Errorf("PrepareProgramFolder lacks %s, or has it too early", want)
		}
		last = found
	}
	made := scriptPart(t, "MakeProgramFolder")
	for _, want := range []string{
		"not MakeFolders(App, NewFolders) then\n    Result := CantSave(App)",
		"(NewFolders.Count = 0) or FolderChanged(App, OthersCanChange(App)) then\n    Result := FOLDER_CHANGED",
		"RemoveFolders(NewFolders)",
	} {
		if !strings.Contains(made, want) {
			t.Errorf("MakeProgramFolder lacks %s", want)
		}
	}
}

func TestInstallerRemovesTheFoldersItMade(t *testing.T) {
	iss := installerFile(t, "commander.iss")
	for _, want := range []string{
		"procedure DeinitializeSetup;\nbegin\n  if (NewFolders <> nil) and not IsInstalled then\n    RemoveFolders(NewFolders);",
		"SetPreviousData(PreviousDataKey, 'FoldersMade', ",
		"FoldersMade := GetPreviousData('FoldersMade', '');",
	} {
		if !strings.Contains(iss, want) {
			t.Errorf("commander.iss lacks %s", want)
		}
	}
	uninstall := iss[strings.Index(iss, "procedure CurUninstallStepChanged("):]
	if !strings.Contains(uninstall, "RemoveFolders(Folders);") {
		t.Error("the uninstaller leaves the folders the Setup made")
	}
}

func TestInstallerKeepsALinkInPlaceOfAFolderItMade(t *testing.T) {
	iss := installerFile(t, "commander.iss")
	remove := iss[strings.Index(iss, "procedure RemoveFolders("):]
	remove = remove[:strings.Index(remove, "\nend;")]
	look := strings.Index(remove, "Link := LinkIn(Made[Last], Made[0]);\n    if Link <> '' then begin\n      Log(")
	stop := strings.Index(remove, "      Made.Clear;\n      Exit;")
	if removes := strings.Index(remove, "RemoveDir("); look < 0 || stop < look || removes < stop {
		t.Error("RemoveFolders removes a link that took the place of a folder the Setup made")
	}
	link := scriptPart(t, "LinkIn")
	for _, want := range []string{"LINK_ATTRIBUTE = $400;", "while (Result = '') and InDir(D, Top) do begin", "if Found.Attributes and LINK_ATTRIBUTE <> 0 then", "D := ExtractFileDir(D);"} {
		if !strings.Contains(link, want) && !strings.Contains(iss[:strings.Index(iss, "\ntype\n")], want) {
			t.Errorf("LinkIn lacks %s", want)
		}
	}
}

func TestInstallerTexts(t *testing.T) {
	before := oneLine(installerFile(t, "before-install.txt"))
	want := privacyStatement + " Commander is free software under the GPL 2.0 or later. The license is in LICENSE.txt next to the program."
	if before != want {
		t.Errorf("before-install.txt =\n%s\nwant\n%s", before, want)
	}
	readme := oneLine(installerFile(t, "portable-README.txt"))
	want = "Portable Commander Start commander.exe. Commander keeps your buttons, pictures, and settings in the config folder next to it, " +
		`and its log in config\commander. To move Commander, move this whole folder. Start with Windows is off. You can turn it on in ` +
		"Commander's Settings. Updates replace commander.exe in this folder. " + privacyStatement
	if readme != want {
		t.Errorf("portable-README.txt =\n%s\nwant\n%s", readme, want)
	}
	for _, name := range []string{"commander.iss", "before-install.txt", "portable-README.txt"} {
		if s := installerFile(t, name); strings.ContainsAny(s, "\u2013\u2014") {
			t.Errorf("%s has an en or em dash", name)
		}
	}
}
