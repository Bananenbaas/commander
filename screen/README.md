# kb7screen

`kb7screen` puts your own buttons on the touchscreen of the Turtle Beach
Command Series KB7 and carries out what they do on your computer, without
Swarm II. Each of the keyboard's five profiles can have its own buttons, with
your own pictures or a built-in style (a colored frame, a symbol and a title
in a condensed font). A button presses a key or a combination, plays a sequence
of keys with pauses, starts a program, or opens a website, file or folder. The
program can switch the keyboard to a profile while a given program runs, for
example a game.

The design and the measurements behind it are in
[`docs/design/screen-app.md`](../docs/design/screen-app.md) and
[`docs/PROTOCOL.md`](../docs/PROTOCOL.md).

## Download

Ready-built executables are on the
[releases page](https://github.com/Bananenbaas/commander/releases):

| File | What |
|---|---|
| `Commander-Setup-<version>.exe` | the installer of Commander (see "Installed, portable or bare" below) |
| `Commander-Portable-<version>.zip` | Commander without an install: `commander.exe` with an empty `config` folder next to it |
| `commander-windows-amd64.exe` | Commander, the system tray program (see below), as a bare exe; installed and portable Commanders update from this file |
| `commander-devicetest.exe` | the device test, to help add a device |
| `kb7screen-cli.zip` | the command line: `kb7screen-windows-amd64.exe` for Windows, `kb7screen-linux-amd64` for Linux (not yet run on a keyboard) and the license texts |
| `LICENSES.zip` | the licenses: `LICENSE.txt` of the program, `OFL-BarlowCondensed.txt`, `OFL-Orbitron.txt`, `OFL-Rajdhani.txt` and `OFL-ShareTechMono.txt` of its built-in fonts, `THIRD-PARTY-NOTICES.txt` of the libraries built into the executables |
| `SHA256SUMS.txt` | the SHA-256 of each file above except `LICENSES.zip` |

Rename the executables as you like, for example to `commander.exe` and
`kb7screen.exe`; the examples below use those names. Check a download against
its SHA-256 with `Get-FileHash <file> -Algorithm SHA256` in PowerShell (or
`sha256sum` on Linux), and see the release notes, under "SHA-256 checksums
and VirusTotal", for the VirusTotal scans. The files are not
code-signed, so Windows SmartScreen may ask before the first start ("More
info", then "Run anyway"). `kb7screen --version` prints the version; Commander
writes it to its log when it starts.

To build them yourself, see Build below.

## Commander

Commander is a small program for the Windows system tray that keeps
`kb7screen run` going for you. It shows a helmet icon, replaces the hidden
`run`, and lets you reload the configuration, save to the KB7, and quit
cleanly from a menu, without a terminal or Task Manager.

![The Commander helmet icon](internal/icon/helmet-256.png)

Download `commander-windows-amd64.exe`, or build it without a console window:

```sh
cd screen
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -ldflags=-H=windowsgui ./cmd/commander
```

Start it the first time with your configuration folder:

```sh
commander.exe D:\path\to\config-folder
```

Commander remembers the folder in its settings, so after that it can be started
without an argument. A folder without any layout yet is fine: Commander starts
with nothing set up, and the window fills it.

### Installed, portable or bare

- **Installed** with `Commander-Setup-<version>.exe`: per user, without
  administrator rights, in `%LOCALAPPDATA%\Programs\Commander` or a folder
  you choose, with a Start menu shortcut and an entry in Windows' apps list.
  Updates and a newer Setup keep that folder. To move Commander, run the
  Setup again and choose another folder: it removes the program from the old
  one and keeps your settings. The installer also asks for
  the configuration folder (it offers the one in your settings when there is
  one), Start with Windows and Check for updates automatically. Uninstalling removes the
  program, its shortcut and Start with Windows when that starts the
  installed program; it asks before it deletes the
  configuration folder, and deletes Commander's own settings and logs only
  when you tick that. What it deletes goes to the Recycle Bin.
- **Portable**: a folder `config` next to `commander.exe` makes Commander
  portable, unless the Setup installed it there or an argument names another
  folder. Commander then uses
  `config` as its configuration folder and keeps its settings, logs and the
  window's WebView2 data in `config\commander`, never in `%APPDATA%` or
  `%LOCALAPPDATA%`. Start with Windows is off until you turn it on.
  Settings shows a line "Portable" under the folder.
- **Bare**: `commander-windows-amd64.exe` anywhere you can write to, as
  before.

All three update from the same release file and keep their own file name.

The installer sets Commander up through a switch of its own, which also
works by hand:

```sh
commander.exe --setup "D:\path\to\config-folder" --start-with-windows on --check-updates off
```

The folder must be a full path. Commander creates it when it is missing,
saves it in the settings, sets Start with Windows and Check for updates automatically
(each of these two switches is optional), writes
what it did to the log and exits without starting Commander. It returns 1
when something failed.

Right-click the icon for the menu:

- **Open Commander**: opens Commander's window (see below). A left click on
  the icon does the same.
- **Reload configuration**: the running program reads the folder again.
- **Save to the KB7**: puts your Commander settings on the KB7 for you.
  Commander pauses its own run for the moment, saves, and starts it again.
  A balloon says "Saving to the KB7" and, when it is done, "Saved to the
  KB7". Meanwhile the tooltip says how far it is, for example "Sending
  pictures to the KB7: 7 of 13". An open window shows the same line with a progress bar in a dialog
  over its page. The window cannot be used until the work is done; the
  dialog closes by itself then. While the window is open, the balloons of
  a save or a reload that worked are left out: the window shows them
  itself. A balloon about something that went wrong always shows.
  A save that does not reach the KB7 (the KB7 isn't responding, for example
  because its own menu was open) stays in the dialog instead: "Could not
  save to the KB7. The KB7 isn't responding. Your changes are saved in
  Commander. The KB7 will get them when it responds again.", with **Try again**
  and **Close**. Commander then writes the save by itself as soon as the
  KB7 responds again: the first time it is back, and when that fails too,
  again at the earliest 1, 5 and then every 15 minutes after the last try.
  Until then the KB7's page says "The KB7 doesn't have your changes yet. It
  will get them when it responds again." with **Try again**. Commander remembers
  this across a restart (`devices/kb7/defaults/owed` in the configuration folder) and
  forgets it when it stops using the KB7.
- **Restore Commander settings**: shown only while Commander is not using
  the KB7 (see "The Advanced tab" below). Your buttons, names, lighting and
  every picture go to the KB7 again, and Commander uses it again.
- **Start with Windows**: ticked, Commander starts when you sign in, on the
  folder it uses now.
- **Check for updates automatically**: ticked, Commander looks for a newer release about a
  minute after it starts and once a day after that. The installer asks
  about it, with the box ticked; a Commander not installed by the Setup has
  it off until you tick it. A check that fails is only written to the log.
- **Check now**: looks at once, ticked or not, and says the result in a
  balloon. A build without a version (`dev`) says it is a development build.
- **Update to v...**: shown only when a newer release was found. A balloon
  says so too, once per version; clicking it does the same as this item.
- **Open configuration folder** and **Open log**.
- **Help**: opens the page on GitHub for a new issue in your browser, as
  the row Help in the window's sidebar does.
- **Quit**: stops cleanly, releases held keys and puts the stored lighting
  back.

The tooltip reads "Commander:" followed by the state. A red dot on the
icon means no configuration is running: the start failed, for example after a
typing mistake in a file, or the loop ended with an error. The tooltip says
"KB7 error" and a balloon says what is wrong; fix the file. Once the files load again, Commander reloads the configuration
by itself within a few seconds, after the files have stayed unchanged for 2 s.
Choose Reload configuration in the system tray menu when the fix is not in a
TOML file (for example a missing picture put back), or when Commander was not
using the KB7 when the folder failed. A reload that fails
while a configuration is running shows only a balloon, and the old
configuration keeps running.

When the G703 is connected, the tooltip adds its battery: "· G703 95%" or
"· G703 95%, charging". Commander reads it when it starts and every 5
minutes, and not while G HUB runs. Settings > **Battery in the notification
area** (Off by default) adds a battery icon next to Commander's: green,
orange below 30 %, red below 15 %, blue while charging, gray while the
level is not known. Point at it for the exact level; clicking it opens the
window, as Commander's icon does.

Updates come from the project's GitHub releases; pre-releases count. Commander
never updates without asking: a message box names both versions and the
release page, and only Yes installs. It then downloads
`commander-windows-amd64.exe`, checks it against the release's
`SHA256SUMS.txt`, puts it in place of the running file (keeping the old one as
`<name>.exe.old` next to it), stops cleanly and starts the new version on the
same folder, which shows a balloon "Commander updated to v...", says so on the
Updates page of the window and removes the `.old` file. If anything fails before the stop, the running Commander carries
on and a balloon says why. Commander must be in a folder you can write to; in
`Program Files` the update stops and asks you to move it. If a new version
does not start properly, rename `<name>.exe.old` back to `<name>.exe`. If the new
version has already converted your configuration folder, put that folder back
first, as
[Going back to an earlier version of Commander](#going-back-to-an-earlier-version-of-commander)
says, because an earlier version can't read the new folder and can take
Commander's buttons off the KB7. The
requests to GitHub carry no more than a `User-Agent` of `Commander/<version>`.

### The window

**Open Commander**, or a left click on the icon, opens Commander's window. Only
one window exists at a time: opening it again brings the open one to the
front. Closing the window changes nothing for Commander or the keyboard, and
quitting Commander closes it.

The sidebar lists the desktop profile and your game profiles (a blue bar
marks the one that is active), the KB7 (connected or not), the G703 when there
is one (see "The G703" below) and Commander's own pages. Point at a device to see its
state, and for the KB7 and the DisplayPad also the active game profile. To change the
order of the devices or of the game profiles, drag a row to its new place, right-click it for
**Move up** and **Move down**, or press Alt with the up or down arrow. The default profile
stays first and **New** last. The order is saved at once, and every list of devices or
game profiles in the window follows it. It changes nothing on a device, and not which game
profile becomes active. To see only connected devices in the sidebar, turn off **Show devices
that aren't connected** in Settings, under Devices. Today the window shows and does these:

- **KB7**: the profiles on the keyboard as chips; the one it is on is
  highlighted. The Buttons tab shows the profile's buttons and edits them:
  title (dragged to its place on the preview, its size and its font), look
  (color, symbol or your own picture), steps (press keys, wait,
  start a program, open a website, file, or folder) and options. Hold Ctrl or
  Shift while you click to select several buttons, or press Ctrl+A for all buttons
  on the page. You can then change their text, frame, icon size, colors, and font
  together, and Save puts all of them in the file at once. The Lighting
  tab edits the profile's lighting (below). The Mixer and Advanced
  tabs are described below.
- **G703**: the Logitech G703 LIGHTSPEED mouse, with the tabs Buttons,
  Sensitivity and Advanced (below).
- **Motherboard**: on the Gigabyte X570 AORUS MASTER, select a light on the
  drawing or its card to change its effect. Both connectors of a pair share
  one setting. If the drawing does not fit, select a card. Save applies the
  changes to the board.
- **Desktop and each game**: a game profile page, edited and saved like the
  others (below).
- **Settings**: Start with Windows, Check for updates automatically, the theme
  (Follow Windows, Light or Dark) and buttons that open the configuration
  folder and the log. The Files card also has the log settings, described
  under "The logs" below.
- **Updates**: the version, Check now, and Update when a newer one is found.
  Check now says its result on the page, without a balloon.

**Saving.** Edits stay a draft until you press Save. There is one Save, in
a bar at the bottom of the window that shows while anything is unsaved, with
Discard next to it; Ctrl+S does the same. It saves every tab with changes
(Buttons, Lighting and Profile of the profile shown, or the game profile) in
one go, and Commander then reloads or writes to the keyboard once. Leaving a
page or profile with unsaved changes asks in that same bar (Save, Discard or
Keep editing). Commander checks that the whole folder still loads and that the pictures
fit the 15 different pictures the KB7 holds before it writes anything, and a file that does not load is
never written. Files are written to a temporary file and renamed, so a crash
does not leave half a file. Commander writes the files it saves in its own
form: they start with a line saying so, and comments, formatting and key
order are not kept. When a file holds any of that (comments, for example), the old file is first
copied to `backup/changed/` in the configuration folder (for example
`backup/changed/profiles-sc-20261122-221530.toml` for `profiles/sc.toml`, or
`backup/changed/devices-kb7-profiles-sc-....toml` for its KB7 file). Pictures and symbols you pick (symbols are PNG files) are
copied into `media/pictures/` and `media/symbols/` in the folder. The window looks at the folder every two seconds: a file changed, added
or removed outside Commander shows by itself. If that happens to what you are
editing, your edits stay and the tab says so; Save then replaces that change
and Discard loads it. After a save Commander reloads the configuration
(steps, modes, confirmation, status lights) or applies it to the keyboard (buttons
added, removed or moved, or a title, label, color, symbol or picture
changed).

**The Lighting tab.** It shows the profile's lighting on a picture of the
keyboard, drawn by the same lighting engine that lights the keyboard, with
the same simulated key presses as `kb7screen light-preview` (W, then Space,
then every status light flipped), looped. A profile without `[light]` says "Not set:
the keyboard shows its own lighting"; **Set lighting** starts one and **Remove
lighting** goes back to that.

The simple view covers a base effect (One color, Wave or Breathing, or Off), an
optional ripple when a key is pressed, keys in one color (Highlight keys,
picked on the picture) and Status lights: a name, the key or keys that flip it
(recorded like a button's keys), the keys it lights and a color. Wave and
Breathing have a speed slider (Breathing from slow, 10 s a breath, to fast,
1 s). Lighting the simple view cannot show (another order, other effects, an
effect twice, settings it can't show, a layer that is turned off) opens in the
**Advanced view**, with the reason. That view edits the whole layer stack: add,
remove, reorder (drag, or the arrows on the selected layer), turn a layer
off and set every setting of every effect; its fields come from the lighting
engine, so a new effect needs no change in the window. Back to the simple view
is offered when the stack fits it.

Above the picture is a choice between two situations. **Commander running**
sets the lighting described so far. **Commander closed** sets what the keyboard
shows while Commander isn't running: "This lighting without animation" (the lighting
frozen as it is, which Commander writes to the keyboard's stored lighting when
it applies the profile; `[stored_light]` then holds at most a brightness) or
"One color" (the `[stored_light]` color), with a brightness from 0 to 100 %, or
"Use the brightness set on the KB7".

A lighting save is checked and written like a buttons save, and it only
looks at the lighting: buttons and lighting of one profile are saved
separately, and an unsaved draft of the one never makes the other "changed".
After it, Commander applies the keyboard when the profile has no stored
color (the stored still must follow the new lighting) or when `[stored_light]`
changed, and otherwise reloads the configuration.

A layer can be turned off with `enabled = false` in the layer: Commander keeps it
in the file but leaves it out of the lighting. A `kb7screen` older than this
version refuses that key ("unknown setting"). A stack whose layers are all off
is an error ("every lighting layer is off; turn one on or remove the
lighting").

**Game profile pages.** Each game has a page with **Linked program** (the
program: pick one of the running programs, with Refresh, or choose its file;
Windows' own programs are left out of the list) and **What each device does**.
A game profile is on the KB7 at a place of its own, or not on it. Its KB7 row
says which ("KB7 · Uses this profile's settings", or "KB7 · Uses Desktop's settings" with the
default profile's name), how many of the KB7's places are in use ("3 of 5
profiles in use"), and has **Take off the KB7** or **Put on the KB7**. Take
off asks first ("Take Elite off the KB7? Commander keeps Elite's KB7
settings. While Elite is active, the KB7 shows Desktop.", **Take off the
KB7** or **Cancel**); its KB7 file stays in `devices/kb7/profiles/`, and while the
game profile is active the KB7 shows the default profile. Put on gives it a
free place: the one it had while that is free, else the lowest free one, with
its kept KB7 settings, or a copy of the default profile's when it has none.
With all five places in use the row says "All 5 profiles on the KB7
are in use. Take another game profile off the KB7 first." and nothing
changes. Take off is saved as soon as its question is answered, together
with any other change waiting on the page; Put on is saved with **Save**.
Commander then puts the change on the keyboard. **Edit** beside it opens the KB7's page for
the game profile's place. The default profile is always on the KB7 and has
no button there. **+ New** in the
sidebar makes a game profile, and **Delete** on its page removes it. Delete
asks first in a dialog over the page: "Delete Elite? This removes it from Commander
and from every device.", with the box "Also delete its files" (never
ticked when the dialog opens) and under it "If you don't, its files stay on
this PC, and you can restore the game profile under New." **Keep** or Escape closes it. Without the box
the game profile's file, its KB7 file and its DisplayPad file move to
`backup/deleted/<name>/` in the configuration folder, which Commander does not load;
with the box they go to `backup/changed/`, and the page says so. A device that is turned off keeps its file
where it is. The page of **+ New** has **Restore a deleted game profile**: the kept
game profiles by name ("No deleted game profiles to restore." when there are none);
choosing one puts it back with its files and opens its page. It gets its old
KB7 profile when that is free, else the lowest free one, else it is not on
the KB7; a name or a program another game profile has now is refused as a
save refuses it ("There's already a game profile called Elite."). The
sidebar lists the game profiles in the order they were made, the default
profile first, until you put them in another order. The default profile, Desktop until another is chosen, is the
profile shown when no game runs ("When the linked program closes, Commander switches
back to Desktop.", with the default profile's name): it always has a KB7 profile, has no program
and cannot be deleted. Its page has **Name** like every game profile, so it
can be renamed; the name is checked the same way (not empty, not the name of
another game profile), and it stays the default profile. Under its cards it
says "This is the default profile. Your devices use it when no game is running, and a
new game profile starts as a copy of it." Its DisplayPad row says "Uses this profile's buttons": the
default profile always shows its own. Another game profile that is on the KB7
has **Make this the default profile**, which asks first ("Make Elite the default
profile? Your devices use it when no game is running. Desktop becomes a regular
game profile.") and then opens the default profile's page; unsaved changes on the
page are saved first; a game profile that is not on the KB7 has no such
button. A new game profile goes on the KB7 when a place is free, with a copy
of the default profile's KB7 settings, and its page shows it so before it is
saved; with no place free it is not on the KB7. A free place on the KB7's page does the
same. When
`profiles/desktop.toml` does not exist yet, the Desktop page shows the profile
Commander uses now, and the first game profile or Desktop save, game profile delete or
duplicate writes that file so that Desktop stays where it is. A new game's file is
`profiles/<name>.toml` (lower case; `-2`, `-3` on a clash); renaming keeps the
file. A game profile is saved like the buttons (checked first, backup of a
hand-written file), and Commander then reloads the configuration.

**Duplicate** on a game profile's page, also the default profile's, copies
everything in it except the program (the default profile has none): the KB7's buttons and lighting and the
DisplayPad's buttons. The copy is called "Elite copy" and opens at once, with
its name selected. It goes on the KB7 when the original is on it and a place is
free. Otherwise its KB7 settings wait in `devices/kb7/profiles/` until **Put on
the KB7**. When all five places are in use the page says so beforehand: "The KB7
already has 5 profiles, so the copy won't be on it. Take one off, then put the
copy on." A button with a dangerous plugin action has to be held again in the
copy. Unsaved changes are asked about first.

**The Mixer tab** shows the system volume and the programs with sound that the
keyboard's mixer page shows, and asks Commander every second while it is open.
Nothing is set from the window. Without Windows audio, or when Commander is not
running, it says "The volume mixer is not available right now."

The KB7 page shows the five profiles of the KB7 in the keyboard's own order, each with
its number, and the count in the line above them ("3 of 5 profiles in use"). A free
one has "+". Select it to put a game profile there: a new one, which is a copy of the
default profile's, or one that isn't on the KB7. Drag a profile to give it another
place, right-click it, or press Alt with the left or right arrow; on a place in use
the two change places. **Use the sidebar's order**, at the end of the row while the
two orders differ, puts them in the order of the sidebar. All of it waits for Save.

**The Advanced tab** is the way back to the KB7 as it was before using
Commander. It opens with "Default settings: what Restore default settings puts
back on the KB7." The default settings are a copy of the keyboard's tables (the
five profile names, and per profile the buttons, the widget types and the
stored lighting) that Commander saves the first time it saves to the KB7,
before it writes anything. The tab says when they were saved and whether
they are the factory settings or the settings Commander found on the KB7, for example
"Saved 29 Nov 2026 · factory settings". A folder that was in use before
this version has no such copy: there the default settings are the factory
settings, and the tab says "Commander has no copy of the KB7's settings from
before its first change, so the factory settings are the default settings."

**Restore default settings** asks first ("Restore the default settings of
the KB7?", with **Restore default settings** and **Cancel**), then writes
the default settings to the KB7. After that Commander stops using the KB7
until you restore your Commander settings: it opens the keyboard for
nothing, so there is no profile switching, no lighting, no mixer page and
no touch handling. That stays so after a restart of Commander and of the
computer. The window and the system tray say "KB7 on default settings", "KB7 not
in use by Commander" when you chose "Keep the KB7 as it is", or "KB7 on
factory settings" after a factory reset. You can still edit and save
meanwhile; the window then says "Saved. The KB7 will get your changes when you
restore your Commander settings." **Restore Commander settings**, on the tab and in
the system tray menu, puts your buttons, names, lighting and every picture on the
KB7 again, and Commander uses it again. If restoring the default settings
fails part-way, Commander says at which profile ("Could not restore the
default settings: ..."), keeps using the KB7, and it can be run again; the
default settings are written whole each time.

Pictures and backgrounds are not part of the default settings: the keyboard
gives no way to read them back. **Save as default settings** replaces the
default settings after a question (**Save as default settings** or
**Cancel**); the ones saved before are kept in
`devices/kb7/defaults/replaced-<date>/` in the configuration folder. When the new ones
cannot be written, the ones saved before stay the default settings.

**Factory reset**, the section at the bottom of the tab, is something else
than restoring the default settings: it sends the keyboard's own reset, which
"erases everything on the KB7, including buttons, names, lighting effects,
pictures, and backgrounds, and restores its factory settings". It is meant
for a keyboard you hand on: restoring the default settings leaves pictures and
backgrounds on it. **Factory reset the KB7** asks first:
"This erases everything stored on the KB7, including what other software put
on it. This can't be undone." Only **Factory reset the KB7** in that question
sends it; **Cancel** changes nothing. Afterward Commander stops using the
KB7, as after restoring the default settings, the tab says "The KB7 is on
factory settings. Commander is not using it.", and **Restore Commander
settings** puts everything of yours on it again. Swarm II must be
closed. If the KB7 isn't responding after the reset was sent, Commander
says so and the bar of a changed keyboard comes up. See "Safety" for what
is known about what the reset erases.

**When the keyboard was changed.** At the first connect after it starts,
Commander reads the names and the button tables of the profiles it manages
and compares them with what it wrote. When they differ, for example after a
reset in Swarm II, a bar at the top of the KB7 page says "The KB7 no longer
has your Commander settings. Other software changed it, or it was reset."
and a balloon sends you to the window. The same bar comes up, with
"Commander's last change to it didn't finish.", when restoring the
default settings or the Commander settings stopped part-way. Nothing is
written until you choose: **Restore Commander settings** saves to the KB7
with every picture sent again, **Keep the KB7 as it is** makes Commander
stop using the KB7 (when there are no default settings yet, the KB7 as it
is now is saved as its default settings). The bar stays until you choose,
also across a restart of Commander. A save while it shows also sends every
picture again. The comparison is skipped for a keyboard Commander never
wrote to.

**The G703.** Commander's second device is the Logitech G703 LIGHTSPEED
mouse, on Windows only, through its receiver or on its USB cable. It shows
in the sidebar once Commander has reached it, or when the configuration
folder holds `devices/g703/`; its mark in the sidebar is a green dot while it is
connected, a ring while it is not, and a warning triangle while Commander
doesn't support its firmware. The line
under the heading shows the battery ("battery 100%"), except while it
charges. What the page sets is stored in the mouse itself, in the profile
it uses, so it works without Commander, on any PC; nothing
of it goes into the configuration folder except the default settings.

- **Buttons**: for Wheel click, Back, Forward and the DPI button, a mouse
  button, a key (recorded with **Record**, one key with Ctrl, Shift, Alt or
  Win if you like), a DPI function (DPI up, DPI down, Cycle DPI) or
  Nothing. Left click and Right click are shown but cannot be changed. A
  button set to something the page does not know, such as a macro, shows
  "Set outside Commander" and keeps it unless you choose something else.
- **Sensitivity**: the DPI levels (up to five, from the values the mouse
  offers), the default DPI and the report rate.
- **Advanced**: "Default settings: what Restore default settings puts back on
  the G703.", when they were saved, and **Restore default settings**,
  which asks first and writes them back. Commander saves them right before its
  first change to the G703. When Logitech's LampArray service is installed,
  its card shows whether it runs and turns it off and on.

Saving the page writes to the mouse at once, with a dialog "Working on the
G703" while it works, and reads it back; then the page says "Saved to the
G703. Your settings work on any PC, even without Commander." While G HUB
runs it controls the mouse: the page says "G HUB is controlling the G703. Close
G HUB to use the G703 in Commander." and nothing can be changed.
If the mouse was changed outside Commander after the page read it, the
save is refused and the page shows what the mouse holds now.

Windows keeps some keys for itself (Windows key combinations, Print Screen),
so they cannot be recorded in a key step; add them with Add step.

The first Save also moves `switch_when_running` out of your layouts into game
profiles: `switch_when_running = "StarCitizen.exe"` becomes the game
`StarCitizen` in `profiles/starcitizen.toml`, and the desktop profile goes to
`profiles/desktop.toml` (only when none exists). Each file is written in turn, and
the original layout is kept in `backup/changed/` when it holds something Commander
would not keep, such as comments. If a save is interrupted during this, a program's link to
its profile can be missing until you restore the layout from `backup/changed/`.
Right after that, the same save moves the layouts into `devices/kb7/profiles/`, one
file per game profile (see "The configuration folder").

The window needs the Microsoft Edge WebView2 Runtime. Windows 11 has it; if
it is missing, Commander says so and where to get it
(https://developer.microsoft.com/microsoft-edge/webview2/). The window is a
separate process (`commander.exe --window`, started for you) so a problem in
it never stops the keyboard. It loads nothing from the internet, opens no
other windows and refuses permission requests; only you, signed in on this
Windows account, can reach Commander from it. Its own data is in
`%LOCALAPPDATA%\Commander\WebView2` and its log is
`%LOCALAPPDATA%\Commander\window.log`.

Settings are in `%APPDATA%\Commander\settings.toml`. The log is
`%LOCALAPPDATA%\Commander\commander.log`. A portable Commander keeps all of
these in `config\commander` instead.

**The logs.** Settings, card Files, has three settings for them, kept in
`settings.toml` and applied at once:

- **Log detail**: Normal or Detailed (`log_detail`, Normal by default).
  Detailed also writes to `commander.log` what was saved and what was sent
  to each device: which fields a save from the window changed (values only
  when they are short and say which device or game profile, never names,
  pictures, programs or paths), each file written to the configuration
  folder and each backup by its path in that folder, each write to the KB7,
  the DisplayPad and the mouse with how long it took and whether the device
  answered, why the active game profile changed, and retries and timeouts
  with the step where they happened. It writes no raw USB data. The lighting
  that streams many times a second is left out. Choose it when something
  goes wrong, so the log shows what happened. The change itself is logged
  as "log detail: detailed" or "log detail: normal". `window.log` has no
  detailed lines.
- **Maximum log size**: 2 to 128 MB in whole MB (`log_limit_mb`, 4 MB by
  default). It counts `commander.log`, `window.log` and their older parts
  (`commander.log.1`, `commander.log.2`, ...); WebView2's own files are not
  counted. When the logs reach it, Commander deletes the oldest part, so
  they stay at or under it. `window.log` has parts of a quarter of the limit,
  at most 1 MB, and keeps one older part; `commander.log` takes
  the rest, in parts of half of that, at most 8 MB. At 4 MB that is a file of
  1 MB and one older file each. A full part is renamed to `.1` after the
  older parts moved up one number, and a new file is started; the oldest
  parts are then deleted until the rest fits. Lowering the limit cleans up
  at once, oldest first. Each log is rotated only by the process that writes
  it; the window reads a new limit within a minute, and Commander deletes
  the window's older parts at once. A single line longer than a part, or a
  rotation that failed (the file is retried a minute later and nothing is
  deleted meanwhile), can pass the limit for a while.
- **No limit** (`log_no_limit`, off by default): nothing is deleted; the
  logs still rotate in parts. The slider is disabled but keeps its value.

Under them, the window says how much the logs use now, in whole MB ("Less
than 1 MB" below that), counted when Settings opens and after a change.

Only one program owns the keyboard per user: a second Commander, or a `run`
while Commander runs, refuses to start. `apply`, `restore`, `defaults` and
`factory-reset` refuse while Commander or `run` runs; use **Save to the KB7**
in the menu and the Advanced tab of the window, which do it for you.

Linux has no system tray program. There, start `kb7screen run <config>` yourself and
use `kb7screen stop <config>` and `kb7screen reload <config>` from another
terminal.

The check on the real desktop (icon, menu, Start with Windows) has passed;
see "Desktop check" in `docs/design/commander-tray.md`. Updates are covered by
unit tests only so far; their desktop check is still to be done (see
`docs/design/commander-update.md`). The same holds for the window (see
`docs/design/commander-gui.md`), and for the default settings, the factory
reset and the notice of a changed keyboard: they are not yet tested on a
keyboard (the checklist, and the two things measured so far, are in
`docs/design/defaults.md`). The G703's page is not yet tried on the mouse
as a whole; its checklist is in `docs/design/g703.md`.

## Build

You need Go 1.27 or newer. There are no other dependencies to install and no C
compiler is needed.

```sh
cd screen
go build ./cmd/kb7screen
```

This produces `kb7screen` (`kb7screen.exe` on Windows). To build the Linux
executable from another system:

```sh
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build ./cmd/kb7screen
```

## Commands

```
kb7screen <command> [flags] [config-folder]
```

| Command | Does |
|---|---|
| `kb7screen check` | reports whether Swarm II runs; if not, finds the keyboard and prints its five profile names |
| `kb7screen read --profile N` | prints the button table of profile N (0 to 4): for each position 0 to 11 the `0x29` entry (modifier, key, kind, slot, label) and the `0x25` type and value |
| `kb7screen preview <config> [--out DIR]` | writes the rendered pictures as PNG files, exactly as `apply` would send them. Default folder: `<config>/previews`. Touches nothing else, but converts a folder of an earlier version first |
| `kb7screen apply <config> [--full]` | saves every layout of the folder to the KB7. `--full` sends every picture again; after `defaults` or `factory-reset`, or while Commander is not using the KB7, only `apply --full` puts the layouts on the keyboard, and `apply` without `--full` is refused. Refuses while Commander or `run` runs |
| `kb7screen restore <config> --profile N` | gives the positions kb7screen took over in profile N their original contents back |
| `kb7screen defaults <config>` | restores the default settings: the buttons, names and stored lighting the keyboard had before kb7screen first wrote to it. Commander and `run` then do not use the KB7 until `apply --full`. Refuses while Commander or `run` runs |
| `kb7screen factory-reset <config> --yes` | sends the keyboard's own factory reset: everything stored on the keyboard is erased, also what other software put on it, and it cannot be undone. Without `--yes` it does nothing but say what it would do. Commander and `run` then do not use the KB7 until `apply --full`. Refuses while Commander or `run` runs |
| `kb7screen run <config>` | carries out the buttons' actions and streams the lighting until you press Ctrl+C |
| `kb7screen stop <config>` | asks the run for that folder to stop and waits up to 10 s for the request to be taken |
| `kb7screen reload <config>` | asks the run for that folder to read its configuration again and waits up to 10 s for the request to be taken; the run's output or Commander's log says whether the new configuration loaded |
| `kb7screen background <image>` | uploads a PNG or JPEG as the screen background (scaled to cover 480 x 800 and cropped in the middle; about 30 s). Choose it afterward in the keyboard's own background settings. Refuses while Commander or `run` runs |
| `kb7screen clear-launchers <config> --profile N` | empties the application, website and third-party application buttons on all pages of profile N, freeing their picture slots. The positions the folder manages are left as they are; use `restore` for those |
| `kb7screen keytest [--seconds N]` | prints the keys pressed on the KB7 for N seconds (default 20, 1 to 120), to check that the key reader sees the keyboard. Nothing is saved |
| `kb7screen light-preview <config> --profile N [--out FILE]` | writes a 4 second animated GIF of the lighting of profile N, with simulated key presses. Default file: `<config>/previews/light-N.gif`. Touches no keyboard |

`-h` or `--help` prints the usage, `--version` the version. The exit code is 0 on success and 1 on an
error; the message goes to standard error, prefixed with `kb7screen:`.

`preview` writes one PNG per button, named `<profile>-<page>-<position>.png`
(with transparency), and per profile a `panel-<profile>.png` for page 1 that
shows the 12 positions as a grid of 3 columns and 4 rows on a dark background,
empty positions left dark; page 2 or 3 with buttons gets its own
`panel-<profile>-<page>.png`. It is the quickest way to check titles and
symbols before anything is sent to the keyboard.

`apply` and `restore` report which pictures were sent and which were
already in place, which positions were restored (as `profile P page G position
N`), and any notes. Pictures that did not change are never sent again, so a
second `apply` of an unchanged folder is fast. While they work, `apply` and
`defaults` print a line for each step, such as `Sending pictures to the KB7:
7 of 13` or `Saving buttons: profile 2 of 3`, so a long run is not silent.

`defaults` is the command line's "Restore default settings" (see "The
Advanced tab" above). It does not need the layouts to load. It reports each
profile it wrote as `default settings restored: profile N` and the positions
it gave up as restored, and ends with "The KB7 is on its default settings
(factory settings)." or "(the settings Commander found on the KB7)". Ctrl+C stops it between two profiles; run it again
to finish. When it fails or is stopped after it began to write, the folder
records that the keyboard was left unfinished, and Commander asks what to do
with it. Afterward `run` waits without opening the keyboard, and `apply`
without `--full` is refused, so nothing is put on the keyboard by accident.
`apply --full` makes Commander and `run` use the keyboard again only when it
worked: when it fails, the error ends with "Commander is still not using
the KB7".

`factory-reset` is the command line's "Factory reset" (see "The Defaults
tab" above). It does not need the layouts to load. Without `--yes` it prints
what it would do and ends with "this erases everything stored on the KB7
and cannot be undone; add --yes to do it". With `--yes` it reads the profile
names, sends the reset, waits 3 seconds, reads the names again and prints
them as a note, empties the ledger and ends with "The KB7 is on
factory settings." Afterward the folder is as after `defaults`: `run`
waits, `apply` without `--full` is refused, and `apply --full` puts your
layouts and every picture on the keyboard again. Ctrl+C stops it only
before it has sent anything. When the KB7 isn't responding after the
reset was sent, the folder records that the keyboard was left unfinished,
and Commander asks what to do with it.

## The configuration folder

```
config/
  settings.toml           optional: which game profile is the default profile
  profiles/               one file per game profile
  devices/
    kb7/
      settings.toml       optional: the KB7's settings that are not per profile
      profiles/           the KB7's settings of each game profile, one file each
      defaults/           the keyboard as it was, written by kb7screen
    g703/
      defaults/           the G703 as it was, written by Commander
    displaypad/
      settings.toml       optional: the DisplayPad's settings that are not per profile
      profiles/           optional: the DisplayPad's buttons per game profile
  media/
    pictures/             own pictures (PNG, at most 4096 by 4096 pixels)
    symbols/              symbols (PNG, white on transparent)
    backgrounds/          only in a converted folder: your files from the old
                          backgrounds/; Commander does not use them
    fonts/                own fonts for titles (.ttf, .otf)
  plugins/                plugins, one folder each
  backup/
    changed/              earlier versions of files
    deleted/              game profiles deleted with their files kept, one folder each
  .kb7screen-state.json   the slot ledger, written by kb7screen
```

A folder appears with its first file. A folder made by an earlier version
looks different; Commander converts it by itself (see "A folder of an earlier
version" below).

`backup/deleted/<name>/` holds the files of a game profile deleted without
"Also delete its files", at the paths they had
(`backup/deleted/sc/profiles/sc.toml`,
`backup/deleted/sc/devices/kb7/profiles/sc.toml`,
`backup/deleted/sc/devices/displaypad/profiles/sc.toml`). Commander
never loads them; **Restore a deleted game profile** under **+ New** puts them back.
A second game profile kept under the same file name gets
`backup/deleted/sc-2/`.

`devices/kb7/profiles/` holds the layout of each game profile that is on the KB7,
named after the game profile's file in `profiles/` in lower case
(`desktop.toml` for Desktop); `[devices] kb7` in the game file says which of
the keyboard's five profiles it goes to, and two game profiles never share
one. The name on the keyboard is the game profile's short name, or else its
name made to fit.

A folder of version 0.2.0-beta.3 or earlier has its layouts directly in the
folder, one `*.toml` per profile (any name but `settings.toml`), and no
`devices/kb7/profiles/`. It is read as before until the first save from the
window, which rewrites it into `devices/kb7/profiles/` and puts the old files in
`backup/changed/`. The window already shows the folder as that save will make it.
While the KB7 is turned off in Settings nothing is rewritten; the KB7 settings of a game
profile you duplicate then wait in `devices/kb7/copies/`.

A layout's `name` that differs from its game profile's name becomes the short name
of the game profile that keeps the KB7 profile, when it has none yet. A layout
that no game profile used becomes a game profile without a program, on the same
KB7 profile.

When game profiles share a KB7 profile, the default profile keeps it, or else the one
with the lowest `order` in its file, and the others leave the KB7. Each keeps its own copy of the layout, and **Put on the
KB7** on its page brings it back. Commander doesn't move them to a free KB7
profile by itself, because the keyboard may hold something of your own there.
**Put on the KB7** uses the lowest KB7 profile that no game profile is on, and
replaces what the keyboard holds there.

Paths inside a file are relative to the folder. The ledger records which
picture is in which of the keyboard's picture slots and what each position held
before kb7screen took it over, so `restore` can give it back. Keep it with the
configuration, and do not put it under version control. Without it `apply`
still works, but sends every picture again, and `restore` has no record of
which positions it may give back.

`devices/kb7/settings.toml` holds the screen timeout, which the Screen tab saves:

```toml
[screen]
off_after = 30 # minutes, 1 to 30
```

Without the file or the key, Commander leaves the timeout as the KB7 has
it. Otherwise it reads the KB7's timeout each time it starts using the
keyboard and writes this one right after that read when it differs. A
value outside 1 to 30 is an error in the configuration.

`devices/kb7/defaults/` holds the default settings: `defaults.toml` (when they were
saved, by which version, and their kind: `factory`, `found` or `builtin`),
`names.bin`, and per profile `p<N>-buttons.bin`, `p<N>-types.bin` and
`p<N>-lights.bin` (N is 0 to 4), each exactly as the keyboard gave it, and
`screen.bin`, the screen settings (report `0x0d`) as read, in default
settings saved since Commander reads them. Two
marker files live there too. One exists while Commander is not using the
keyboard; it holds one word, `defaults`, `asis` or `factory`, for how that
began (the defaults were restored, the keyboard was kept as it is, or it was
factory reset). The file
`devices/kb7/defaults/changed` exists while the keyboard does not hold kb7screen's
layout and you have not chosen what to do; it holds `found` or `unfinished`.
When the first marker is there and cannot be read, Commander leaves the
keyboard alone as well. Defaults that were replaced are kept in
`devices/kb7/defaults/replaced-<date>/`. The defaults are saved when the folder has none
and the ledger records nothing kb7screen did: no position, no picture it
uploaded, no original. A folder whose positions were all given back gets
the factory settings as its default settings instead.
So when the ledger is lost while the keyboard holds kb7screen's layout and
there are no defaults yet, the next `apply` saves that layout as the
default settings; "Save as default settings" in
the window
replaces them once the keyboard is as you want it.

`devices/g703/defaults/` holds the G703's default settings, saved by Commander right
before its first write to the mouse: `directory.bin` (the mouse's list of
profiles, sector `0000`), one `sector-<NNNN>.bin` per profile in use (255
bytes each, exactly as read) and `defaults.toml` (when they were saved, by
which version, the sectors, and `source`: `mouse`, or `file` when they came
from a file with `g703 import-defaults`). `defaults.toml` is written last,
so without it there are no default settings. Once it is there Commander
never replaces them.

`devices/displaypad/profiles/` holds the Mountain DisplayPad's buttons, one file per game
profile, named after the game profile's file in `profiles/` (`desktop.toml`
for Desktop): `[[button]]` tables as in a layout, with `position` 0 to 11
(0 at the top left, 6 the first of the bottom row) and no `page` or
`state`. The window gives a new DisplayPad button `title_x = 0.5` and
`title_y = 0.5`, the middle of the key; a button without them has its
title in the band at the bottom, as before. A game profile without a file, or
with no button in its file, shows the default profile's buttons. A key without a
button is black. `devices/displaypad/settings.toml` holds the settings that
are not per game profile:

```toml
brightness = 70                           # percent, 0 to 100
lock_picture = "media/pictures/lock.png"  # shown while Windows is locked
lock_picture_zoom = 2.0                   # optional, as picture_zoom of a button
lock_picture_x = 0.5                      # optional, as picture_x and picture_y
lock_picture_y = 0.25
```

Without `brightness` Commander sends none; without `lock_picture` the keys
go black while Windows is locked. A DisplayPad button's own picture is
drawn into the part of the key its rim leaves visible (76 x 76), and its
`picture_zoom`, `picture_x` and `picture_y` choose the part of it that
shows there; those of the lock picture choose it on the whole panel
(800 x 240). Commander uses the DisplayPad only while
Base Camp does not run (see the main README).

### A folder of an earlier version

Earlier versions kept the same files in other places: `games/`,
`profiles/settings.toml`, `kb7/`, `defaults/`, `g703/`, `displaypad/`,
`kept/`, and `pictures/`, `symbols/`, `backgrounds/` and `fonts/` directly in
the folder. Commander and `kb7screen run` convert such a folder when they
start on it, before they read it. The commands `preview`, `light-preview`,
`apply`, `restore`, `defaults` and `clear-launchers` do so too, and
`factory-reset` only with `--yes`. When there is something to convert and
Commander or `run` is running for that folder, a command stops with an error
and changes nothing.

`kb7screen.exe` is a separate download that Commander's update doesn't replace.
Replace it together with Commander: an older one can't read the new folder.

What the conversion does:

- **It makes a copy first.** Every file it moves is first copied, byte for
  byte, to `backup/changed/before-conversion/` at its old path. A later
  conversion gets a copy of its own (`before-conversion-2/` and so on).
  Commander never removes these copies.
- **It moves the files** to the places above. The paths in them (`symbol`,
  `picture`, `font`, `lock_picture` and `default`) are rewritten; comments and
  order stay. Pictures from `displaypad/` go to `media/pictures/`. When two
  different pictures have the same name, one gets `-2` and the files that name
  it follow.
- **Files Commander does not know stay where they are**, also inside an old
  folder such as `games/`; the log names those. `plugins/` and `.git/` are
  left alone. An old folder that is empty afterward is removed.
- **What is in the new place wins** when an old file and a new one differ.
  The old one is then only in the copy, and the log says so. Default settings
  are always one whole set: of two sets for the same place one is used, and the
  other is only in the copy.
- **An old folder that a new one is a link to stays**, for example `games/`
  when `profiles/` is a link to it. The log says so.
- A layout of version 0.2.0-beta.3 or earlier called `settings.toml` becomes
  `kb7-settings.toml`, because `settings.toml` now holds the general settings.

When the conversion can't finish, for example because the disk is full or
another program has a file open, Commander doesn't start and says why. No file
is lost, and the next start goes on where it stopped, with the same result.
What it still has to do is in `backup/changed/conversion-started.toml` until
then; leave that file alone.

When you changed or added old files after it stopped, for example with an
earlier version of Commander, the next start puts the old folder back and
converts it again as it is then. A file in the new place that you changed stays
as you made it. An old file that you deleted after it stopped can come back,
because Commander can't tell whether you or the conversion removed it.

Commander moves a set of default settings only when all its files are there.
When some are missing, for example because the folder is synced and they
haven't arrived yet, the set stays where it is and the log says so. A later
start moves it when it is complete.

Paths in the old form keep working: `symbol = "symbols/power.png"` finds
`media/symbols/power.png`, and `default = "games/sc.toml"` still names
`profiles/sc.toml`. So a backup made before the conversion can be put back as
it is. A picture you put in an old folder is used when `media/` has no file of
that name. A game profile you put in `games/` is used after the next start.

Three things you may have to change by hand:

- A step that runs or opens a file in the configuration folder by its full
  path (`run "D:\path\to\config-folder\pictures\tool.bat"`) is not rewritten.
- A script that writes pictures into the configuration folder must write to
  `media/`: the emptied old folder is gone.
- A backup from before the conversion can name a picture that got another
  name (`displaypad/power.png`, now `media/pictures/power-2.png`). Put back, it
  shows the other `power.png`. Choose the picture again. The same goes for a
  file the conversion could not rewrite; the log names the file and the picture.

#### Going back to an earlier version of Commander

**To v0.3.0-beta.3.** v0.3.0-beta.3 reads the same folders, so you can start it
with your settings as they are. Six things to know:

- If you put text or a plugin value on a picture, choose Nothing under On the
  picture and save first. v0.3.0-beta.3 can't read `picture_text`. A file with
  that key keeps it from loading any game profiles for that device.
- If you turned off holding for a button with a dangerous plugin action, turn it
  back on first: select the button, select Change under What this button does, and
  choose After you hold it. v0.3.0-beta.3 can't read `confirm_off`, the line this
  leaves in the button's file. If a DisplayPad button's file has that line, it
  loads none of your DisplayPad game profiles. If a KB7 button's file has it, it
  loads no KB7 settings at all.
- The same goes for a button on which you turned off Show text or Show frame,
  or changed Icon size or Text color. Turn both switches back on, select Reset size, and
  choose White as the text color first.
- Also do this for a DisplayPad button whose text you moved: select Reset position first.
  v0.3.0-beta.3 can't read `title_on_key`, and then it loads none of your DisplayPad
  game profiles.
- A button that shows a plugin's value under its name has a small box between the
  two in v0.3.0-beta.3.
- A new button with a plugin action can have its text on two lines, such as "Landing
  gear" and "Deploy". v0.3.0-beta.3 puts both on one line, with a small box in
  between. If that's too long, the DisplayPad's button goes black. On the KB7,
  v0.3.0-beta.3 then can't update any button. Give such buttons a short text on one
  line before you go back.

**To a version that kept its files in the old places**, such as `games/` and
`kb7/`. Such a version can't read the new folders. Do this in the order given:

1. Stop Commander.
2. Make a folder outside the configuration folder, and move `profiles/`,
   `devices/`, `media/` and `settings.toml` to it. If
   `backup/changed/before-conversion/` has a `settings.toml`, move
   `kb7-settings.toml` too. If there is a `conversion-started.toml` in
   `backup/changed/`, move that too. Leave the rest of `backup/` where it is.
3. Copy everything in `backup/changed/before-conversion/` to the configuration
   folder. If there is a `before-conversion-2/` or later, copy those after it
   in the same way, the newest last, and let them replace files.

`settings.toml` has to go: such a version takes it for a layout of the KB7
and refuses the folder. What you changed after the conversion is only in the
folder of step 2.

### A complete example

`game.toml`:

```toml
profile = 1                          # which of the five profiles (0 to 4) this file owns
name = "SC"                          # optional: the profile's name on the keyboard
switch_when_running = "game.exe"     # optional: switch to this profile while it runs

[[button]]
page = 1                             # 1 to 3, the pages of the button screen
position = 0                         # 0 to 11, row by row from the top left (page 3: 0 to 10)
title = "Power"
color = "#00AAFF"                    # #RRGGBB, default #00AAFF
symbol = "media/symbols/power.png"   # white-on-transparent symbol, drawn in the color
action = ["P", "wait 600ms", "I"]

[[button]]
page = 1
position = 5
picture = "media/pictures/boost.png" # own picture instead of the built-in style
action = ["LShift"]
mode = "hold"                        # "tap" (default) or "hold"

[[button]]
page = 2                             # the second page of the button screen
position = 0
title = "Map"
action = ["M"]
```

In a folder of version 0.2.0-beta.3 or earlier each file needs a `profile`, and
`name` is optional: `apply` gives the profile that name (1 to 19 printable ASCII
characters, the length the keyboard stores) when it differs from the one on
the keyboard, and leaves the name alone without it. A file in
`devices/kb7/profiles/` has neither: the game profile says which profile and which
name.
Each button needs `page`, `position` and at least
one step in `action`, unless it has a `state` (see Lighting).

On both devices, a button with its own `picture` keeps the four appearance
settings below for when you remove the picture. By default Commander draws
just the picture with the crop you chose. With `picture_text = true` it also
draws the text in the color, size, and font you chose. With all
four keys omitted, existing buttons keep their original layout, even an
icon with an empty title. Set `hide_title = true` to center that icon
and enlarge its frame.

| Key | Meaning |
|---|---|
| `page` | the page of the button screen, 1 to 3 |
| `position` | 0 to 11, row by row from the top left; page 3 has positions 0 to 10 only. Two buttons of one file cannot share a page and position |
| `title` | drawn into the picture in a condensed font, 23 px, set smaller (down to 17 px) when it is long. A title that still does not fit is refused, never cut. With `\n` in it, such as `"Speed\n163 m/s"`, the first line is a name, drawn smaller above the rest. In the band at the bottom both lines are set smaller, so that they fit under the frame |
| `title_x`, `title_y` | where the title's center is, as a fraction of the picture's width and height, 0 to 1. Set both or neither. The default is below the icon or frame. Text alone without a frame starts in the middle. Commander moves text near an edge inward to keep its outline on the button |
| `title_on_key` | only for a DisplayPad button, and only with `title_x` and `title_y`: with `true` they are a fraction of the 76 x 76 pixels that the key's rim leaves visible. The window sets it when you move the text. A button with a place but without this key keeps the smaller drawing of earlier versions until you move its text again or select Reset position |
| `title_size` | `small` (17 px down to 13 px), `medium` (the default, 23 px down to 17 px) or `large` (30 px down to 17 px) |
| `font` | the title's font: `Barlow Condensed SemiBold` (the default), `Orbitron`, `Rajdhani SemiBold` or `Share Tech Mono`, all built in, or a `.ttf` or `.otf` file relative to the folder, such as `media/fonts/my-font.ttf` |
| `frame` | `true` by default. Set to `false` to remove the frame and its dark background. Text alone then sits in the middle unless you move it |
| `hide_title` | `false` by default. Set to `true` to hide the title or a DisplayPad plugin value. Commander keeps the text so you can show it again |
| `symbol_size` | icon size as a whole percent of the button width, 10 to 100. With a frame and text the default is 60 and the limit is 70. With only a frame they are 70 and 80, with only text 70 and 75, and with neither 90 and 100. A DisplayPad button that shows text has a smaller icon and lower limits. Commander saves your choice and draws larger sizes at the current limit |
| `title_color` | text color as `"#RRGGBB"`, white by default. Commander chooses a black or white outline for contrast |
| `color` | color of the frame and the symbol |
| `symbol` | PNG drawn in the button's color |
| `picture` | own PNG of at most 4096 by 4096 pixels, fitted into 142 x 148 pixels keeping its transparency. Cannot be combined with `symbol` |
| `picture_text` | With `true`, draw the title or a supported plugin value over your picture. The text starts at the bottom with an outline. Only with `picture`. Omit this key for the picture alone. |
| `picture_zoom` | how far the picture is zoomed in: 1 is Fit (the whole picture, as without the key), larger values zoom in, up to 64 in the file. What is drawn stops at 4 times Fill, the zoom at which the picture just covers the button. Only with `picture` |
| `picture_x`, `picture_y` | the point of the picture shown at the center of the button, as a fraction of the picture's width and height, 0 to 1; both or neither, only with `picture`. Without them the center. The picture is kept covering the button: it shows no empty edge that Fit would not show |
| `label` | optional firmware label, at most 11 printable ASCII characters. Empty by default |
| `action` | the steps, see below |
| `mode` | `tap` presses the steps once when the button is pressed; `hold` keeps one key chord down while the button is pressed |
| `state` | name of a status light the button flips; see Lighting. Without an `action` the button flips only the status light |
| `confirm` | `"hold 1s"`: the button acts only once the finger has stayed on it that long (200 ms to 5 s), so an accidental touch does nothing. Not with `mode = "hold"`, and needs an `action`. A button with a plugin action that the plugin calls dangerous has to be held also without this key: 1.5 s, and never less than 1 s |
| `confirm_off` | a list with the dangerous plugin actions of this button that run without holding, each written as in `action`: `["plugin star-citizen eject"]`. It counts only when every dangerous action of the button is named and the button has no `confirm`. A copied or moved button doesn't keep it. Versions up to v0.3.0-beta.3 don't load a file with this key |

`kb7screen` uses up to 15 picture slots, so at most 15 different pictures can
be on the keyboard at once, over all profiles; buttons with an identical
picture share one slot. That 15 is the highest slot is a hypothesis, taken
from Swarm II's own limit of 15 application buttons (see `docs/PROTOCOL.md`);
slots 1 to 15 were each seen taking an upload. `apply` refuses a folder that
needs more.

Swarm II's own application buttons use the same slots. `apply` reads the
button tables of all five profiles and leaves every slot that such a button
shows alone, on any page, with a note; if too few slots are left, it refuses
before uploading any picture and names those buttons (positions it gives back
to their originals may already have been written).
`kb7screen clear-launchers <config> --profile N` empties them on one profile;
the positions the folder manages are left as they are.

### Game profiles

A game profile says which KB7 profile to show while a program runs. They are
the files in the `profiles/` folder of the configuration folder, one TOML file
per game:

`profiles/sc.toml`:

```toml
name = "Star Citizen"
short_name = "SC"                    # optional: the name on a device with a small screen
program = "StarCitizen.exe"

[devices]
kb7 = 2                              # the KB7 profile (0 to 4) to show while it runs
```

One game profile is the default profile: the profile to show while no game
runs, what a new game profile's KB7 settings start as a copy of, and whose
DisplayPad buttons show for a game profile without its own. In a folder
without a choice it is `profiles/desktop.toml`, the Desktop game. Its `kb7` is
required, and it has no `program` (one left in its file is not used):

```toml
[devices]
kb7 = 0
```

Which game profile is the default profile is kept in `settings.toml`,
which **Make this the default profile** on a game profile's page writes:

```toml
default = "profiles/sc.toml" # the default profile's file; without it: profiles/desktop.toml
```

Without the file, or when `default` names no file of `profiles/` that has a `kb7`,
the default profile is `profiles/desktop.toml`. Making a game profile the default
profile removes its `program`; the default profile of before becomes an
ordinary game profile, which can be deleted and given a program. The default
profile cannot be deleted. Unknown keys in the file are refused.

The rules:

- `name` is required, except in `desktop.toml`, where it defaults to
  "Desktop". `program` is matched like `switch_when_running`: upper or lower
  case, with or without `.exe`. A game without `program` is only switched to
  by hand, with the KB7's profile key or a "Switch game profile" step; the
  window makes such games with Duplicate and on a free place of the KB7's page. Unknown
  top-level keys are refused.
- `short_name` is optional: the name the KB7 shows, 1 to 19 printable ASCII
  characters. Without it the KB7 shows `name`, made to fit. Its screen cuts
  off a name that is too wide.
- Two games, Desktop included, cannot name the same `kb7` profile when the
  KB7's settings are in `devices/kb7/profiles/`.
- `kb7` is optional in a game. A game without `kb7` is not on the KB7: while it
  is active, the KB7 shows the default profile. Other keys under `[devices]` are
  ignored, so a file can already name devices Commander does not drive yet.
- The game that started last decides the profile. When it ends, the one
  started before it takes over again, and the desktop profile when none is
  left. When two games are found running at the same poll, the one listed first
  wins: files in `profiles/` by their `order` (see below), then the games that
  come from layouts, by profile number.
- `order` is optional: a whole number from 0 that places the game among the
  others, lower first, and by file name among games with the same order. A
  file without it counts as 0. Commander's window gives each new game the
  next number, so the games stay in the order they were made. The order chosen in
  the window's sidebar is kept apart from this, in Commander's own settings.
- Names are unique, upper and lower case counting as the same, across all
  game files and the Desktop game. A program may be named in only one game
  file. The program of a layout's `switch_when_running` may not be the name
  of a game file either. Two layouts that name the same program still load;
  the one with the lower profile number wins.
- `switch_when_running` in a layout keeps working for a program that has no
  game file: it counts as a game named after the program, that shows the
  layout's profile. A program that is both in a layout's
  `switch_when_running` and in a file of `profiles/` is refused when the
  configuration is read; remove one of them.
- Without a default profile's file the desktop profile follows the rule below.

### Action steps

An action is a list of steps, carried out in order.

- A **key chord**: keys joined with `+`, pressed together and released, for
  example `F5`, `LCtrl+C`, `AltGr+Y`, `Period`, `VolumeUp`.
- `wait <n>ms`: pause, 1 to 60000 ms.
- `run "<program>" [arguments]`: start a program. Double quotes group words.
- `open <target>`: open a website, file or folder with its default handler.
- `game <name>`: switch to the game profile with that name, as the sidebar
  shows it (`Desktop` for Desktop; not case sensitive), on every device:
  the KB7 goes to the profile that game profile uses, the DisplayPad to its
  buttons. It holds until a game starts or ends, or another switch is made.
  A name that no game profile has is logged and changes nothing.

Pressing a `tap` button presses each chord and releases it 40 ms later, with 20 ms between steps.
A `hold` button has exactly one step, a key chord: it is held down while the
button is pressed and released when the press ends.

Key names are not case sensitive:

- letters `A` to `Z`, digits `0` to `9`
- `F1` to `F24`
- `Enter`, `Escape`, `Backspace`, `Tab`, `Space`, `CapsLock`
- punctuation by name: `Minus`, `Equals`, `LeftBracket`, `RightBracket`,
  `Backslash`, `Semicolon`, `Quote`, `Grave`, `Comma`, `Period`, `Slash`,
  `NonUSBackslash`
- `PrintScreen`, `ScrollLock`, `Pause`, `Insert`, `Delete`, `Home`, `End`,
  `PageUp`, `PageDown`, `Up`, `Down`, `Left`, `Right`
- the keypad: `Num0` to `Num9`, `NumLock`, `NumDivide`, `NumMultiply`,
  `NumMinus`, `NumPlus`, `NumEnter`, `NumDecimal`
- media: `VolumeUp`, `VolumeDown`, `Mute`, `PlayPause`, `NextTrack`,
  `PrevTrack`, `StopMedia`
- modifiers: `LCtrl`, `RCtrl`, `LShift`, `RShift`, `LAlt`, `RAlt`, `LWin`,
  `RWin`
- `AltGr`, which means `LCtrl+RAlt`, as Windows produces it on keyboard
  layouts that have an AltGr key

## How it works

`apply` renders every picture before it touches the keyboard, so a bad file or
a title that does not fit stops it before anything is sent. It then reads each
profile's tables, records what the managed positions held, uploads the pictures
that are not yet in their slots and writes the button tables. Each profile's
tables are written whole, and `apply` waits until the keyboard has redrawn its
screen before it switches to another profile: the keyboard takes the tables
over some time after they are sent, and a switch before that could change the
wrong profile. If the redraw does not come within 5 s, `apply` stops with an
error; running it again writes the tables again. `apply` reads the tables of
every profile without switching and switches only to a profile it has
something to write to. When it switched and succeeds, it ends on the profile
that `run` would choose: the one of the running
game that is listed first (`apply` cannot know which started last), or the
default profile when that game is not on the KB7 or no game runs. When there was
nothing to write,
the keyboard stays on the profile it is on.

The desktop profile is the `kb7` of the default profile (`profiles/desktop.toml`
unless `settings.toml` names another game file). Without that file
it is the lowest profile whose layout has no
`switch_when_running`. When every layout has one, as in a folder with only the
`game.toml` above, it is the lowest profile that no layout names (profile 0 in
that example); that profile has no buttons of kb7screen, and touches there are
left to the keyboard.

`run` waits for the keyboard, enables its notifications, switches to the
expected profile and then carries out the touches of buttons it manages.
The keyboard does not confirm a switch to the profile that is already active,
so where the active profile is not known (the first switch of `apply` and
`restore`, and when `run` connects for the first time) the switch goes
through another profile first. When the loop starts again within the same
`run` or Commander (a reload, or after Save to the KB7), it keeps the profile
the keyboard was on, also one chosen on the keyboard by hand, unless a
game is running whose profile differs; that profile wins as always. Games
already running when the loop starts again count as started together, so the
first-listed of them wins. After a reload the keyboard is taken to be on that profile,
so nothing is switched at all; after Save to the KB7, which switches profiles,
or when the keyboard had not confirmed the switch to that profile, the
switch back goes through another profile first. A profile pressed on the
keyboard during the second or two of a reload is not seen until the next
profile change: until then, touches act for the kept profile. When the keyboard was
unplugged, was not responding or was left to Swarm II in between, `run` connects
as at the first start. Every two seconds `run` checks the programs of the game profiles and
switches profile when one starts or ends, unless that profile is already
active. The game started last decides. Only touches of application buttons
act; a position that the keyboard shows as something else is left to the
keyboard. If the keyboard is unplugged, `run` waits for it and sets it up
again. When three attempts in a row to set it up or switch its profile fail
for another reason (the keyboard is there but its control interface times
out, while typing may still work), `run` logs "the keyboard does not answer;
unplug it and plug it back in", Commander's tooltip says "KB7 not responding", a balloon
"KB7 not responding" says "Close the menu on the KB7's screen. If that
doesn't help, unplug the KB7 and plug it back in.", and the window's
sidebar shows a warning triangle before the KB7 with the same advice behind
it. `run` keeps trying meanwhile; the message ends as soon as the keyboard
responds again.

When the keyboard describes itself to Windows in another way than Commander
knows, for 10 seconds without a change, the sidebar, the KB7's page and one
balloon say that Commander doesn't support its firmware yet. Nothing is
written to the keyboard then.

`run` reads the configuration folder once, when it starts. After changing the
folder, run `kb7screen reload <config>` (or choose Reload configuration in
Commander) to make it read the folder again. To change the pictures on the
keyboard, stop `run` with Ctrl+C, run `apply`, and start `run` again, or use
Save to the KB7 in Commander.

`run` holds a lock file, `.kb7screen-run.lock`, in the configuration folder.
A second `run` for the same folder refuses to start, and `apply` and `restore`
refuse while `run` holds the lock, because its lighting stream and the picture
uploads share the keyboard's interface 1. The system frees the lock when `run`
ends, however it ends. The lock covers one configuration folder: `apply` with a
different folder while `run` streams is not refused.

## Lighting

`run` can also light the keyboard, so that Swarm II is not needed for that
either. A layout file with a `[light]` block gets a stack of lighting layers;
`run` streams the result to the keyboard's 112 LEDs while that profile is
active. A profile without `[light]` gets no stream and shows what is stored on
the keyboard. A configuration without any `[light]` makes `run` behave exactly
as it does without lighting.

### Layers

Layers are listed bottom first and drawn on top of each other. An effect that
only touches a few keys (the ripple, a status light, fixed keys) leaves the layers
below visible everywhere else. A typical stack is a base (`wave`, `breathing`
or `static`), a `ripple` for key presses, one `state` layer per status light, and
`fixed` keys on top, so that for example WASD stay lit whatever the effect
does.

```toml
[light]
fps = 30                         # optional, 10 to 30, default 30

[[light.layer]]                  # bottom first
effect = "wave"
colors = ["#0040FF", "#00C0FF", "#8000FF"]
speed = 0.5
direction = "right"

[[light.layer]]
effect = "ripple"
color = "#FFFFFF"

[[light.layer]]
effect = "state"
name = "gear"
toggle = "N"
start = "on"
keys = ["N"]
color = "#30E070"

[[light.layer]]
effect = "fixed"
keys = ["W", "A", "S", "D"]
color = "#FFFFFF"
```

Every layer needs `effect`. The other settings depend on the effect and are
listed below. Any layer may also take `keys = [...]` to limit where it shows;
without it a layer covers every LED. `state` and `fixed` need `keys`. An
unknown effect, an unknown setting, a value of the wrong type or outside its
range, and a missing required setting are refused when the file is loaded, with
the layer's number and the setting's name.

Key and LED names are the key names of the action steps (`W`, `LShift`, `F1`,
`Space`, ...) plus the lights that are not keys: `PrevTrack`, `NextTrack`,
`GameMode`, `ProfileCycle`, `MicOff`, `RGBButton`, `Wrist1` to `Wrist10`, `Fn`
and `Menu`. Three groups name many LEDs at once: `all` (every LED), `keys`
(every LED of index 0 to 84: the main block and the arrows, including Fn, Menu
and RAlt) and `wrist` (the ten wrist rest segments). Names are
not case sensitive.

Setting kinds: a *color* is `"#RRGGBB"`; a *color list* is a non-empty list
of those; a *number* is an integer or decimal number; a *duration* is text such
as `"4s"` or `"600ms"`; a *chord* is a key chord as in the action steps, such as
`"N"` or `"LAlt+N"`; a *choice* is one of a fixed list of words.

### Effects

#### `static`

Every LED in one color.

| Setting | Kind | Default | Range | Meaning |
|---|---|---|---|---|
| `color` | color | required | | The color |

#### `fixed`

The listed keys in one color. Needs `keys`. Put it last, so the keys stay in
this color whatever the layers below do.

| Setting | Kind | Default | Range | Meaning |
|---|---|---|---|---|
| `color` | color | required | | The color |

#### `breathing`

All LEDs fade between a dim level and full brightness; the color changes at
each minimum.

| Setting | Kind | Default | Range | Meaning |
|---|---|---|---|---|
| `colors` | color list | `["#FFFFFF"]` | | Colors used one per breath |
| `period` | duration | `"4s"` | 0.5 s to 60 s | Length of one breath |
| `low` | number | 0.1 | 0 to 1 | Brightness at the minimum |

#### `wave`

A color gradient that travels across the keyboard, following the real
positions of the keys.

| Setting | Kind | Default | Range | Meaning |
|---|---|---|---|---|
| `colors` | color list | required | at least two | Colors, blended in a cycle |
| `speed` | number | 0.5 | 0.05 to 5 | Cycles per second |
| `direction` | choice | `"right"` | `right`, `left`, `up`, `down` | Direction of travel |
| `length` | number | 14 | 2 to 40 | Key units per cycle |

#### `ripple`

A ring that spreads from every key you press and fades. It needs the key
reader (see Key presses below). Only keys of the KB7 count. Give `color` or
`colors`, not both; with neither the rings are white.

With `mode = "wave"` the ring runs through `colors` as it spreads: the color at
each key is the cyclic blend of the list at the key's distance from the pressed
key, `spread` keys per full run. Wave mode needs `colors` with at least two
colors and no `color`. With `drift` above 0 the colors also move with time;
give it the `speed` of a `wave` layer with the same `colors` and the ring shows
the colors that layer shows at that moment, so the two keep in step.

| Setting | Kind | Default | Range | Meaning |
|---|---|---|---|---|
| `color` | color | white | | Color of the rings |
| `colors` | color list | | not together with `color` | Colors of the rings in turn, by press number |
| `mode` | choice | `"press"` | `press`, `wave` | `press`: one color per press; `wave`: the ring runs through `colors` |
| `spread` | number | 8 | 2 to 30 | Wave mode: keys per full run through `colors` |
| `drift` | number | 0 | 0 to 5 | Wave mode: cycles per second the colors move through `colors` |
| `speed` | number | 12 | 2 to 60 | Keys per second the ring spreads |
| `width` | number | 1.5 | 0.5 to 6 | Width of the ring in keys |
| `life` | duration | `"1.2s"` | 0.2 s to 5 s | How long a ring lasts |

```toml
effect = "ripple"
mode = "wave"
colors = ["#0000FF", "#8800FF", "#FF00AA"]
spread = 8
```

#### `state`

Lights its keys in a color while its status light is on. Needs `keys`.

| Setting | Kind | Default | Range | Meaning |
|---|---|---|---|---|
| `name` | name | required | | Name of the status light, unique within the profile |
| `toggle` | chord | none | | Key chord that flips the status light; without it only a screen button flips it |
| `hold` | duration | none | 100ms to 3s | How long the toggle key must be held; the status light flips when it is released. Without it the status light flips as the key goes down |
| `start` | choice | `"off"` | `on`, `off` | Value when the profile starts |
| `color` | color | required | | Color while the status light is on |
| `blink` | number | 0 | 0 to 10 | Blinks per second while on; 0 is steady |

### Status lights

A status light is an on/off switch that lights keys, for example the landing gear.
It is flipped by the key chord in `toggle`, which matches when its last key
goes down while exactly its modifiers are held (`N` does not match LAlt+N). The
keys before the last must be modifiers, so `toggle = "A+B"` is refused. By
default the status light flips as the key goes down and how long it is held plays no
part.

With `hold` the status light flips only when the toggle key is released after being
held at least that long; a shorter press does nothing. The modifiers are
checked when the key goes down. This suits a mode the game switches by holding
a key, such as quantum travel on B (a short press of B does something else). A
key-up the keyboard never reported does not flip the status light. A screen button
still flips such a status light at once, as it sends a press, and switching profiles
drops a press in progress. `hold` without `toggle` is refused.

```toml
[[light.layer]]
effect = "state"
name = "quantum"
toggle = "B"
hold = "400ms"
keys = ["B"]
color = "#40A0FF"
```

A button flips a status light with `state = "gear"`; the name must be a `state` layer
of the same profile's `[light]`, or the file is refused when it is loaded. With an `action` it sends the
action and flips the status light, unless the action sends the status light's own `toggle`
chord, which flips it already. **Without an action** it flips only the status light
and sends nothing to the game: the way to bring the light back in line when it
has drifted from the game.

```toml
[[button]]
page = 1
position = 3
title = "Gear"
state = "gear"                   # no action: only the light flips
```

Status lights belong to their profile: two profiles may use the same name without
sharing it, and toggle presses count only while that profile is active. A status light
takes its `start` value when its profile is switched to because its program
started, and when `run` starts and finds that program already running;
otherwise it keeps its value across switches back and forth. Status lights can drift
from the game, because a key pressed on another keyboard, a binding that does
more than one thing or a death in the game change the ship without kb7screen
seeing it. There is no game data to correct that; use a button with only a
`state`.

### Key presses

The ripple and key-toggled status lights need to see the KB7's key presses. On
Windows `run` reads them through Raw Input. The key still goes to the program
in front unchanged. The lights count only presses on the KB7. A held key's
repeats count as one press. On Linux the keyboard's `/dev/input/event*` node
is read (see the optional udev rule above). That reader has not been run on a
keyboard yet. Without key input the ripple and the key-toggled status lights
do nothing. Commander uses key presses in memory for lighting and never writes
them to disk or to the log, with one exception. On Windows, the log says when
a Windows key stays down for 10 seconds, a Ctrl, Alt, or Shift key stays down
for 2 minutes, or Windows is locked while a Windows key has been down for
2 seconds or longer. To help find a stuck key, Commander asks Windows once a
second whether any of these eight keys is down. It does this only while the
KB7 is on in Commander. For these eight keys, the log also says whether the
last press came from the KB7, another keyboard, or a program. It says when
Commander may have missed keys because a program run as administrator was
in front.

When Commander reports a stuck key or a Windows key held when Windows locked,
it also logs recent KB7 commands and their timing. That history leaves out
key names, touch positions, and the contents of reports and pictures.

`kb7screen keytest` checks the key reader: it prints each key pressed on the
KB7 for the given time (20 seconds by default) and saves nothing.

### Brightness, RGB button and when `run` stops

`run` scales the streamed colors by the keyboard's brightness level. It reads
the level at start and after each profile switch, and follows the notifications
that Fn+Up and Fn+Down cause (steps of ten from 20 to 100 percent). When the
RGB button reports the lights off, `run` keeps streaming. Hardware acceptance
of these three is pending: the brightness read has run on the keyboard without
an error, but whether the level is right has not been checked, and the
brightness following and the RGB button have not been tried yet.

No frame is sent for 2.5 seconds after `run` has enabled the notifications, as
the keyboard isn't responding on interface 1 for about 2 seconds then. A slow
or missed frame is skipped, never queued. After a missed acknowledgement the
stream pauses for 2.5 seconds, and a stalled write closes and reopens the
keyboard. A frame streamed after a profile switch stays on the LEDs (seen on
the keyboard), and the same is expected when `run` ends. So when the stream
stops, because the active profile has no
`[light]`, Swarm II started, or `run` ends, `run` sends one last frame after
the held keys are released: the lighting stored on the keyboard for the active
profile (what it shows without Swarm II), at the current brightness. `run`
reads that table together with the brightness after each profile switch. If
it cannot be read, the last frame is the previous lit profile's layers at
their starting point (no ripple, status lights off) instead. Nothing is sent when the
keyboard is already gone, and lighting continues when the keyboard is plugged
in again.

### Stored lighting

What the keyboard shows when nothing streams (Commander not running, a profile
without `[light]`, a moment during a reload) is the lighting stored on the
keyboard for that profile. `apply` sets it:

- A profile with `[light]` gets a still picture of its own layers: drawn at
  their starting point, so no ripples, every status light at its `start` value, and
  waves and breathing at time zero.
- `[stored_light]` overrides that, or sets a profile without `[light]`:

```toml
[stored_light]
color = "#FFFFFF"     # every LED in one color
brightness = 80       # percent, 0-100; optional
```

`color` and `brightness` are both optional, but one of them must be given.
Without `brightness` the keyboard keeps the brightness it holds; without
`color` the colors come from `[light]`, or stay as they are. A layout file may
hold only `profile = N` and `[stored_light]`, to set a profile kb7screen has no
buttons on.

`apply` writes the stored lighting only when it differs from what the keyboard
holds, and prints `stored lighting written: profile N` when it does. A profile
with neither `[light]` nor `[stored_light]` is left alone. When nothing uses a
profile anymore whose stored lighting `apply` managed, `apply` gives it its
default lighting back. Not yet checked on
the keyboard: the table is written as Swarm II writes it, but whether the
keyboard keeps it after it is unplugged has not been tried.

### Volume mixer

On Windows, `run` (and so Commander) keeps the keyboard's volume mixer page in
step with the computer's sound: the first slider is the system volume (of the
default output device), and the next ones are the programs on any output
device (a headset and speakers alike) with sound sessions, shown by their name (the
program's own name when it gives one, otherwise the executable's name). At
most four programs are shown; ones playing sound come first. A program that
plays keeps its place; an idle one (a paused player, for example) gives its
place to a program that starts to play. Among the rest, the ones `run` saw
first come first. Moving a slider on the keyboard sets that volume in Windows,
and a change made in Windows moves the slider on the keyboard. A program's
slider sets that program's volume on every output device it plays on; the
level it shows is the one on the default device when the program plays there.
Nothing needs to be configured.

The mixer is Windows only. When Windows audio cannot be used (no output
device, for example), `run` logs one line and carries on with the buttons and
the lighting. Not yet checked on the keyboard.

### Preview

`kb7screen light-preview <config> --profile N` writes a 4 second GIF of the
profile's lighting with simulated key presses (W at 0.5 s, Space at 1.5 s, and
every status light flipped at 2.5 s), so effects and colors can be checked without
the keyboard. The GIF does not follow the keyboard's brightness.

## Safety

- **Close Swarm II first.** `check`, `read`, `apply`, `restore`, `defaults`
  and `factory-reset` refuse to run while Swarm II or its device service is
  running. Swarm II rewrites the
  button tables and would receive the presses itself. `run` does not refuse: it
  pauses, releases every held key and closes the keyboard while Swarm II runs,
  and carries on when Swarm II is closed. If Swarm II changed the buttons in
  the meantime, `run` says so; run `apply` again.
- **Never unplug the keyboard during `apply` or `background`.** A picture
  upload takes about 2.7 seconds, a background upload about 30 seconds, and
  each must run to the end. The keyboard does not type while an upload runs.
- **Ctrl+C during `apply`** does not cut a picture short: `apply` finishes the
  picture it is sending, writes the buttons of that profile whose pictures are
  in place, saves the ledger and ends with `stopped after the current picture;
  the ledger is saved`. Run `apply` again to finish the rest. `restore` stops
  only if it has not changed anything yet. Closing the console window asks
  for the same stop, but Windows ends the program a few seconds later, which
  may be too soon; use Ctrl+C. `background` does the same: Ctrl+C lets the
  upload finish and then says it stopped.
- **"Unplug and replug."** If an upload is interrupted, the keyboard may stay
  in upload mode and stops working as a keyboard. `apply` then prints a
  prominent message. Unplug the keyboard, plug it back in, and run `apply`
  again; the ledger remembers which pictures did not arrive.
- Only frames that are documented in `docs/PROTOCOL.md` are sent. Nothing that
  could touch firmware updates or the bootloader is implemented, nor Swarm
  II's "recover" function. The keyboard's own factory reset is sent only
  when you ask for it (see "A factory reset cannot be undone" below).
- `kb7screen` writes to the buttons you configured and to its own ledger. When
  a layout asks for it, `apply` also writes that profile's stored lighting
  and name, and while `run` holds the keyboard it fills the keyboard's volume
  mixer page. `restore` gives positions back what they held before; it does
  not give back stored lighting or profile names.
- **Restore default settings** (in the window, or `kb7screen defaults`) brings back
  the buttons, the widget types, the five profile names and the stored
  lighting of every profile, as they were before kb7screen first wrote to
  the keyboard. It cannot bring back pictures or backgrounds: the keyboard
  gives no way to read them, so a picture that Swarm II had put on a button
  that kb7screen later took over does not return. The keyboard's own reset
  command is never used for this: the defaults are written table by table,
  with the same commands as `apply`.
- **A factory reset cannot be undone.** "Factory reset the KB7" in the
  window and `kb7screen factory-reset <config> --yes` send the keyboard's
  own reset, the one command Swarm II sends for its "reset to default", and
  only when you ask for it and confirm. What is known from two captures of
  Swarm II's reset: afterward the five profile names read `DEFAULT 01` to
  `DEFAULT 05`, and the buttons, widget types and stored lighting of every
  profile are the factory ones, whoever wrote them. What else it erases is
  not measured; count on everything stored on the keyboard being gone,
  pictures and backgrounds included, also what Swarm II or other software
  put there. kb7screen cannot bring any of it back, except your own layouts
  with "Restore Commander settings" or `apply --full`. Commander's own
  reset was tried once, from the window, on one keyboard.
- Nothing is written to a keyboard that was found changed until you choose
  what to do with it.
- `Ctrl+C` stops `run` and releases every key still held.
- **The G703.** Commander sends it only the requests listed in
  `docs/G703.md`, and writes to it only when you press Save on its page or
  restore its default settings. Before the first write it saves the default
  settings (the mouse's list of profiles and every profile in use) to
  `devices/g703/defaults/`; when that fails nothing is written. Every write is read
  back; when the read back differs, what the mouse held before is written
  back once and the page says "Could not save. The G703 did not accept the
  changes. Nothing has been changed." Left click and Right click can't be
  changed, so the mouse can always be used to put things right. Nothing is
  written while G HUB is in charge, and a profile changed by other software
  since the page read it is not saved over. The mouse's list of profiles,
  its firmware and its lighting are never written.

## Linux

The same code builds for Linux. It talks to the keyboard through
`/dev/hidraw*` and sends keystrokes through `/dev/uinput`. Your user needs
read and write access to both, which normally takes udev rules, for example:

```
# /etc/udev/rules.d/70-kb7screen.rules
KERNEL=="hidraw*", ATTRS{idVendor}=="10f5", ATTRS{idProduct}=="5038", MODE="0660", TAG+="uaccess"
KERNEL=="uinput", MODE="0660", TAG+="uaccess", OPTIONS+="static_node=uinput"
```

Reload them with `sudo udevadm control --reload && sudo udevadm trigger`, and
make sure the `uinput` module is loaded. The Linux side builds and passes its
tests but has not been measured on a keyboard yet; treat it as untested.

Lighting that reacts to key presses reads the KB7's own key events from
`/dev/input/event*` (read only, nothing is grabbed, and only 64-bit Linux is
supported). That needs one more, optional rule in its own file:

```
# /etc/udev/rules.d/71-kb7screen-keys.rules
SUBSYSTEM=="input", ATTRS{idVendor}=="10f5", ATTRS{idProduct}=="5038", TAG+="uaccess"
```

Warning: this rule lets every program running as the logged-in user read the
KB7's key presses, so a program that logs keys could read this keyboard. Only
add it if you want the reactive lighting effects.

On Linux the key reader stops after the keyboard is unplugged, until `run`
restarts. Linux key reading has not been run on hardware.

## Tests

```sh
cd screen
go vet ./...
go test ./...
```

No test opens the keyboard.

## License

GPL-2.0-or-later, like the rest of the repository. The bundled title fonts
are under the SIL Open Font License, each with its license text in
`internal/picture/fonts/`: Barlow Condensed SemiBold (`OFL.txt`), Orbitron
(`OFL-Orbitron.txt`), Rajdhani SemiBold (`OFL-Rajdhani.txt`) and Share Tech
Mono (`OFL-ShareTechMono.txt`). The fonts are built into the executable, so
whoever publishes a `kb7screen` or Commander executable must ship those
texts with it, for example next to the executable in the same archive; the
releases do so as `OFL-BarlowCondensed.txt`, `OFL-Orbitron.txt`,
`OFL-Rajdhani.txt` and `OFL-ShareTechMono.txt`, in `LICENSES.zip`, in the
Setup and in the portable zip. The libraries built into the
executables have their own licenses, collected in `THIRD-PARTY-NOTICES.txt`
(next to this file); the releases ship it in the same three places.
