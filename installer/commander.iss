; SPDX-License-Identifier: GPL-2.0-or-later
;
; The installer of Commander, for Inno Setup 6: a per-user install without
; administrator rights, in %LocalAppData%\Programs\Commander or a folder the
; user chooses. Design and
; texts: docs/design/installer-portable.md. The release workflow compiles it
; with
;
;   ISCC /DAppVersion=0.2.0-beta.1 /DAppNumVersion=0.2.0.0 /DSourceDir=<dist> /DDevicesFile=<name> /DDevicesSum=<SHA-256> /O<out> installer\commander.iss
;
; where <dist> holds the release's files: commander-windows-amd64.exe, one
; commander-devices-<version>.exe, LICENSE.txt, the OFL-*.txt and
; THIRD-PARTY-NOTICES.txt.
;
; Once the files are in place the installer runs
; commander.exe --setup "<folder>" --start-with-windows on|off --check-updates on|off,
; so that Commander itself writes its settings and the Run value.

#ifndef AppVersion
  #define AppVersion "0.0.0-dev"
#endif
#ifndef AppNumVersion
  #define AppNumVersion "0.0.0.0"
#endif
#ifndef SourceDir
  #define SourceDir "..\dist"
#endif
#ifndef DevicesFile
  #define DevicesFile ""
#endif
#ifndef DevicesSum
  #define DevicesSum ""
#endif

