# Design draft: installer and portable zip for Commander

Status: approved on 2026-12-02, the proposed
answers below and the texts included. Built on 2026-12-02, see "As built";
tested with unit tests only. The installer has not been compiled or run
yet: the release workflow compiles it.

## Intent

From `v0.2.0-beta.1` a user gets Commander the way Windows software usually
comes: an installer, or a portable zip for those who want no install. The
bare `commander-windows-amd64.exe` stays, because every Commander already out
there updates itself from that asset. The device test stays a download of its
own.

## What Commander does today (read from the source)

- **Configuration folder**: `parseStart` (`cmd/commander/commander.go`)
  takes an optional folder, `--updated-from <version>`, or `--window` alone.
  Without a folder it uses `folder` from `%APPDATA%\Commander\settings.toml`.
  A folder argument is saved there and, when Start with Windows is on,
  written into the Run value. No folder at all: the message box "Start
  Commander once with your configuration folder: commander.exe <folder>".
- **Settings**: `folder`, `check_updates` (false when missing: the update
  check is off by default), `theme`.
- **Logs**: `%LOCALAPPDATA%\Commander\commander.log` and `window.log`, plus
  `WebView2\` there.
- **Start with Windows** (`internal/autostart`): value `Commander` under
  `HKCU\...\CurrentVersion\Run`, `"<exe>" "<folder>"` with Windows quoting;
  `Enabled(exe)` is true only when it names this exe.
- **Updater**: lists the last 20 releases of `Bananenbaas/commander`, takes
  the highest non-draft one (pre-releases count) above the running version
  that has `commander-windows-amd64.exe` and `SHA256SUMS.txt`. After a Yes:
  checks the exe's folder is writable, downloads to `<exe>.new-<n>`, checks the
  SHA-256, keeps `<exe>` as `<exe>.old-<n>`, puts the new file in its place, stops and
  starts `<exe> <folder> --updated-from <old>`. The name on disk is kept.
- **Run lock**: named mutex `Local\Commander-KB7`, held while Commander (or
  `kb7screen run`) drives the keyboard.
- **Resources**: `internal/icon/gen` writes the committed
  `cmd/commander/rsrc_windows_amd64.syso` (icon and manifest, `asInvoker`).
  No VERSIONINFO; `kb7screen` and `devicetest` have no resources.
- **Release** (`release.yml`, ubuntu): test, build three exes, license texts,
  `SHA256SUMS.txt`, VirusTotal (20 s apart), notes, `gh release create`.
  `commander-devicetest.exe` is not released yet.
- **Compatibility contract** (`docs/DEVELOPMENT.md`): `--updated-from`, the
  asset names `commander-windows-amd64.exe` and `SHA256SUMS.txt`, the
  `sha256sum` format, the tag scheme, removing `.old`/`.new` at start.

## Goals

1. `Commander-Setup-<version>.exe`: per-user install in
   `%LocalAppData%\Programs\Commander` or a folder the user chooses, no
   admin, Start menu shortcut, the
   question Start with Windows, the configuration folder chosen or created,
   an uninstaller and an entry in Windows' apps list.
2. `Commander-Portable-<version>.zip`: `commander.exe` with `config\` next to
   it; Commander then keeps its configuration, settings and log there.
3. The updater works for all three kinds of install and nothing changes for
   users who run the bare exe.
4. VERSIONINFO in every exe; a privacy statement in the installer and README.
5. A workflow that can take SignPath signing later without being rebuilt.

## Non-goals

Code signing now and its policy text; MSI, winget, Scoop or Store packages;
a machine-wide install in Program Files; an installer that downloads
anything or installs WebView2; layout files written by the installer (it
does not know the devices); moving an existing configuration folder; an
installer for `kb7screen` or the device test.

## Approaches

### Installer tool

| | Inno Setup 6 | WiX (MSI) | Own installer in Go |
|---|---|---|---|
| Per-user without admin | `PrivilegesRequired=lowest`, `{autopf}` becomes `%LocalAppData%\Programs` | possible, but per-user MSI has known pitfalls (ICE rules, `ALLUSERS=2`) | yes |
| Apps list, uninstaller | built in (HKCU uninstall key, `unins000.exe`) | built in | all to write and test |
| Custom page (folder) and questions | Pascal script, small | custom UI in WiX XML, heavy | all to write |
| Runs on GitHub Actions | `ISCC.exe` on `windows-latest` | `dotnet tool` on Windows | anywhere |
| Self-update of the exe | fine: the folder belongs to the user | MSI repair may put the old exe back (file version check) | fine |

**Recommendation: Inno Setup 6.** It does exactly the decided list with the
least code. MSI fights an exe that replaces itself, and an own installer is
a second program to maintain.

### Portable detection

| | `config\` folder next to the exe | marker file (`portable.txt`) |
|---|---|---|
| For the user | nothing to explain: the zip shows it | one more file whose meaning is hidden |
| Risk | a bare exe that happens to sit next to an unrelated `config\` turns portable | none |

**Recommendation: the `config\` folder, as decided**, with two guards: (1) a
folder argument that names another folder wins, and Commander is then not
portable at all; every existing start from the Run key, a shortcut or the
updater passes the folder, so those stay as they are; (2) the log says
`portable: using <path>` right after the start line. Order in `parseStart`:
`--window`; a folder argument; `config\` next to the exe; the settings.
Since 2026-12-25 there is a third: the Commander the installer put there is
never portable, whatever is next to it ("Program folder" below).

## Portable mode in Commander

When portable, Commander keeps its own files in `config\commander\`, not in
the root of `config\`: every `*.toml` directly in the configuration folder is
read as a layout, so `settings.toml` cannot live there.

| File | Installed and bare exe (today) | Portable |
|---|---|---|
| configuration folder | argument or settings | `<exe folder>\config` |
| settings | `%APPDATA%\Commander\settings.toml` | `config\commander\settings.toml` (no `folder` key) |
| logs | `%LOCALAPPDATA%\Commander\commander.log`, `window.log` | `config\commander\commander.log`, `window.log` |
| WebView2 data | `%LOCALAPPDATA%\Commander\WebView2` | unchanged, see open question 4 |

`internal/appdata` gets one switch (a base folder set at start, also in the
`--window` process, which finds `config\` the same way). A portable Commander
never calls `SaveFolder` and never writes `%APPDATA%`. Start with Windows is
off until the user switches it on; Commander then writes the Run value with
the path of `config\`, as it does today.

## The installer

`installer\commander.iss` in the repository, compiled with
`ISCC /DAppVersion=<version> /DSourceDir=<dist>`. Main settings:
`AppId=Bananenbaas.Commander` (never changed: Windows keys the uninstall
entry on it), `AppName=Commander`, `AppPublisher=Bananenbaas`,
`PrivilegesRequired=lowest`, `DefaultDirName={autopf}\Commander`,
`DisableDirPage=no`, `DisableProgramGroupPage=yes`,
`UninstallDisplayIcon={app}\commander.exe`, `AppMutex=Commander-KB7`,
`CloseApplications=no`, `WizardStyle=modern`.

The program folder is the user's choice (see "Program folder" below; up to
v0.3.0-beta.3 it was fixed). Files: `{app}\commander.exe` (the release's
`commander-windows-amd64.exe`, renamed), `{app}\commander-devices-<version>.exe`,
the license texts and
`THIRD-PARTY-NOTICES.txt`. The second program comes first: a Setup that breaks off
then leaves the old Commander with a file too many, and not a new one without its
file. The Setup removes no other file; Commander itself
removes what an update left (`docs/DEVELOPMENT.md`, the updater).
Shortcut: `{autoprograms}\Commander.lnk`, without an argument.

### Pages and questions, in order

1. **Before you install**: the privacy statement and the license line
   (`InfoBeforeFile`). No license to accept: GPL asks no acceptance for use.
2. **Program folder** (Inno's own page for it, `wpSelectDir`): one folder
   field with Browse. Default: the folder Commander is installed in now,
   otherwise `{autopf}\Commander`.
3. **Configuration folder** (custom `CreateInputDirPage`): one folder field
   with Browse. Default: the `folder` in `%APPDATA%\Commander\settings.toml`
   when it exists and the folder is there (so
   `D:\Bananenbaas\kb7-commander-sc` is offered as it is); otherwise
   `{userdocs}\Commander`. The script only reads the line `folder = "..."`
   and falls back to the default when it cannot. A missing folder is
   created. An existing folder is never changed.
4. **Start with Windows** (tasks page): one checkbox. Ticked on a first
   install; on a reinstall ticked when the Run value names `commander.exe`
   in the folder Commander is installed in now.
5. **Ready to install**: Inno's summary.
6. **Installing**. When Commander runs, the `AppMutex` check asks the user
   to quit it from the tray first. The installer never closes Commander
   itself: a Save to the KB7 that is cut off needs the keyboard replugged.
7. **Finished**: checkbox "Start Commander now", ticked.

After the files are in place the installer runs
`commander.exe --setup "<folder>" --start-with-windows on|off` (hidden,
waits). This new switch saves the folder in the settings and writes or
removes the Run value through `internal/autostart`, then exits without
taking the run lock: the TOML and the Windows quoting stay in tested Go, not
copied into Pascal. Only the installer uses it.

**A user who already runs the bare exe**: the installer offers their
folder. Ticking Start with Windows moves the Run value to the installed exe;
unticked, a Run value naming another exe is left alone. The old exe stays on
disk; the README says it can be deleted.

### Program folder (2026-12-25)

**What the page refuses**, each with one message and the page left open:

- a folder where the user can't save files. The script tries it: it makes the
  folders that are missing, writes a file, and removes all of that again. When
  the Setup itself runs with administrator rights, the try says nothing about
  the user's own rights, so Program Files is refused without one. Commander's
  updates need such a folder;
- a folder with a `commander.exe` that the Setup didn't install. It can be
  another program's, which the Setup would write over and remove on uninstall.
  It can also be the portable version: installing there would end that
  version, and Commander would no longer read the settings in
  `config\commander`;
- a folder that is used for other things: a drive's root, the Windows folder
  and all in it, Program Files, `%LocalAppData%\Programs`, the user's profile,
  Documents, Desktop, `%APPDATA%`, `%LOCALAPPDATA%` or `%ProgramData%` itself,
  and a folder that has a `LICENSE.txt`, an `OFL-*.txt` or a
  `THIRD-PARTY-NOTICES.txt`. The
  Setup has files with those names, so it would write over the other
  program's and remove them on uninstall. Other files don't matter, as for the
  configuration folder. The Setup has a `commander-devices-<version>.exe` too. A file with
  exactly that name and another SHA-256 counts, as the Setup would write over it. The same
  file doesn't: one that stayed behind would make the Setup refuse its own default folder.
  The release gives the Setup the name and the SHA-256 (`DevicesFile`, `DevicesSum`);
- the configuration folder the next page offers, or a folder in it, and the
  folders with Commander's own settings and logs. The configuration folder's
  page in its turn refuses a folder that holds the program folder, unless the
  settings already name it.

The folder Commander is installed in now is only tried. On a first install the
default folder is tried too, and refused when it has a `commander.exe` or one of
the Setup's text files: the Setup didn't put them there, and would write over
them. A silent install into a refused folder, with `/DIR` or without, ends before
anything is installed.
`DirExistsWarning=no`: a folder that is there is fine, and Inno's question
about it would stop a silent install.

**Who can change the program.** In the default folder only this user,
administrators and Windows can change files. On most other drives, everyone who
can sign in to the PC can, and could replace `commander.exe`, which then runs
under this user's account. So:

- **A folder the Setup makes** outside the user's profile gets its own rights:
  this user, administrators and Windows can change files, other accounts can only
  read and start them (`CreateProtected`). The folder is made with those rights in
  one call, so nobody can put a file in it before. That also goes when the next
  page makes a configuration folder in it first (`MakeConfigFolder`). New files take the rights over,
  so updates, moves and the uninstaller work as anywhere else. The folders above
  it get the rights Windows gives them. The Setup makes the folder at the start
  of the install (`PrepareProgramFolder` in `ssInstall`), before anything is
  installed. That is the last step where `Abort` ends every kind of install,
  silent or not. Inno then sees a folder that was there, so the Setup itself
  notes the folders it made (`FoldersMade`, in the apps list entry). The
  uninstaller removes those that are empty, and so does a Setup that stops
  halfway. When a link has taken the place of one of them, for example because
  the user moved the folder, the link and the folders above it stay (`LinkIn`):
  Windows would remove the link itself, also when its target has files, and
  Inno's RedirectionGuard doesn't prevent that.
- **A folder that exists** keeps its rights.
- **When another account can still change files there**, the page asks once whether
  to use the folder. Setup reads the real rights: of the folder itself and, as
  someone who can rename a folder above it can put another one in its place, of
  every folder above it. For a missing folder it makes the folder for the try
  above and reads what it got. A drive without rights, such as exFAT, counts as
  open to everyone. When Windows doesn't tell the rights of one of these folders,
  the page asks the same question and says that it can't check them. The folder
  Commander is in now is not asked about, as the user chose it before. For that
  folder, and in a silent install, only the log says it.

**Once more at Install.** The page makes a missing folder to try it and removes
it again, so until the user selects Install another account can make a folder
with that name and with rights of its own. Install therefore looks again
(`ProblemBeforeInstall`). It stops when the folder was missing on the page and is
there now, unless the page for the configuration folder made it. It also stops
when the answer about other accounts is another one than on the page: no, yes, or
can't check. The Ready page then stays open with a message, and the user can go
back and choose again. When the folder can't be made any more, the message is
the page's own one about a folder where Commander can't save files.

- The folder of an installed Commander that is still there is not looked at
  again: an update asks and says nothing new.
- A silent install does the same check in `ssInstall`. When it stops, it shows
  nothing, writes the reason in Setup's log and ends with exit code 3.
  Commander's own updates don't run the Setup.
- Making the folder fails when it is there, so nobody can get in between that
  look and the install either. The Setup then shows the same messages, but
  closes, because there is no way back from that step.
- `PrepareToInstall` is not used. Inno adds "Setup cannot continue. Please click
  Cancel to exit." to its message, and a silent install without
  `/SUPPRESSMSGBOXES` waits there for a click.

`CHANGE_RIGHTS` in the script are the rights to add a file or a folder, to delete
and to take over the rights; `REPLACE_RIGHTS`, for the folders above, those to
rename or delete a folder and to take over its rights. A drive itself can't be
renamed, so its right to delete doesn't count.

Other accounts are all but this user, administrators, Windows' own accounts and
sandboxed apps. The script reads the rights as SDDL text and leaves out entries
that forbid something, so it can ask when nothing is wrong, but not the other
way around. `RightsMask` must know every two-letter code for a right that counts
here, those for registry keys too: Windows also writes them for a folder.
`TestInstallerKnowsTheRightsWindowsWrites` compares the script with Windows.

After a new installation of Windows the user has another identity: a protected
folder on a second drive then lets them read, and only an administrator can
change files there, as in an old user profile.

**Settings next to the program.** With the program in
`C:\Example\Commander` and the settings in `C:\Example\Commander\config`, the folders
look like the portable version. `portableStart` (`installed_windows.go`) therefore asks the apps list entry
first: when its `InstallLocation` is the folder of the exe, Commander is
installed, in the tray and in the `--window` process alike. The folder may be
written in another way there, or reached through a link: the two are the same
when Windows says they are the same folder. An entry that can't be read counts
as none, and the tray, the window and `--setup` each say so in their log.

Up to v0.3.0-beta.3 an installed Commander with such a `config\` ran as
portable and saved its settings in `config\commander\settings.toml`. When the
installed Commander uses that `config\`, also when a link leads to it,
`takeOverSettings` (`portable.go`)
takes over the preferences in that file into `%APPDATA%` once, with the
folder added as it was given, and renames the file to `settings.toml.old`. An earlier file with
that name stays: the new one is then `settings.toml.old-2`, and so on. When
another file took the place of the one that was read, it gets its name back and
nothing is taken over. The take-over runs at the
start and before `--setup` saves the Setup's choices, so those win; after a
move `--setup` also looks in the old program folder. When
either file can't be read or the save fails, both stay as they were and the
log says why. `--setup` then ends with 3 when the choices themselves are saved, and
the Setup says that some settings were not kept.

Other accounts may be able to write to that folder, or the file may come from
someone else, so only these keys come over, and only with a value Commander
would save itself: `theme`, `side_width`, `show_disconnected_devices`, `battery_tray`,
`battery_own_icon`, `follow`, `profile_order`, and in `[devices]` the names, the devices
switched off, and their order, of devices Commander knows. A device that is off in `%APPDATA%`
stays off. A key that is missing keeps what `%APPDATA%` has. One more key only
adds to it: `plugin_confirm`, the actions of plugins that Commander knows as
dangerous. Without it, a button could run such an action at one tap after the
plugin stopped calling it dangerous. The worst a made-up list can do is that a
button has to be held for no reason. Only valid ids are added, up to 256 actions
of a plugin and 100 plugins. What doesn't fit isn't dropped: past 256 actions the
plugin gets the mark `*`, and every action of it has to be held. Past 100
plugins that goes for every plugin. Everything else
stays as it is in `%APPDATA%`: the check for updates, the log's folder, detail
and size, the leftovers of a moved folder and the plugins allowed. The old yes in `plugins/settings.toml` counts for nothing either, whether the
take-over works or not (`docs/PLUGINS.md`), so a plugin allowed only in the
portable settings asks again when it is switched on. A file over 64 KiB, or with
more than 1000 brackets, braces and dots, is refused, because a file made for it
could end Commander (`docs/code/appdata.md`). So is a link in place of the file,
of `config\commander` or of `config\`.

**Another folder than before.** Windows has one apps list entry for the
`AppId`, and the Start menu one shortcut, so the old uninstaller must not run:
it would remove both, also when the new install then fails. The Setup installs
first. The old program goes only when Setup has finished the new one and
`commander.exe --setup` ended well (`RemovePrevious` in `ssPostInstall`), so a
move that fails halfway leaves a Commander that works:

- canceled or failed while the files are copied: Setup takes the new files
  back, and the old program, its entry, its shortcut and its Run value were not
  touched;
- `--setup` didn't start or failed: both programs stay. The entry and the
  shortcut name the new one;
- `--setup` ended with 3: both stay, and the new one is set up. A second Setup
  doesn't look in the old folder any more, so the message asks the user to set
  those settings again;
- `commander.exe` can't be removed from the old folder: both stay, and the new
  one is set up.

In the last three cases the Setup says so when the new install is done, except in
a silent install, where only the log does. When `--setup` didn't start or failed,
the same message says that the choices aren't all saved, also without a move. It
tells the user to set them again, because a second Setup shows what is saved, not
what was chosen the first time. One gap is left: when Windows refuses
the apps list entry after the shortcut was written, Setup takes back the
shortcut too. The old program still works, but must be started from its folder.

`RemovePrevious` deletes `commander.exe` first. When that fails, for example because
another Windows session runs it, everything else stays too, so the old Commander keeps
working. Then it deletes by name what the Setup ever put there: the license texts and the uninstaller the apps list named before the install. A
file added to `[Files]` must be added to that list too. It also deletes the
files that are noted in the settings (`docs/DEVELOPMENT.md`), and the folder when it
is then empty. `commander-devices-<version>.exe` is one of those: its name changes,
and `commander.exe` notes it with its SHA-256 at every start and at `--setup`. One with
another content stays. It does nothing when the old folder is the new one in another spelling
(`SharesFiles` tries that with a file, and counts them as one when it can't), or when a link leads there: Inno's RedirectionGuard
doesn't let Setup follow links a user made.

`commander.exe --setup` gets
`--moved-from "<old program folder>"`, so that Start with Windows off also
removes a Run value that still names the old program.

**Uninstall.** It works from `{app}`, so it follows the choice. Inno removes
the program folder only when it is empty, so a configuration folder in it
stays, unless the user picks **Delete folder** in the second question.

## The updater per kind of install

| Kind | How Commander tells | What the update does |
|---|---|---|
| Installed | the key `HKCU\...\Uninstall\Bananenbaas.Commander_is1` exists and its `InstallLocation` is the exe's folder | as today; after the swap it also writes the new version to `DisplayVersion` of that key, so the apps list stays right (a failure is only logged) |
| Portable | not installed, `config\` next to the exe and no folder argument for another folder | as today; the restart passes `config\` as folder, which the new exe recognizes as portable and does not save |
| Bare exe | neither | exactly as today |

All three download the same asset, `commander-windows-amd64.exe`, and keep
their own file name on disk. The asset list only grows, so Commanders up to
`v0.1.0-beta.10` keep finding their update. `update.Pick` ignores assets it
does not know, and `SumFor` finds its line among more lines.

## Release assets for v0.2.0-beta.1

| Asset | New | Notes |
|---|---|---|
| `Commander-Setup-0.2.0-beta.1.exe` | yes | the installer |
| `Commander-Portable-0.2.0-beta.1.zip` | yes | `commander.exe`, `config\` (empty), `README.txt`, license texts |
| `commander-windows-amd64.exe` | no | the bare exe; **the name must never change** (update path) |
| `commander-devicetest.exe` | yes | separate download, as before outside releases |
| `kb7screen-windows-amd64.exe`, `kb7screen-linux-amd64` | no | unchanged |
| `SHA256SUMS.txt` | no | now lists every file above |
| `LICENSE.txt`, `OFL-*.txt`, `THIRD-PARTY-NOTICES.txt` | no | unchanged |

The version in file names is the tag without its `v`. The zip is made with
`System.IO.Compression.ZipFile`, which keeps the empty `config\` folder
(`Compress-Archive` drops empty folders).

### Release files since 2026-12-04

From the release after v0.2.0-beta.2 on, the loose files are packed, so a
release has seven files (eight up to v0.3.0-beta.2, with the write test,
`commander-writetest.exe`, which is part of the device test since). After
v0.4.0-beta.2 `commander-devices-<version>.exe` makes it eight again:

| Asset | In `SHA256SUMS.txt` | Notes |
|---|---|---|
| `Commander-Setup-<version>.exe` | yes | the installer |
| `Commander-Portable-<version>.zip` | yes | as above, license texts included |
| `commander-windows-amd64.exe` | yes | the bare exe; **the name must never change** (update path) |
| `commander-devices-<version>.exe` | yes | the second program; the version is that of the release in which it last changed |
| `commander-devicetest.exe` | yes | the device test |
| `kb7screen-cli.zip` | yes | `kb7screen-windows-amd64.exe`, `kb7screen-linux-amd64` (with its executable bit), the license texts; flat |
| `LICENSES.zip` | no | `LICENSE.txt`, the four `OFL-*.txt`, `THIRD-PARTY-NOTICES.txt`; flat |
| `SHA256SUMS.txt` | no | **the name must never change** (update path) |

## CI steps

`release.yml` becomes three jobs, so signing can slot in between them later.
Since the second program there is a fourth, `rust`, before them; `docs/DEVELOPMENT.md`
describes all four.

1. **build** (ubuntu, as today): vet, test, run the resource generator with
   the tag (see VERSIONINFO), build the four exes, upload `dist\` as a
   workflow artifact (`actions/upload-artifact`, pinned by SHA like the
   other actions).
2. **package** (`windows-latest`): download `dist\`; install Inno Setup from
   a pinned `innosetup-6.x.y.exe` URL whose SHA-256 is written in the
   workflow, checked before it runs
   (`/VERYSILENT /SUPPRESSMSGBOXES /NORESTART /CURRENTUSER`); do not rely on
   whatever the runner image holds. `ISCC.exe` builds the Setup; PowerShell
   builds the zip; upload both.
3. **publish** (ubuntu): download everything, `sha256sum` all release files
   into `SHA256SUMS.txt`, VirusTotal as today (with seven files about two and
   a half minutes of waiting), notes, `gh release create` with the new files.

The notes' Downloads part gets a line per kind (proposed): "Most users:
the Setup. No install: the portable zip. Already running Commander: it
updates itself." Later, with SignPath: sign the four exes between build and package, then
the Setup between package and publish. Checksums are made after the last
signing, which this order already gives. Signing Inno's uninstaller needs
`SignTool` during compile, which does not fit SignPath's flow as is: to be
settled when signing starts.

## VERSIONINFO

`internal/icon.Syso` gets an RT_VERSION (type 16) resource next to the icon
and manifest. The generator takes `-version <tag>` and writes a `.syso` for
`cmd/commander`, `cmd/devicetest` and `cmd/kb7screen`. The committed files
carry `0.0.0.0` / `dev`; the release build regenerates them with the tag
and does not commit them. `kb7screen` and `devicetest` get the version block
only (and the icon for devicetest, if wanted), not the manifest,
so their behavior does not change.

| Field | commander.exe | commander-devicetest.exe | kb7screen.exe |
|---|---|---|---|
| CompanyName | Bananenbaas | Bananenbaas | Bananenbaas |
| ProductName | Commander | Commander | Commander |
| FileDescription | Commander | Commander device test | kb7screen command line |
| FileVersion, ProductVersion (text) | `0.2.0-beta.1` | same | same |
| FILEVERSION (numbers) | `0.2.0.0` | same | same |
| OriginalFilename | commander.exe | commander-devicetest.exe | kb7screen.exe |
| LegalCopyright | Copyright 2026 Bananenbaas. GPL-2.0-or-later. | same | same |

A pre-release keeps `.0` as fourth number: numbers cannot express "beta",
the text fields carry it. The Setup gets the same through Inno's
`VersionInfo*` directives.

## Uninstall

Inno's uninstaller (`{app}\unins000.exe`, also reached from the apps list)
first asks its own question, in Inno's box with Windows' Yes and No buttons,
then checks the mutex, as Setup does, then asks the second question below.

Removed: `{app}\commander.exe`, the files an update noted in the settings
(`update_new`, `update_old`) and the second programs noted there (`devices_files`,
with the noted SHA-256) when they are in `{app}`, the note about an update
(`commander.exe.update`), the license texts, the
uninstaller itself and the `{app}` folder when empty; the Start menu
shortcut; the uninstall key; the Run value `Commander`, only when it names
`{app}\commander.exe`.

An update from inside Commander doesn't replace the uninstaller. That of v0.4.0-beta.1 and
v0.4.0-beta.2 doesn't know `devices_files`, so after later updates it leaves
`commander-devices-<version>.exe` and `{app}` behind. Running a newer Setup once before
the removal replaces it.

Kept unless the user chooses otherwise: the configuration folder, and
`%APPDATA%\Commander` (settings) and `%LOCALAPPDATA%\Commander` (logs,
WebView2 data). The configuration folder holds buttons, pictures and the
saved default settings of each device, which nothing else has. The second
question shows its full path, and its focus is on Keep folder; a checkbox on
it, off, also deletes Commander's settings and logs. A configuration folder in
`%APPDATA%\Commander` or `%LOCALAPPDATA%\Commander` that the user keeps stays:
everything beside it goes, and the folders it is in stay (`RecycleExcept`).
Deleted folders go to
the Recycle Bin (`SHFileOperation` with undo, from the uninstaller's
script), so a wrong click can be undone. At the end Inno shows its fixed
"Commander has been uninstalled.", without the path of a kept folder.

## Privacy statement

> Commander contacts one service by itself: GitHub, to check for a newer
> version. The installer has the box "Check for updates automatically",
> ticked. You can switch it off in Settings at any time. A Commander not
> installed by the Setup (the portable zip or the bare program) has the
> check off until you switch it on in Settings or the system tray menu. The request
> carries only the name and version of Commander. Commander sends no usage
> data and no crash reports. Every download of this release is built by
> GitHub Actions from the public source code.

The sentences on the installer's question were decided on 2026-12-02, to
match decision 2: the Setup ticks the box, while `check_updates` is false
when missing, so the portable zip and the bare program start with the check
off.

Shown on the installer's first page, in the README and in the portable
`README.txt`. Before it ships: confirm that the WebView2 window makes no
requests of its own (SmartScreen, for one), so the first sentence is
measured, not assumed.

## Inno Setup's license

Inno Setup is free under its own permissive license (Jordan Russell, Martijn
Laan): any use, commercial included. Its order page asks for-profit users
above USD 5000 a year to buy a license, not non-commercial users; Commander
is a personal, non-commercial GPL project. Inno Setup is only a build tool:
nothing of it is in `commander.exe`. The Setup exe holds Inno's runtime,
which keeps its copyright notice ("About Setup"), as the license asks; it
puts no condition on the installers built with it.

## Texts a user reads (all proposed)

Following `docs/UI-TEXT.md`: English, sentence case, no em or en dash, no
"please". Inno's built-in texts on these pages are overridden in
`[Messages]` / `[CustomMessages]`; texts not listed stay Inno's English
default. The texts for the program folder, and the ones on pages 3 and 5 that
name it, were added on 2026-12-25 and are proposals; the rest is approved.

| Where | Text |
|---|---|
| Setup window title | Install Commander |
| Page 1 heading | Before you install |
| Page 1 subheading | What Commander does with your data. |
| Page 1 body | the privacy statement, then: "Commander is free software under the GPL 2.0 or later. The license is in LICENSE.txt next to the program." |
| Page 2 heading | Program folder |
| Page 2 subheading | Where Commander will be installed. |
| Page 2 body, above the field | Commander will be installed in this folder. If the folder doesn't exist, it will be created. |
| Page 2 body, at the field | Commander updates itself in this folder, so choose one where you can save files. |
| Page 2, another commander.exe | There's already a commander.exe in {path}. Choose another folder. |
| Page 2, can't save there | Commander can't save files in {path}. Choose another folder. |
| Page 2, used for other things | Commander needs a folder of its own, and {path} is used for other things. Choose another folder. |
| Page 2, settings folder | Commander keeps its settings in {path}. Choose another folder for the program. |
| Page 2, log folder | Commander keeps its logs in {path}. Choose another folder for the program. |
| Page 2, other accounts can change files there | Use this folder for Commander? / People with another account on this PC can change files in {path}. They could replace Commander with another program. Buttons: Use this folder, Choose another folder |
| Page 2, the rights can't be read | Use this folder for Commander? / The Setup can't check who can change files in {path}. If people with another account on this PC can, they could replace Commander with another program. Buttons: Use this folder, Choose another folder |
| Ready page, the program folder isn't the same any more | The program folder changed since you chose it. Go back and choose it again. |
| Page 3 heading | Configuration folder |
| Page 3 subheading | Where Commander keeps your buttons, pictures and settings. |
| Page 3 body | Commander uses this folder. If it does not exist, it is created. If you already use this folder, your settings are kept. Commander sorts files from an older version into new subfolders. It first puts a copy of them in a subfolder named backup. Your other files stay where they are. |
| Pages 2 and 3, button | Browse... |
| Page 3, holds the program folder | The configuration folder can't be the program folder, {path}, or contain it. Choose another folder. |
| Page 4 heading | Start with Windows |
| Page 4 checkbox | Start Commander when I sign in to Windows |
| Page 4 note | You can change this later in Commander's Settings. |
| Page 5 heading | Ready to install |
| Page 5 body | Commander is installed in {app}. |
| Page 5 body, another folder than before | Instead of the line above: Commander will be moved from {old path} to {app}. Your settings are kept. |
| After the install, `--setup` failed | Commander is now installed in {app}. Could not save all your choices. Run the Setup again and set the configuration folder, Start with Windows and the update check once more. (The first sentence is on a line of its own. Button: OK) |
| After the install, preferences not taken over | Commander is now installed in {app}. Could not keep some of your settings, such as the theme and device names. Set them again in Commander. (The first sentence is on a line of its own. Button: OK) |
| After a move, the old program is still there | Commander is now installed in {app}. The old program is still there: {old path}\commander.exe. When the new one works, you can delete the old one. (The first sentence is on a line of its own. When `--setup` failed or some settings were not kept, the two sentences about that are on a line in between. Button: OK) |
| Page 7 heading | Commander is installed |
| Page 7 checkbox | Start Commander now |
| Buttons | Back, Next, Install, Finish, Cancel |
| Cancel question | Stop installing Commander? Nothing has been installed yet. Buttons: Stop, Continue |
| Commander running (Setup) | Commander is running. Quit it from its icon in the notification area, then choose OK. |
| Folder cannot be made | Could not create the folder {path}. Choose another folder. |
| Uninstall question 1 | Uninstall Commander? The program, its shortcut and Start with Windows are removed. Inno's own box, buttons: Yes, No (Windows' buttons) |
| Uninstall question 2, instruction | Also delete your configuration folder? |
| Uninstall question 2, text | {path} holds your buttons, pictures and the saved default settings of your devices. It goes to the Recycle Bin. |
| Uninstall question 2, checkbox | Also delete Commander's settings and logs (off) |
| Uninstall question 2, buttons | Delete folder, Keep folder (focus on Keep folder) |
| Commander running (uninstall) | Commander is running. Quit it from its icon in the notification area, then choose OK. |
| Uninstall done | Commander has been uninstalled. (Inno's fixed message, also when the folder is kept; no path) |
| Apps list name / publisher | Commander / Bananenbaas |
| Portable `README.txt` | Commander, portable. Start commander.exe. Commander keeps your buttons, pictures and settings in the config folder next to it, and its log in config\commander. To move Commander, move this whole folder. Start with Windows is off; switch it on in Commander's Settings. Updates replace commander.exe in this folder. Then the privacy statement. |
| Commander: Settings, under Configuration folder (new) | Portable: Commander keeps its settings and log in this folder. (portable only) |
| Commander: first log lines (log, not UI) | `portable: using <path>` |

The `--setup` switch shows no window. The update texts of Commander
("Update Commander from ... to ...?", "Commander can't update itself in
this folder...") stay as they are: all three kinds of install can update.

## Risks for existing users

- **Asset name**: if the release ever stops publishing
  `commander-windows-amd64.exe` or `SHA256SUMS.txt`, every Commander out
  there stops updating. The new assets are only added.
- **An unrelated `config\` next to a bare exe** that is started without an
  argument turns it portable after the update: other folder, empty
  settings. Guarded as above; still a change for that rare user.
- **Two copies**: a user who installs while keeping the bare exe has two
  Commanders sharing `%APPDATA%\Commander\settings.toml`. Only one can run
  (mutex); the Run value decides which starts.
- **First start in a new, empty folder**: today `layout.Load` refuses a
  folder without `*.toml` files ("no *.toml layout files"), so a fresh
  install would start with the red dot. This must be checked, and fixed in
  Commander if needed, before the installer ships.
- **Uninstall deletes `%APPDATA%\Commander`**, which a bare exe on the same
  account also uses: after uninstalling, that exe asks for its folder once.

## Open questions

1. Asset names: `Commander-Setup-0.2.0-beta.1.exe` and
   `Commander-Portable-0.2.0-beta.1.zip` (capitals, version without `v`)?
2. Should the installer also ask "Check for updates automatically"? Today
   it is off until switched on, and the privacy text says so.
3. Uninstall: remove `%APPDATA%\Commander` and `%LOCALAPPDATA%\Commander`,
   or keep the settings for a later reinstall?
4. Portable: may WebView2's data stay in `%LOCALAPPDATA%\Commander\WebView2`
   (large, tied to the PC), or must a portable Commander leave nothing
   outside its folder?
5. `commander-devicetest.exe` in this release's assets, or still only by
   hand?
6. VERSIONINFO: FileDescription texts as in the table, and an icon for the
   device test?
7. The Commander window text "Portable: ..." in Settings: wanted, or only
   the log line?

## Decisions (2026-12-02)

1. Asset names: `Commander-Setup-<version>.exe` and
   `Commander-Portable-<version>.zip`; `commander-windows-amd64.exe` and
   `SHA256SUMS.txt` stay in every release.
2. The installer asks about the update check: on by default, with the
   privacy sentence beside it.
3. Uninstall keeps settings and logs unless the user ticks the box to
   remove them.
4. Portable keeps everything in its folder, WebView2's data included.
5. The device test is in this release.
6. VERSIONINFO as in the table above; the device test gets the helmet icon.
7. Settings shows a "Portable" line for the portable version.

Decided later on 2026-12-02, after the build:

8. The privacy statement says that the installer asks about the update
   check with the box ticked, and that it can be switched off in Settings
   at any time.
9. The uninstaller's first question is Inno's own box with Windows' Yes and
   No buttons.
10. The end message is Inno's fixed "Commander has been uninstalled.",
    without the path of the kept folder.
11. The checkbox "Also delete Commander's settings and logs" on the second
    question is approved.

Inno Setup's license (jrsoftware.org/files/is/license.txt, read
2026-12-02): free for non-commercial use, also on CI; commercial users (for
profit, or over USD 5000 a year, donations included) are asked, not
required, to buy a license. No conditions on the installers it builds.

## As built

- **Empty folder.** `layout.Load` accepts a folder without `*.toml` files:
  Commander then runs with zero profiles, as with one empty profile, and the
  window can add the first. `layout.LoadLayouts`, which `kb7screen` uses,
  still refuses such a folder.
- **Portable.** `cmd/commander/portable.go` finds `config\` next to the exe;
  `appdata.SetPortable` moves the settings, both logs and the WebView2 data
  to `config\commander` (decision 4, so the WebView2 row of the table above
  no longer holds). The `--window` process finds `config\` the same way. An
  argument naming that same `config\` stays portable. `SaveFolder` refuses
  while portable, and the settings have no `folder` key. The log says
  `portable: using <folder>` after its start line, and Settings shows
  "Portable: Commander keeps its settings and log in this folder." under the
  folder (`settingsInfo.portable`).
- **Setup switch.** `cmd/commander/setup.go`. Besides `--start-with-windows`
  it takes `--check-updates on|off` (decision 2); both are optional. The
  folder must be a full path; it is created when missing. Off removes the
  Run value only when it names this program, so a bare exe's stays. The result goes to `commander.log`,
  never to a message box, and the exit code is 1 when a choice was not saved and 3 when only the preferences were not taken over. The
  installer logs a failure, tells the user (since 2026-12-25) and finishes.
- **Apps list version.** After an update has started the new program,
  `installed_windows.go` writes the tag without its `v` to `DisplayVersion`
  of `Bananenbaas.Commander_is1`, only when its `InstallLocation` is the
  exe's folder. A failure is only logged.
- **VERSIONINFO.** `internal/icon/version.go` writes the block into the
  `.syso` files; `gen/main.go -version <tag>` is run by the release build
  and its result is not committed. The Setup's own description is
  "Commander".
- **Installer.** `installer/commander.iss` for Inno Setup 6.7.4, pinned in
  the workflow by URL and SHA-256. The update check sits on the Start with
  Windows page as a second checkbox, "Check for updates automatically", with the first
  sentence of the privacy statement and the one on the request under it;
  that page has no
  subheading. A first install ticks both boxes; a reinstall follows the Run
  value and `check_updates` in the settings.
- **Uninstall.** Inno's uninstaller asks its own Yes/No question
  (`ConfirmUninstall`) before it checks the mutex (decision 9). At the end
  it always shows its own `UninstalledAll` ("Commander has been
  uninstalled.", decision 10). The second question is a form of the
  script: the approved text and path, Delete folder and Keep folder (focus
  and Enter on Keep folder), and the checkbox "Also delete Commander's
  settings and logs" (decisions 3 and 11), off. Without a usable folder in the settings
  (missing, not a full path, a drive, the user's own folders or the
  program's) and in a silent uninstall, the form is not shown and only the
  program goes. What is deleted goes to the Recycle Bin through
  `SHFileOperationW`.
- **Release.** `release.yml` has the three jobs above. The zip has its files
  at its root; the step fails when the zip has no `config/` entry.
  `SHA256SUMS.txt` lists the Setup, the zip and the four executables, not
  the license texts, as before.
- **Release, 2026-12-04.** From the release after v0.2.0-beta.2 on, a
  release has eight files, not fourteen: the publish job packs the license
  texts into `LICENSES.zip` and the two `kb7screen` executables with
  the same texts into `kb7screen-cli.zip`. `SHA256SUMS.txt` lists the Setup,
  the portable zip, the three Commander executables and
  `kb7screen-cli.zip`. The Setup and the portable zip keep their loose
  license texts. The notes are short and built by
  `.github/scripts/release_notes.py` from the `### Highlights` of the
  version in `CHANGELOG.md`. See the table "Release files since
  2026-12-04" above.

Still open:

- The WebView2 check of "Privacy statement" above is not done.
- On 2026-12-28 a copy of the Setup ran with another `AppId`, folders of its own and a
  stand-in for `commander.exe`: a first install, the question about other
  accounts, a folder that changed before Install, a move, an update, silent
  installs, a cancel at the end and while files are copied, and the silent uninstall.
  Another account was imitated with rights for all accounts. The Setup itself, a
  drive of its own, a folder made by a real second account and the uninstaller's
  questions still need a desktop check.
- Compiling the script, installing Inno Setup on the runner, the zip, and
  the uninstaller's form and Recycle Bin are first seen when the workflow
  and the Setup run; then the desktop check of install, reinstall over a
  bare exe, update and uninstall.