[Setup]
; Windows keys the apps list entry on AppId: it never changes.
AppId=Bananenbaas.Commander
AppName=Commander
AppVersion={#AppVersion}
AppVerName=Commander {#AppVersion}
AppPublisher=Bananenbaas
AppPublisherURL=https://github.com/Bananenbaas/commander
AppSupportURL=https://github.com/Bananenbaas/commander/issues
AppUpdatesURL=https://github.com/Bananenbaas/commander/releases
AppCopyright=Copyright 2026 Bananenbaas. GPL-2.0-or-later.
VersionInfoVersion={#AppNumVersion}
VersionInfoTextVersion={#AppVersion}
VersionInfoProductTextVersion={#AppVersion}
VersionInfoCompany=Bananenbaas
VersionInfoProductName=Commander
VersionInfoDescription=Commander
VersionInfoCopyright=Copyright 2026 Bananenbaas. GPL-2.0-or-later.
; Per user, without administrator rights: {autopf} is then
; %LocalAppData%\Programs.
PrivilegesRequired=lowest
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
MinVersion=10.0
DefaultDirName={autopf}\Commander
DisableDirPage=no
UsePreviousAppDir=yes
DirExistsWarning=no
DisableProgramGroupPage=yes
DisableWelcomePage=yes
InfoBeforeFile=before-install.txt
UninstallDisplayName=Commander
UninstallDisplayIcon={app}\commander.exe
; Commander holds this mutex (Local\Commander-KB7) while it runs. The
; installer never closes Commander itself: a save to the KB7 that is cut off
; needs the keyboard replugged.
AppMutex=Commander-KB7
CloseApplications=no
RestartApplications=no
WizardStyle=modern
SetupIconFile=..\screen\cmd\commander\commander.ico
ShowLanguageDialog=no
SetupLogging=yes
Compression=lzma2
SolidCompression=yes
OutputDir=output
OutputBaseFilename=Commander-Setup-{#AppVersion}

[Languages]
Name: "english"; MessagesFile: "compiler:Default.isl"

[Messages]
SetupWindowTitle=Install %1
WizardInfoBefore=Before you install
InfoBeforeLabel=What Commander does with your data.
ButtonBack=&Back
ButtonNext=&Next
WizardSelectDir=Program folder
SelectDirDesc=Where Commander will be installed.
SelectDirLabel3=Commander will be installed in this folder. If the folder doesn't exist, it will be created.
SelectDirBrowseLabel=Commander updates itself in this folder, so choose one where you can save files.
WizardReady=Ready to install
FinishedHeadingLabel=[name] is installed
SetupAppRunningError=Commander is running. Quit it from its icon in the system tray, then choose OK.
UninstallAppRunningError=Commander is running. Quit it from its icon in the system tray, then choose OK.
ConfirmUninstall=Uninstall Commander? This removes the program and its shortcut. Commander will no longer start with Windows.
UninstalledAll=Commander has been uninstalled.

[Files]
Source: "{#SourceDir}\commander-devices-*.exe"; DestDir: "{app}"; Flags: ignoreversion
; The release's bare program, under the name the updater keeps.
Source: "{#SourceDir}\commander-windows-amd64.exe"; DestDir: "{app}"; DestName: "commander.exe"; Flags: ignoreversion
Source: "{#SourceDir}\LICENSE.txt"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#SourceDir}\OFL-*.txt"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#SourceDir}\THIRD-PARTY-NOTICES.txt"; DestDir: "{app}"; Flags: ignoreversion

[Icons]
Name: "{autoprograms}\Commander"; Filename: "{app}\commander.exe"

[Run]
; Without an argument: Commander takes the folder --setup saved.
Filename: "{app}\commander.exe"; Description: "Start Commander now"; Flags: nowait postinstall skipifsilent

[Code]
const
  UninstallKey = 'Software\Microsoft\Windows\CurrentVersion\Uninstall\Bananenbaas.Commander_is1';
  RunKey = 'Software\Microsoft\Windows\CurrentVersion\Run';
  RunValue = 'Commander';

  { SHFileOperation }
  FO_DELETE = 3;
  FOF_NOCONFIRMATION = $10;
  FOF_ALLOWUNDO = $40;
  FOF_WANTNUKEWARNING = $4000;

  OWNER_AND_DACL = 5;
  CHANGE_RIGHTS = $500D0046;
  REPLACE_RIGHTS = $100D0040;
  DELETE_RIGHT = $10000;

  LOST_PREFERENCES = 3;

  DEVICES_PREFIX = 'commander-devices-';
  UPDATE_NOTE = '{"state":';

  { FILE_ATTRIBUTE_REPARSE_POINT }
  LINK_ATTRIBUTE = $400;

  FOLDER_CHANGED = 'The program folder changed since you chose it. Go back and choose it again.';

type
  TSHFileOpStruct = record
    Wnd: HWND;
    wFunc: Cardinal;
    pFrom: String;
    pTo: String;
    fFlags: Word;
    fAnyOperationsAborted: Integer;
    hNameMappings: HWND;
    lpszProgressTitle: String;
  end;

  TSecurityAttributes = record
    nLength: Cardinal;
    lpSecurityDescriptor: Longword;
    bInheritHandle: BOOL;
  end;

function SHFileOperation(var lpFileOp: TSHFileOpStruct): Integer;
  external 'SHFileOperationW@shell32.dll stdcall';
function GetCurrentProcess: THandle;
  external 'GetCurrentProcess@kernel32.dll stdcall';
function CloseHandle(Handle: THandle): BOOL;
  external 'CloseHandle@kernel32.dll stdcall';
function LocalFree(Memory: Longword): Longword;
  external 'LocalFree@kernel32.dll stdcall';
function CopyText(Dest: String; Source: Longword; Size: Integer): Longword;
  external 'lstrcpynW@kernel32.dll stdcall';
function TextLength(Source: Longword): Integer;
  external 'lstrlenW@kernel32.dll stdcall';
function CreateDirectorySecure(Path: String; var Attributes: TSecurityAttributes): BOOL;
  external 'CreateDirectoryW@kernel32.dll stdcall';
function OpenProcessToken(Process: THandle; Access: Cardinal; var Token: THandle): BOOL;
  external 'OpenProcessToken@advapi32.dll stdcall';
function GetTokenInformation(Token: THandle; InfoClass: Cardinal; Info: String; Size: Cardinal; var Needed: Cardinal): BOOL;
  external 'GetTokenInformation@advapi32.dll stdcall';
function ConvertSidToStringSid(Sid: Longword; var Text: Longword): BOOL;
  external 'ConvertSidToStringSidW@advapi32.dll stdcall';
function GetNamedSecurityInfo(Name: String; ObjectType, Info: Cardinal; Owner, Group, Dacl, Sacl: Longword; var Descriptor: Longword): Cardinal;
  external 'GetNamedSecurityInfoW@advapi32.dll stdcall';
function DescriptorToText(Descriptor: Longword; Revision, Info: Cardinal; var Text: Longword; Size: Longword): BOOL;
  external 'ConvertSecurityDescriptorToStringSecurityDescriptorW@advapi32.dll stdcall';
function TextToDescriptor(Text: String; Revision: Cardinal; var Descriptor: Longword; Size: Longword): BOOL;
  external 'ConvertStringSecurityDescriptorToSecurityDescriptorW@advapi32.dll stdcall';

var
  FolderPage: TInputDirWizardPage;
  StartPage: TWizardPage;
  AutostartBox, UpdatesBox: TNewCheckBox;
  PreviousDir, PreviousUninstaller, UserSid, ToldAbout: String;
  AppDirIsNew, RightsUnknown: Boolean;
  { The program folder as it was when the user chose it: missing or not, and
    the answer of FolderAnswer. }
  ChosenIsNew, MadeWithConfig: Boolean;
  ChosenAnswer: Integer;
  { The folders this run made for the program, and those of all runs, which
    the uninstaller removes when they are empty. }
  NewFolders: TStringList;
  FoldersMade: String;
  IsInstalled: Boolean;
  { What the uninstaller deletes after the program is gone: the
    configuration folder ('' keeps it) and Commander's settings and logs. }
  ConfigToDelete, KeptFolder: String;
  DeleteOwn: Boolean;

{ SettingValue finds the line "Key = value" at the top of Commander's
  settings (%APPDATA%\Commander\settings.toml, UTF-8) and returns the value as
  written. False when there is no such file or line. }
function SettingValue(const Key: String; var Value: String): Boolean;
var
  Raw: AnsiString;
  Text, Line: String;
  P: Integer;
begin
  Result := False;
  if not LoadStringFromFile(ExpandConstant('{userappdata}\Commander\settings.toml'), Raw) then
    Exit;
  Text := UTF8Decode(Raw);
  StringChangeEx(Text, #13, '', True);
  while Text <> '' do begin
    P := Pos(#10, Text);
    if P = 0 then begin
      Line := Text;
      Text := '';
    end else begin
      Line := Copy(Text, 1, P - 1);
      Text := Copy(Text, P + 1, Length(Text));
    end;
    Line := Trim(Line);
    { A table starts: the keys after it are not Commander's top level. }
    if Copy(Line, 1, 1) = '[' then
      Exit;
    if Copy(Line, 1, Length(Key)) = Key then begin
      Line := Trim(Copy(Line, Length(Key) + 1, Length(Line)));
      if Copy(Line, 1, 1) = '=' then begin
        Value := Trim(Copy(Line, 2, Length(Line)));
        Result := True;
        Exit;
      end;
    end;
  end;
end;

{ TomlString reads a TOML string as Commander writes it: "..." with \\ and
  \" as its only escapes, or '...'. Anything else is False. }
function TomlString(const Value: String; var S: String): Boolean;
var
  I: Integer;
  C: String;
begin
  Result := False;
  S := '';
  if Length(Value) < 2 then
    Exit;
  if Copy(Value, 1, 1) = '''' then begin
    if Copy(Value, Length(Value), 1) <> '''' then
      Exit;
    S := Copy(Value, 2, Length(Value) - 2);
    Result := Pos('''', S) = 0;
    Exit;
  end;
  if Copy(Value, 1, 1) <> '"' then
    Exit;
  I := 2;
  while I <= Length(Value) do begin
    C := Copy(Value, I, 1);
    if C = '"' then begin
      Result := I = Length(Value);
      Exit;
    end;
    if C = '\' then begin
      I := I + 1;
      C := Copy(Value, I, 1);
      if (C <> '\') and (C <> '"') then
        Exit;
    end;
    S := S + C;
    I := I + 1;
  end;
end;

{ SettingsFolder is the configuration folder the settings name, '' when
  they name none or it cannot be read. }
function SettingsFolder: String;
var
  V, S: String;
begin
  Result := '';
  if SettingValue('folder', V) and TomlString(V, S) then
    Result := S;
end;

function IsFullPath(const Dir: String): Boolean;
begin
  Result := ((Length(Dir) >= 3) and (Copy(Dir, 2, 2) = ':\')) or (Copy(Dir, 1, 2) = '\\');
end;

function FullDir(const Dir: String): String;
begin
  Result := Trim(Dir);
  StringChangeEx(Result, '/', '\', True);
  if IsFullPath(Result) then
    Result := RemoveBackslashUnlessRoot(ExpandFileName(Result));
end;

function SameDir(const A, B: String): Boolean;
begin
  Result := (A <> '') and (CompareText(FullDir(A), FullDir(B)) = 0);
end;

function IsNamed(const Found, Name: String): Boolean;
var
  Rest: String;
begin
  Rest := Copy(Found, Length(Name) + 1, Length(Found));
  Result := (CompareText(Copy(Found, 1, Length(Name)), Name) = 0) and
    ((Rest = '') or ((Copy(Rest, 1, 1) = '-') and (StrToIntDef(Copy(Rest, 2, Length(Rest)), 0) >= 2)));
end;

procedure RemoveNoted(const Path, Dir: String);
begin
  if SameDir(ExtractFileDir(Path), Dir) and FileExists(Path) and not DeleteFile(Path) then
    Log('Could not remove ' + Path + ', which is noted in the settings');
end;

procedure RemoveUpdateFile(const Key, Name, Dir: String);
var
  V, S: String;
begin
  if SettingValue(Key, V) and TomlString(V, S) and IsNamed(ExtractFileName(S), Name) then
    RemoveNoted(S, Dir);
end;

function IsDevicesFile(const Name: String): Boolean;
var
  Version, C: String;
  P, I: Integer;
begin
  Result := False;
  P := Pos('.exe', Name);
  if (P <= Length(DEVICES_PREFIX)) or (Copy(Name, 1, Length(DEVICES_PREFIX)) <> DEVICES_PREFIX) then
    Exit;
  Version := Copy(Name, Length(DEVICES_PREFIX) + 1, P - Length(DEVICES_PREFIX) - 1);
  if (Version = '') or (Pos('..', Version) > 0) then
    Exit;
  for I := 1 to Length(Version) do begin
    C := Copy(Version, I, 1);
    if Pos(C, '0123456789abcdefghijklmnopqrstuvwxyz.-') = 0 then
      Exit;
  end;
  Result := (Copy(Name, P, Length(Name)) = '.exe') or IsNamed(Copy(Name, P, Length(Name)), '.exe.new');
end;

function HasSum(const Path, Sum: String): Boolean;
begin
  Result := False;
  try
    Result := CompareText(GetSHA256OfFile(Path), Sum) = 0;
  except
    Log('Could not read ' + Path + ': ' + GetExceptionMessage);
  end;
end;

function HasOtherDevicesFile(const Dir: String): Boolean;
var
  Path: String;
begin
  Path := AddBackslash(Dir) + '{#DevicesFile}';
  Result := ('{#DevicesFile}' <> '') and FileExists(Path) and not HasSum(Path, '{#DevicesSum}');
end;

procedure RemoveDevicesFile(const Path, Sum, Dir: String);
var
  Name: String;
  IsDownload: Boolean;
begin
  Name := ExtractFileName(Path);
  IsDownload := Copy(Name, Length(Name) - 3, 4) <> '.exe';
  if IsDevicesFile(Name) and SameDir(ExtractFileDir(Path), Dir) and FileExists(Path) and
    (IsDownload or HasSum(Path, Sum)) then
    RemoveNoted(Path, Dir);
end;

procedure RemoveDevicesFiles(const Dir: String);
var
  V, S, Path, Sum: String;
  P: Integer;
begin
  if not SettingValue('devices_files', V) or not TomlString(V, S) then
    Exit;
  while S <> '' do begin
    P := Pos('|', S);
    if P = 0 then
      P := Length(S) + 1;
    Path := Copy(S, 1, P - 1);
    S := Copy(S, P + 1, Length(S));
    Sum := '';
    P := Pos('*', Path);
    if P > 0 then begin
      Sum := Copy(Path, P + 1, Length(Path));
      Path := Copy(Path, 1, P - 1);
    end;
    RemoveDevicesFile(Path, Sum, Dir);
  end;
end;

procedure RemoveUpdateNote(const Path: String);
var
  Raw: AnsiString;
  Text: String;
begin
  if not FileExists(Path) or not LoadStringFromFile(Path, Raw) then
    Exit;
  Text := UTF8Decode(Raw);
  if (Copy(Text, 1, Length(UPDATE_NOTE)) = UPDATE_NOTE) and not DeleteFile(Path) then
    Log('Could not remove ' + Path);
end;

procedure RemoveUpdateFiles(const Dir: String);
begin
  RemoveDevicesFiles(Dir);
  RemoveUpdateFile('update_new', 'commander.exe.new', Dir);
  RemoveUpdateFile('update_old', 'commander.exe.old', Dir);
  RemoveUpdateNote(AddBackslash(Dir) + 'commander.exe.update');
  RemoveUpdateNote(AddBackslash(Dir) + 'commander.exe.update.tmp');
end;

function InDir(const Dir, Parent: String): Boolean;
var
  P: String;
begin
  P := AddBackslash(FullDir(Parent));
  Result := (Parent <> '') and
    (CompareText(Copy(AddBackslash(FullDir(Dir)), 1, Length(P)), P) = 0);
end;

function InstalledDir: String;
begin
  if not RegQueryStringValue(HKEY_CURRENT_USER, UninstallKey, 'InstallLocation', Result) then
    Result := '';
  Result := FullDir(Result);
end;

function KnownDir: String;
begin
  Result := PreviousDir;
  if Result = '' then
    Result := ExpandConstant('{autopf}\Commander');
end;

{ DefaultFolder is the folder offered on the configuration folder page: the
  one the settings name when it is there, so a user who already uses
  Commander keeps theirs, otherwise Documents\Commander. }
function DefaultFolder: String;
begin
  Result := SettingsFolder;
  if not IsFullPath(Result) or not DirExists(Result) then
    Result := ExpandConstant('{userdocs}\Commander');
end;

{ RunNames reports whether the Run value Commander starts Exe. Commander
  writes the program in double quotes first. }
function RunNames(const Exe: String): Boolean;
var
  V: String;
begin
  Result := RegQueryStringValue(HKEY_CURRENT_USER, RunKey, RunValue, V) and
    (Pos(Lowercase('"' + Exe + '"'), Lowercase(V)) = 1);
end;

{ QuoteArg puts a folder in double quotes for Commander's command line; a
  backslash before the closing quote is doubled, as Windows splits it. }
function QuoteArg(const S: String): String;
begin
  Result := S;
  if Copy(Result, Length(Result), 1) = '\' then
    Result := Result + '\';
  Result := '"' + Result + '"';
end;

function TakeText(const Source: Longword): String;
var
  Size: Integer;
begin
  Size := TextLength(Source) + 1;
  SetLength(Result, Size);
  CopyText(Result, Source, Size);
  SetLength(Result, Size - 1);
  LocalFree(Source);
end;

function CurrentUserSid: String;
var
  Token: THandle;
  Info: String;
  Needed: Cardinal;
  Text: Longword;
begin
  Result := '';
  if not OpenProcessToken(GetCurrentProcess, 8, Token) then
    Exit;
  SetLength(Info, 256);
  if GetTokenInformation(Token, 1, Info, 512, Needed) and
    ConvertSidToStringSid(Longword(Ord(Info[1])) or (Longword(Ord(Info[2])) shl 16), Text) then
    Result := TakeText(Text);
  CloseHandle(Token);
end;

function FolderRights(const Dir: String): String;
var
  Descriptor, Text: Longword;
  Code: Cardinal;
begin
  Result := '';
  Code := GetNamedSecurityInfo(Dir, 1, OWNER_AND_DACL, 0, 0, 0, 0, Descriptor);
  if Code <> 0 then
    Log('Could not read the rights of ' + Dir + ': ' + SysErrorMessage(Code))
  else begin
    if DescriptorToText(Descriptor, 1, OWNER_AND_DACL, Text, 0) then
      Result := TakeText(Text)
    else
      Log('Could not read the rights of ' + Dir + ' as text');
    LocalFree(Descriptor);
  end;
  if Result = '' then
    RightsUnknown := True;
end;

function RightsMask(const Rights: String): Cardinal;
var
  I: Integer;
  C: String;
begin
  Result := 0;
  if Copy(Rights, 1, 2) = '0x' then begin
    Result := Cardinal(StrToInt64Def('$' + Copy(Rights, 3, Length(Rights)), 0));
    Exit;
  end;
  I := 1;
  while I < Length(Rights) do begin
    C := Copy(Rights, I, 2);
    if C = 'FA' then Result := Result or $1F01FF
    else if C = 'FW' then Result := Result or $120116
    else if C = 'KA' then Result := Result or $F003F
    else if C = 'KW' then Result := Result or $20006
    else if C = 'GA' then Result := Result or $10000000
    else if C = 'GW' then Result := Result or $40000000
    else if C = 'SD' then Result := Result or $10000
    else if C = 'WD' then Result := Result or $40000
    else if C = 'WO' then Result := Result or $80000
    else if C = 'DC' then Result := Result or $2
    else if C = 'LC' then Result := Result or $4
    else if C = 'DT' then Result := Result or $40;
    I := I + 2;
  end;
end;

function IsTrusted(const Sid: String): Boolean;
begin
  Result := (Sid = UserSid) or (Pos('|' + Sid + '|', '|BA|SY|CO|OW|LA|DA|EA|AC|') > 0) or
    (Copy(Sid, 1, 9) = 'S-1-5-80-') or (Copy(Sid, 1, 7) = 'S-1-15-');
end;

function NextField(var Entry: String): String;
var
  P: Integer;
begin
  P := Pos(';', Entry);
  if P = 0 then
    P := Length(Entry) + 1;
  Result := Copy(Entry, 1, P - 1);
  Entry := Copy(Entry, P + 1, Length(Entry));
end;

function OthersHave(const Rights: String; const Mask: Cardinal; const ForContents: Boolean): Boolean;
var
  P, Start, Depth: Integer;
  Owner, Entry, Kind, Flags, Given: String;
begin
  Result := False;
  if Rights = '' then
    Exit;
  Result := True;
  P := Pos('D:', Rights);
  if (P = 0) or (Pos('NO_ACCESS_CONTROL', Rights) > 0) then
    Exit;
  if Copy(Rights, 1, 2) = 'O:' then begin
    Owner := Copy(Rights, 3, P - 3);
    if not IsTrusted(Owner) then
      Exit;
  end;
  Depth := 0;
  Start := 0;
  while P <= Length(Rights) do begin
    if Rights[P] = '(' then begin
      if Depth = 0 then
        Start := P + 1;
      Depth := Depth + 1;
    end else if Rights[P] = ')' then begin
      Depth := Depth - 1;
      if Depth = 0 then begin
        Entry := Copy(Rights, Start, P - Start);
        Kind := NextField(Entry);
        Flags := NextField(Entry);
        Given := NextField(Entry);
        NextField(Entry);
        NextField(Entry);
        if ((Kind = 'A') or (Kind = 'XA')) and (ForContents or (Pos('IO', Flags) = 0)) and
          (RightsMask(Given) and Mask <> 0) and not IsTrusted(NextField(Entry)) then
          Exit;
      end;
    end;
    P := P + 1;
  end;
  Result := False;
end;

function OthersCanChange(const Dir: String): Boolean;
var
  D: String;
  Mask: Cardinal;
begin
  RightsUnknown := False;
  Result := OthersHave(FolderRights(Dir), CHANGE_RIGHTS, True);
  D := Dir;
  while not Result and (ExtractFileDir(D) <> D) do begin
    D := ExtractFileDir(D);
    Mask := REPLACE_RIGHTS;
    if ExtractFileDir(D) = D then
      Mask := Mask and not DELETE_RIGHT;
    Result := OthersHave(FolderRights(D), Mask, False);
  end;
  if Result then
    RightsUnknown := False
  else
    Result := RightsUnknown;
end;

procedure LogOthers(const Dir: String);
begin
  if not RightsUnknown then
    Log('Other accounts on this PC can change files in ' + Dir);
end;

function CreateProtected(const Dir: String): Boolean;
var
  Attributes: TSecurityAttributes;
  Descriptor: Longword;
begin
  Result := False;
  if UserSid = '' then
    Exit;
  if not TextToDescriptor('D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;FA;;;' + UserSid + ')(A;OICI;0x1200a9;;;BU)', 1, Descriptor, 0) then
    Exit;
  Attributes.nLength := 12;
  Attributes.lpSecurityDescriptor := Descriptor;
  Attributes.bInheritHandle := False;
  Result := CreateDirectorySecure(Dir, Attributes);
  LocalFree(Descriptor);
end;

function CreateProgramFolder(const Dir: String): Boolean;
begin
  Result := (not InDir(Dir, ExpandConstant('{%USERPROFILE}')) and CreateProtected(Dir)) or CreateDir(Dir);
end;

function MakeConfigFolder(const Dir, App: String): Boolean;
begin
  if InDir(Dir, App) and not DirExists(App) and ForceDirectories(ExtractFileDir(App)) then begin
    MadeWithConfig := CreateProgramFolder(App);
    if not MadeWithConfig then
      Log('Could not make ' + App);
  end;
  Result := DirExists(Dir) or ForceDirectories(Dir);
end;

function MakeFolders(const Dir: String; const Made: TStringList): Boolean;
var
  Missing: TStringList;
  D: String;
  I: Integer;
begin
  Missing := TStringList.Create;
  try
    D := Dir;
    while not DirExists(D) and (ExtractFileDir(D) <> D) do begin
      Missing.Insert(0, D);
      D := ExtractFileDir(D);
    end;
    Result := True;
    I := 0;
    while Result and (I < Missing.Count) do begin
      if I = Missing.Count - 1 then
        Result := CreateProgramFolder(Missing[I])
      else
        Result := CreateDir(Missing[I]);
      if Result then
        Made.Add(Missing[I]);
      I := I + 1;
    end;
  finally
    Missing.Free;
  end;
end;

{ LinkIn is the first folder from Dir up to Top that is a link, '' when none
  is. }
function LinkIn(const Dir, Top: String): String;
var
  D: String;
  Found: TFindRec;
begin
  Result := '';
  D := Dir;
  while (Result = '') and InDir(D, Top) do begin
    if FindFirst(D, Found) then begin
      if Found.Attributes and LINK_ATTRIBUTE <> 0 then
        Result := D;
      FindClose(Found);
    end;
    D := ExtractFileDir(D);
  end;
end;

{ RemoveFolders removes the empty folders of one path, the first one the
  topmost. The Setup made folders, so a link among them is the user's, and
  RemoveDir would remove the link even when its target is full. }
procedure RemoveFolders(const Made: TStringList);
var
  Last: Integer;
  Link: String;
begin
  while Made.Count > 0 do begin
    Last := Made.Count - 1;
    Link := LinkIn(Made[Last], Made[0]);
    if Link <> '' then begin
      Log('Kept ' + Made[Last] + ' and the folders above it, as ' + Link + ' is a link now');
      Made.Clear;
      Exit;
    end;
    if DirExists(Made[Last]) and not RemoveDir(Made[Last]) then
      Log('Could not remove the folder ' + Made[Last] + ', which the Setup made');
    Made.Delete(Last);
  end;
end;

function CanSaveIn(const Dir: String; var ByOthers: Boolean): Boolean;
var
  Made: TStringList;
  Probe: String;
begin
  ByOthers := False;
  Made := TStringList.Create;
  try
    Result := MakeFolders(Dir, Made);
    if Result then begin
      Probe := GenerateUniqueName(Dir, '.tmp');
      Result := SaveStringToFile(Probe, 'Commander', False);
      if FileExists(Probe) and not DeleteFile(Probe) then
        Result := False;
      ByOthers := OthersCanChange(Dir);
    end;
    RemoveFolders(Made);
  finally
    Made.Free;
  end;
end;

function CantSave(const Dir: String): String;
begin
  Result := 'Commander can''t save files in ' + Dir + '. Choose another folder.';
end;

function FolderAnswer(const ByOthers: Boolean): Integer;
begin
  if not ByOthers then
    Result := 0
  else if RightsUnknown then
    Result := 2
  else
    Result := 1;
end;

function FolderChanged(const App: String; const ByOthers: Boolean): Boolean;
begin
  Result := not SameDir(App, PreviousDir) and (FolderAnswer(ByOthers) <> ChosenAnswer);
end;

{ ProblemBeforeInstall looks at the program folder once more, as another
  account can make or change it while the pages after it are open. }
function ProblemBeforeInstall(const App: String): String;
var
  ByOthers: Boolean;
begin
  Result := '';
  AppDirIsNew := not DirExists(App);
  if SameDir(App, PreviousDir) and not AppDirIsNew and not ChosenIsNew then
    Exit;
  if not AppDirIsNew and ChosenIsNew and not MadeWithConfig then
    Result := FOLDER_CHANGED
  else if HasOtherDevicesFile(App) then
    Result := FOLDER_CHANGED
  else if not CanSaveIn(App, ByOthers) then
    Result := CantSave(App)
  else if FolderChanged(App, ByOthers) then
    Result := FOLDER_CHANGED;
  if Result <> '' then
    ToldAbout := '';
end;

{ MakeProgramFolder makes a new program folder outside the user's profile with
  its rights in one call. When another account made it first, NewFolders stays
  empty. }
function MakeProgramFolder(const App: String): String;
begin
  Result := '';
  if not AppDirIsNew or InDir(App, ExpandConstant('{%USERPROFILE}')) then
    Exit;
  if not MakeFolders(App, NewFolders) then
    Result := CantSave(App)
  else if (NewFolders.Count = 0) or FolderChanged(App, OthersCanChange(App)) then
    Result := FOLDER_CHANGED
  else if OthersCanChange(App) then
    LogOthers(App);
  if Result <> '' then
    RemoveFolders(NewFolders);
end;

{ Abort ends the Setup in ssInstall, before anything is installed. Later it
  only shows an error, and PrepareToInstall can't stop a silent install without
  a box that waits. }
procedure PrepareProgramFolder;
var
  App, Problem: String;
begin
  App := ExpandConstant('{app}');
  Problem := '';
  if WizardSilent then
    Problem := ProblemBeforeInstall(App);
  if Problem = '' then
    Problem := MakeProgramFolder(App);
  if Problem = '' then
    Exit;
  Log('Nothing is installed in ' + App + ': ' + Problem);
  if not WizardSilent then
    SuppressibleMsgBox(Problem, mbError, MB_OK, IDOK);
  Abort;
end;

function NeedsAdmin(const Dir: String): Boolean;
begin
  Result := IsAdmin and
    (InDir(Dir, ExpandConstant('{commonpf32}')) or InDir(Dir, ExpandConstant('{commonpf64}')));
end;

function HasOtherCommander(const Dir: String): Boolean;
begin
  Result := FileExists(AddBackslash(Dir) + 'commander.exe') and
    not SameDir(Dir, PreviousDir);
end;

function HasFile(const Dir, Pattern: String): Boolean;
var
  Found: TFindRec;
begin
  Result := FindFirst(AddBackslash(Dir) + Pattern, Found);
  if Result then
    FindClose(Found);
end;

function UsedForOtherThings(const Dir: String): Boolean;
begin
  Result := (CompareText(AddBackslash(ExtractFileDrive(Dir)), AddBackslash(Dir)) = 0) or
    InDir(Dir, ExpandConstant('{win}')) or
    SameDir(Dir, ExpandConstant('{commonpf32}')) or
    SameDir(Dir, ExpandConstant('{commonpf64}')) or
    SameDir(Dir, ExpandConstant('{autopf}')) or
    SameDir(Dir, ExpandConstant('{%USERPROFILE}')) or
    SameDir(Dir, ExpandConstant('{userdocs}')) or
    SameDir(Dir, ExpandConstant('{userdesktop}')) or
    SameDir(Dir, ExpandConstant('{userappdata}')) or
    SameDir(Dir, ExpandConstant('{localappdata}')) or
    SameDir(Dir, ExpandConstant('{commonappdata}'));
end;

function HasOurNames(const Dir: String): Boolean;
begin
  Result := HasFile(Dir, 'LICENSE.txt') or
    HasFile(Dir, 'OFL-*.txt') or
    HasFile(Dir, 'THIRD-PARTY-NOTICES.txt');
end;

function ProgramFolderProblem(const Dir: String; var ByOthers: Boolean): String;
begin
  Result := '';
  if HasOtherCommander(Dir) then
    Result := 'There''s already a commander.exe in ' + Dir + '. Choose another folder.'
  else if (not SameDir(Dir, KnownDir) and UsedForOtherThings(Dir)) or
    (not SameDir(Dir, PreviousDir) and (HasOurNames(Dir) or HasOtherDevicesFile(Dir))) then
    Result := 'Commander needs a folder of its own, and ' + Dir + ' is used for other things. Choose another folder.'
  else if not SameDir(Dir, KnownDir) then begin
    if InDir(Dir, DefaultFolder) then
      Result := 'Commander keeps its settings in ' + DefaultFolder + '. Choose another folder for the program.'
    else if InDir(Dir, ExpandConstant('{userappdata}\Commander')) then
      Result := 'Commander keeps its settings in ' + ExpandConstant('{userappdata}\Commander') + '. Choose another folder for the program.'
    else if InDir(Dir, ExpandConstant('{localappdata}\Commander')) then
      Result := 'Commander keeps its logs in ' + ExpandConstant('{localappdata}\Commander') + '. Choose another folder for the program.';
  end;
  ByOthers := False;
  if (Result = '') and (NeedsAdmin(Dir) or not CanSaveIn(Dir, ByOthers)) then
    Result := CantSave(Dir);
end;

function Moved: Boolean;
begin
  Result := (PreviousDir <> '') and not SameDir(PreviousDir, ExpandConstant('{app}'));
end;

function InstalledUninstaller: String;
var
  V: String;
begin
  Result := '';
  if not RegQueryStringValue(HKEY_CURRENT_USER, UninstallKey, 'UninstallString', V) then
    Exit;
  V := RemoveQuotes(V);
  if SameDir(ExtractFileDir(V), PreviousDir) and (CompareText(Copy(ExtractFileName(V), 1, 5), 'unins') = 0) then
    Result := V;
end;

function PreviousExe: String;
begin
  Result := AddBackslash(PreviousDir) + 'commander.exe';
end;

function SharesFiles(const A, B: String): Boolean;
var
  Probe: String;
begin
  Probe := GenerateUniqueName(A, '.tmp');
  Result := not SaveStringToFile(Probe, 'Commander', False) or
    FileExists(AddBackslash(B) + ExtractFileName(Probe));
  DeleteFile(Probe);
end;

procedure RemovePreviousFile(const Name: String);
begin
  if FileExists(Name) and not DeleteFile(Name) then
    Log('Could not remove ' + Name);
end;

procedure RemovePrevious(const Dir, Uninstaller, NewDir: String);
var
  Names: TArrayOfString;
  I: Integer;
begin
  if not FileExists(AddBackslash(Dir) + 'commander.exe') then begin
    Log('There is no Commander in ' + Dir + ', or a link leads there that Setup does not follow: nothing is removed');
    Exit;
  end;
  if SharesFiles(NewDir, Dir) then begin
    Log(Dir + ' and ' + NewDir + ' are one folder: nothing is removed');
    Exit;
  end;
  Log('Removing the Commander in ' + Dir);
  if not DeleteFile(AddBackslash(Dir) + 'commander.exe') then begin
    Log('Could not remove the commander.exe in ' + Dir + ', so nothing else is removed');
    Exit;
  end;
  RemoveUpdateFiles(Dir);
  Names := ['LICENSE.txt', 'OFL-BarlowCondensed.txt', 'OFL-Orbitron.txt',
    'OFL-Rajdhani.txt', 'OFL-ShareTechMono.txt', 'THIRD-PARTY-NOTICES.txt'];
  for I := 0 to GetArrayLength(Names) - 1 do
    RemovePreviousFile(AddBackslash(Dir) + Names[I]);
  if Uninstaller <> '' then begin
    RemovePreviousFile(Uninstaller);
    RemovePreviousFile(ChangeFileExt(Uninstaller, '.dat'));
    RemovePreviousFile(ChangeFileExt(Uninstaller, '.msg'));
  end;
  RemoveDir(Dir);
end;

function OnOff(const On: Boolean): String;
begin
  if On then
    Result := 'on'
  else
    Result := 'off';
end;

procedure InitializeWizard;
var
  Reinstall: Boolean;
  Privacy, Note: TNewStaticText;
  V: String;
begin
  PreviousDir := InstalledDir;
  PreviousUninstaller := InstalledUninstaller;
  UserSid := CurrentUserSid;
  NewFolders := TStringList.Create;
  FoldersMade := GetPreviousData('FoldersMade', '');

  FolderPage := CreateInputDirPage(wpSelectDir, 'Configuration folder',
    'Where Commander keeps your buttons, pictures, and settings.',
    'If this folder doesn''t exist, the Setup creates it. If it already has your Commander settings, they''re kept. ' +
    'Commander moves files from an older version into new subfolders. Before that, it saves a copy in a subfolder named backup. Your other files stay where they are.',
    False, '');
  FolderPage.Add('');
  FolderPage.Values[0] := DefaultFolder;

  StartPage := CreateCustomPage(FolderPage.ID, 'Start with Windows', '');

  AutostartBox := TNewCheckBox.Create(StartPage);
  AutostartBox.Top := 0;
  AutostartBox.Width := StartPage.SurfaceWidth;
  AutostartBox.Height := ScaleY(17);
  AutostartBox.Caption := 'Start Commander when I sign in to Windows';
  AutostartBox.Parent := StartPage.Surface;

  UpdatesBox := TNewCheckBox.Create(StartPage);
  UpdatesBox.Top := AutostartBox.Top + AutostartBox.Height + ScaleY(16);
  UpdatesBox.Width := StartPage.SurfaceWidth;
  UpdatesBox.Height := ScaleY(17);
  UpdatesBox.Caption := 'Check for updates automatically';
  UpdatesBox.Parent := StartPage.Surface;

  Privacy := TNewStaticText.Create(StartPage);
  Privacy.AutoSize := False;
  Privacy.WordWrap := True;
  Privacy.Left := ScaleX(18);
  Privacy.Top := UpdatesBox.Top + UpdatesBox.Height + ScaleY(4);
  Privacy.Width := StartPage.SurfaceWidth - Privacy.Left;
  Privacy.Caption := 'Commander contacts two services on its own: GitHub, to check for a new version, and, if you use a KB7, Turtle Beach''s public list of KB7 updates. The requests contain only Commander''s name, and for GitHub its version.';
  Privacy.Parent := StartPage.Surface;
  Privacy.AdjustHeight;

  Note := TNewStaticText.Create(StartPage);
  Note.AutoSize := False;
  Note.WordWrap := True;
  Note.Top := Privacy.Top + Privacy.Height + ScaleY(24);
  Note.Width := StartPage.SurfaceWidth;
  Note.Caption := 'You can change this later in Commander''s Settings.';
  Note.Parent := StartPage.Surface;
  Note.AdjustHeight;

  { A first install ticks both. A reinstall keeps Start with Windows as the
    Run value has it for this program, and the update check as the
    settings have it. }
  Reinstall := RegKeyExists(HKEY_CURRENT_USER, UninstallKey);
  AutostartBox.Checked := not Reinstall or RunNames(AddBackslash(KnownDir) + 'commander.exe');
  UpdatesBox.Checked := not Reinstall or (SettingValue('check_updates', V) and (V = 'true'));
end;

function AcceptsOthers(const Dir: String): Boolean;
var
  Why: String;
begin
  Result := True;
  LogOthers(Dir);
  if SameDir(Dir, PreviousDir) or SameDir(Dir, ToldAbout) then
    Exit;
  Why := 'People with another account on this PC can change files in ' + Dir + '. They could replace Commander with another program.';
  if RightsUnknown then
    Why := 'The Setup can''t check who can change files in ' + Dir + '. If people with another account on this PC can, they could replace Commander with another program.';
  if not WizardSilent then
    Result := SuppressibleTaskDialogMsgBox('Use this folder for Commander?', Why,
      mbConfirmation, MB_OKCANCEL, ['Use this folder', 'Choose another folder'], 0, IDOK) = IDOK;
  if Result then
    ToldAbout := Dir;
end;

function NextButtonClick(CurPageID: Integer): Boolean;
var
  Dir, App, Problem: String;
  ByOthers: Boolean;
begin
  Result := True;
  App := FullDir(WizardDirValue);
  if (CurPageID = wpSelectDir) and IsFullPath(App) then begin
    Problem := ProgramFolderProblem(App, ByOthers);
    if Problem <> '' then begin
      SuppressibleMsgBox(Problem, mbError, MB_OK, IDOK);
      Result := False;
    end else begin
      ChosenIsNew := not DirExists(App);
      ChosenAnswer := FolderAnswer(ByOthers);
      MadeWithConfig := False;
      if ByOthers then
        Result := AcceptsOthers(App);
    end;
  end;
  if (CurPageID = wpReady) and not WizardSilent then begin
    Problem := ProblemBeforeInstall(App);
    if Problem <> '' then begin
      Log('Not installing in ' + App + ': ' + Problem);
      SuppressibleMsgBox(Problem, mbError, MB_OK, IDOK);
      Result := False;
    end;
  end;
  if CurPageID = FolderPage.ID then begin
    Dir := Trim(FolderPage.Values[0]);
    if IsFullPath(Dir) and InDir(App, Dir) and not SameDir(Dir, SettingsFolder) then begin
      SuppressibleMsgBox('The configuration folder can''t be the program folder, ' + App + ', or contain it. Choose another folder.', mbError, MB_OK, IDOK);
      Result := False;
    end else if not IsFullPath(Dir) or not MakeConfigFolder(Dir, App) then begin
      SuppressibleMsgBox('Could not create the folder ' + Dir + '. Choose another folder.', mbError, MB_OK, IDOK);
      Result := False;
    end;
  end;
end;

procedure CancelButtonClick(CurPageID: Integer; var Cancel, Confirm: Boolean);
begin
  Confirm := False;
  Cancel := TaskDialogMsgBox('Stop installing Commander?', 'Nothing has been installed yet.',
    mbConfirmation, MB_OKCANCEL, ['Stop', 'Continue'], 0) = IDOK;
end;

function UpdateReadyMemo(Space, NewLine, MemoUserInfoInfo, MemoDirInfo, MemoTypeInfo,
  MemoComponentsInfo, MemoGroupInfo, MemoTasksInfo: String): String;
begin
  if Moved and FileExists(PreviousExe) then
    Result := 'Commander will be moved from ' + PreviousDir + ' to ' + ExpandConstant('{app}') + '. Your settings are kept.'
  else
    Result := 'Commander will be installed in ' + ExpandConstant('{app}') + '.';
end;

function FinishText(const Ready, Kept, OldStays: Boolean): String;
begin
  Result := 'Commander is now installed in ' + ExpandConstant('{app}') + '.';
  if not Ready then
    Result := Result + #13#10 + 'Could not save all your choices. Run the Setup again and set the configuration folder, Start with Windows, and the update check once more.';
  if not Kept then
    Result := Result + #13#10 + 'Could not keep some of your settings, such as the theme and device names. Set them again in Commander.';
  if OldStays then
    Result := Result + #13#10 + 'The old program is still there: ' + PreviousExe + '. When the new one works, you can delete the old one.';
end;

procedure CurStepChanged(CurStep: TSetupStep);
var
  Params: String;
  Code: Integer;
  Ready, Kept, OldStays: Boolean;
  Kind: TMsgBoxType;
begin
  if CurStep = ssInstall then
    PrepareProgramFolder;
  if CurStep <> ssPostInstall then
    Exit;
  IsInstalled := True;
  Params := '--setup ' + QuoteArg(Trim(FolderPage.Values[0])) +
    ' --start-with-windows ' + OnOff(AutostartBox.Checked) +
    ' --check-updates ' + OnOff(UpdatesBox.Checked);
  if Moved then
    Params := Params + ' --moved-from ' + QuoteArg(PreviousDir);
  Log('Running commander.exe ' + Params);
  Ready := Exec(ExpandConstant('{app}\commander.exe'), Params, '', SW_HIDE, ewWaitUntilTerminated, Code);
  if not Ready then
    Log('commander.exe --setup did not start: ' + SysErrorMessage(Code))
  else if Code <> 0 then
    Log('commander.exe --setup ended with ' + IntToStr(Code) + '; Commander''s log says why');
  Kept := not Ready or (Code <> LOST_PREFERENCES);
  Ready := Ready and ((Code = 0) or not Kept);
  OldStays := False;
  if Moved then begin
    if Ready and Kept then
      RemovePrevious(PreviousDir, PreviousUninstaller, ExpandConstant('{app}'))
    else
      Log('The Commander in ' + PreviousDir + ' stays, as the new one did not get all its settings');
    OldStays := FileExists(PreviousExe) and not SharesFiles(ExpandConstant('{app}'), PreviousDir);
    if OldStays then
      Log('The old program is still there: ' + PreviousExe);
  end;
  Kind := mbInformation;
  if not Ready then
    Kind := mbError;
  if (not Ready or not Kept or OldStays) and not WizardSilent then
    SuppressibleMsgBox(FinishText(Ready, Kept, OldStays), Kind, MB_OK, IDOK);
end;

procedure RegisterPreviousData(PreviousDataKey: Integer);
var
  Folders: TStringList;
begin
  Folders := TStringList.Create;
  try
    { Sorted, a folder comes before the ones in it. }
    Folders.Sorted := True;
    Folders.Duplicates := dupIgnore;
    if not Moved then
      Folders.CommaText := FoldersMade;
    Folders.AddStrings(NewFolders);
    SetPreviousData(PreviousDataKey, 'FoldersMade', Folders.CommaText);
  finally
    Folders.Free;
  end;
end;

procedure DeinitializeSetup;
begin
  if (NewFolders <> nil) and not IsInstalled then
    RemoveFolders(NewFolders);
end;

{ SafeToDelete keeps the uninstaller from offering a folder that is more
  than a configuration folder: a drive, the user's own folders or the
  program's. }
function SafeToDelete(const Dir: String): Boolean;
var
  D: String;
begin
  D := RemoveBackslashUnlessRoot(Dir);
  Result := IsFullPath(D) and (Length(D) > 3) and DirExists(D) and
    (CompareText(D, RemoveBackslash(ExpandConstant('{%USERPROFILE}'))) <> 0) and
    (CompareText(D, RemoveBackslash(ExpandConstant('{userdocs}'))) <> 0) and
    (CompareText(D, RemoveBackslash(ExpandConstant('{userdesktop}'))) <> 0) and
    (CompareText(D, RemoveBackslash(ExpandConstant('{userappdata}'))) <> 0) and
    (CompareText(D, RemoveBackslash(ExpandConstant('{localappdata}'))) <> 0) and
    (CompareText(D, RemoveBackslash(ExpandConstant('{app}'))) <> 0);
end;

{ Recycle moves a folder to the Recycle Bin, so a wrong click can be undone.
  Windows warns before it deletes a folder the Recycle Bin cannot take. }
procedure Recycle(const Dir: String);
var
  Op: TSHFileOpStruct;
  Res: Integer;
begin
  if not DirExists(Dir) and not FileExists(Dir) then
    Exit;
  Op.Wnd := 0;
  Op.wFunc := FO_DELETE;
  { Double zero at the end: a list of one name. }
  Op.pFrom := RemoveBackslashUnlessRoot(Dir) + #0;
  Op.pTo := '';
  Op.fFlags := FOF_ALLOWUNDO or FOF_NOCONFIRMATION or FOF_WANTNUKEWARNING;
  Op.fAnyOperationsAborted := 0;
  Op.hNameMappings := 0;
  Op.lpszProgressTitle := '';
  Res := SHFileOperation(Op);
  if Res <> 0 then
    Log('Could not move ' + Dir + ' to the Recycle Bin: ' + IntToStr(Res));
end;

procedure RecycleExcept(const Dir, Keep: String);
var
  Found: TFindRec;
  Names: TStringList;
  I: Integer;
begin
  if SameDir(Keep, Dir) then
    Exit;
  if not InDir(Keep, Dir) then begin
    Recycle(Dir);
    Exit;
  end;
  Names := TStringList.Create;
  try
    if FindFirst(AddBackslash(Dir) + '*', Found) then begin
      repeat
        if (Found.Name <> '.') and (Found.Name <> '..') then
          Names.Add(AddBackslash(Dir) + Found.Name);
      until not FindNext(Found);
      FindClose(Found);
    end;
    for I := 0 to Names.Count - 1 do
      RecycleExcept(Names[I], Keep);
  finally
    Names.Free;
  end;
end;

{ AskWhatToDelete asks whether the configuration folder goes too, focus on
  Keep folder, and whether Commander's settings and logs go; both are kept
  unless the user says otherwise. Nothing is asked when the uninstall is
  silent or the settings name no folder that may be deleted. }
procedure AskWhatToDelete;
var
  Folder: String;
  Form: TSetupForm;
  Instruction, Text: TNewStaticText;
  OwnBox: TNewCheckBox;
  DeleteButton, KeepButton: TNewButton;
  W: Integer;
begin
  ConfigToDelete := '';
  KeptFolder := SettingsFolder;
  DeleteOwn := False;
  if UninstallSilent then
    Exit;
  Folder := RemoveBackslashUnlessRoot(SettingsFolder);
  if not SafeToDelete(Folder) then
    Exit;
  Form := CreateCustomForm(ScaleX(440), ScaleY(200), False, False);
  try
    Form.Caption := 'Commander';

    Instruction := TNewStaticText.Create(Form);
    Instruction.AutoSize := False;
    Instruction.WordWrap := True;
    Instruction.Left := ScaleX(16);
    Instruction.Top := ScaleY(16);
    Instruction.Width := Form.ClientWidth - ScaleX(32);
    Instruction.Font.Style := [fsBold];
    Instruction.Caption := 'Also delete your configuration folder?';
    Instruction.Parent := Form;
    Instruction.AdjustHeight;

    Text := TNewStaticText.Create(Form);
    Text.AutoSize := False;
    Text.WordWrap := True;
    Text.Left := Instruction.Left;
    Text.Top := Instruction.Top + Instruction.Height + ScaleY(8);
    Text.Width := Instruction.Width;
    Text.Caption := Folder + ' has your buttons, your pictures, and the saved default settings of your devices. If you delete it, it goes to the Recycle Bin.';
    Text.Parent := Form;
    Text.AdjustHeight;

    OwnBox := TNewCheckBox.Create(Form);
    OwnBox.Left := Instruction.Left;
    OwnBox.Top := Text.Top + Text.Height + ScaleY(16);
    OwnBox.Width := Instruction.Width;
    OwnBox.Height := ScaleY(17);
    OwnBox.Caption := 'Also delete Commander''s settings and logs';
    OwnBox.Checked := False;
    OwnBox.Parent := Form;

    DeleteButton := TNewButton.Create(Form);
    DeleteButton.Caption := 'Delete folder';
    DeleteButton.ModalResult := mrOk;
    DeleteButton.Height := ScaleY(23);
    DeleteButton.Parent := Form;

    KeepButton := TNewButton.Create(Form);
    KeepButton.Caption := 'Keep folder';
    KeepButton.ModalResult := mrCancel;
    KeepButton.Cancel := True;
    KeepButton.Default := True;
    KeepButton.Height := ScaleY(23);
    KeepButton.Parent := Form;

    W := Form.CalculateButtonWidth([DeleteButton.Caption, KeepButton.Caption]);
    DeleteButton.Width := W;
    KeepButton.Width := W;
    KeepButton.Top := OwnBox.Top + OwnBox.Height + ScaleY(24);
    DeleteButton.Top := KeepButton.Top;
    KeepButton.Left := Form.ClientWidth - ScaleX(16) - W;
    DeleteButton.Left := KeepButton.Left - ScaleX(8) - W;
    Form.ClientHeight := KeepButton.Top + KeepButton.Height + ScaleY(16);

    Form.ActiveControl := KeepButton;
    if Form.ShowModal = mrOk then begin
      ConfigToDelete := Folder;
      KeptFolder := '';
    end;
    DeleteOwn := OwnBox.Checked;
  finally
    Form.Free;
  end;
end;

procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
var
  Folders: TStringList;
begin
  case CurUninstallStep of
    usUninstall:
      begin
        { Start with Windows goes only when it starts this program. }
        if RunNames(ExpandConstant('{app}\commander.exe')) then
          RegDeleteValue(HKEY_CURRENT_USER, RunKey, RunValue);
        RemoveUpdateFiles(ExpandConstant('{app}'));
        FoldersMade := GetPreviousData('FoldersMade', '');
        AskWhatToDelete;
      end;
    usPostUninstall:
      begin
        if DeleteOwn then begin
          RecycleExcept(ExpandConstant('{userappdata}\Commander'), KeptFolder);
          RecycleExcept(ExpandConstant('{localappdata}\Commander'), KeptFolder);
        end;
        if ConfigToDelete <> '' then begin
          Recycle(ConfigToDelete);
          RemoveDir(ExpandConstant('{app}'));
        end;
        Folders := TStringList.Create;
        try
          Folders.CommaText := FoldersMade;
          RemoveFolders(Folders);
        finally
          Folders.Free;
        end;
      end;
  end;
end;
