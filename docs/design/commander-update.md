# Commander updates from GitHub releases

Design for letting Commander find a newer release and replace itself. Status:
approved; implemented, desktop check partly done (see Desktop check). Builds on [`commander-tray.md`](commander-tray.md).

## Intent

Releases now exist (`v0.1.0-beta.1` and on), built and checksummed by
`.github/workflows/release.yml`. Getting a new version today means opening the
releases page, downloading, stopping Commander, replacing the file and
starting it again. Commander should do that itself, when the user wants it
and only after asking. The settings window that will hold this later does not
exist yet, so for now it lives in the tray menu.

## Goals

- **Opt-in checking.** A menu item **Check for updates automatically** with a tick, off by
  default. While ticked, Commander checks when it starts and once a day after
  that.
- **Check now**: a menu item that checks at once, ticked or not, and says the
  result in a balloon ("Commander v… is up to date", or the update found, or
  why the check failed).
- **Ask, never act alone.** When a newer release is found, a balloon says so
  ("Commander v0.1.0-beta.2 is available: click to update") and a menu item
  **Update to v0.1.0-beta.2** appears. Clicking either asks for confirmation in
  a Windows task dialog that names both versions and the release page, with
  the buttons **Update** and **Cancel**; only Update installs. Cancel is the
  default, and Escape and the close box cancel too.
- **Install**: download `commander-windows-amd64.exe` and `SHA256SUMS.txt` of
  that release, check the file against its checksum, put the new file in place
  of the running one, stop the loop cleanly, start the new one with the same
  configuration folder, and end. The new Commander logs its version, removes
  the old file, and says in a balloon that it was updated.
- **Pre-releases count.** Every release so far is a beta; the newest release
  by version, beta or not, is the one offered.

## Non-goals

- Updating `kb7screen.exe` (the command line). Users of the command line
  download it themselves.
- Linux: there is no Commander there.
- Updating without asking, or in the background while a game runs.
- A settings window (comes later; the menu items move there then).
- Rolling back to an older release, or choosing a release.

## Anti-goals

- Running anything that did not pass the checksum of its own release.
- A new dependency, a separate updater program, or anything needing
  administrator rights.
- Leaving the user without a running Commander when a step fails.
- Nagging: one balloon per new version per run of Commander; a failed
  automatic check is logged, not shown.
- Sending anything about the user: the requests carry no identifiers beyond a
  `User-Agent` of `Commander/<version>`.

## Approaches considered

| Approach | For | Against |
|---|---|---|
| **Commander replaces itself, own code** (chosen) | No second program, no new dependency; the Windows calls it needs are few and already used nearby | The swap and its fallback must be tested carefully |
| A separate small updater program | Survives a Commander that crashes mid-update | A second executable to ship and keep up to date |
| A self-update library | Less own code | A new dependency for a few hundred lines, against how Commander is built |

Chosen: ask first (not update by itself), and the first approach.

## Design

### Finding the newest release

`GET https://api.github.com/repos/Bananenbaas/commander/releases?per_page=20`
over HTTPS, without authentication (60 requests an hour per address is far
more than one a day needs). Drafts are skipped. Each release's tag is read as
a semantic version: `v`, then `MAJOR.MINOR.PATCH`, then optionally `-` and
dot-separated pre-release parts. Versions compare by semantic-versioning
rules: numeric parts as numbers (`0.1.0-beta.10` > `0.1.0-beta.9`), and a
release above its pre-releases (`0.1.0` > `0.1.0-beta.9`). A tag with fewer
parts (`v1.0`), build metadata (`+...`) or anything else is not a version and
is skipped. The newest release that is newer than the running version and has
both `commander-windows-amd64.exe` and `SHA256SUMS.txt` among its assets is
the update. A development build (version `dev`) never offers an update;
**Check now** says it is a development build.

Timeouts: 15 s for the list, 5 minutes for the download; the download is
refused above 64 MB.

### Installing

The file names below stand for the running executable's real path as
`os.Executable` gives it, whatever the user named it (`commander.exe`,
`commander-windows-amd64.exe`, ...): `<exe>`, `<exe>.new-<n>`, `<exe>.old-<n>`. The
downloaded asset's own name is not used on disk. `<n>` is a random number whose name is
free. The update notes both paths and the SHA-256 of `<exe>` in Commander's settings (`update_new`,
`update_old`, `update_old_sum`) before the download; without that note it doesn't start. Only a
program with that SHA-256 is ever put back.

1. Confirm with the user. The question is a task dialog
   (`TaskDialogIndirect`, Common Controls 6 from the manifest) titled
   "Commander": the question sentence is its main instruction, the
   explanation and the release page are its content (the URL is plain text,
   not a link), and it has no icon, as the Windows guidelines advise for a
   question that loses nothing. It comes to the front and stays on top, as
   the message box did. If the task dialog cannot be shown, Commander logs
   why and asks in a message box with Yes and No instead, No being the
   default.
2. Take the lock on the program's folder, so another Windows session leaves the files
   alone. Download `SHA256SUMS.txt`, find the line for
   `commander-windows-amd64.exe`, download the executable to `<exe>.new-<n>`
   (same folder, so the renames stay on one volume). Hash while writing; a
   mismatch deletes the download and stops with a message. Then open it, so that on Windows
   nobody can write to, rename or remove it, and compute its SHA-256 again. It stays open
   until step 5.
3. Note in `<exe>.update` that the swap begins, give the running `<exe>` the second name
   `<exe>.old-<n>`, and put the new file over `<exe>` in one call. So `<exe>` is never
   missing. How, and what happens on a drive without hard links:
   [`ownfiles.md`](../code/ownfiles.md).
4. Only now stop the loop cleanly (as Quit does: keys released, stored
   lighting back; an upload in progress is finished first, as with any stop)
   and release the run lock and the per-user lock.
5. Give the lock back and start the file that is still open, with the same folder argument and
   the flag `--updated-from <old version>`. It starts suspended, and runs only when Windows
   says that it is that same file.
6. Wait until the new Commander notes that it is up, and then end. When it ends before that, or
   can't be started, put the old file back in the same way as in step 3, start it without the
   flag, and end. After 60 s end anyway: the new one can be busy with a keyboard, so nothing
   stops it. The next start decides then.

Steps 2 and 3 run while the loop keeps going, so a failure there needs no
restart: the download is deleted, the old file stays, and a
balloon and the log say what went wrong. When the download can't be deleted, for
example because another program has it open, the log says so and its note stays,
so the next start, the next update or the uninstaller removes it. The folder may not be
writable (for example under `Program Files`): that is one of those failures, and the message
says to move Commander to a folder of the user's own.

These checks cover only the time between the download and the start. In
a folder where other accounts can change files, they can still replace the
program later, or put a DLL next to it. The Setup says so when the user chooses
such a folder (`installer-portable.md`, "Who can change the program").

The new Commander is up when its icon has been there for 10 s, or when it ended normally after
the icon came. Until then it is on trial. When it ends without that and the old one isn't
waiting any more, its next start puts the old version back. The old version then says once, in
a balloon, that the update could not be installed. It offers the update again and never
installs it by itself, so there is no loop.

One update operation runs at a time: a check, a confirmation or an install.
**Check now** while one runs says so in a balloon; an automatic check that
falls due then is skipped. Declining the confirmation keeps the **Update to
...** menu item; the balloon for that version is not shown again in this run.

### Check now in the window

The window's Updates page has its own **Check now** (see
[`commander-gui.md`](commander-gui.md)). A check asked there answers there:
the page shows the update found, "No newer version was found." or why the
check failed, and no balloon is shown, also not when another update
operation runs. The check knows who asked for it (the tray menu, the window,
or nobody for an automatic one), and only the tray menu's always answers in
a balloon. A version the window showed counts as shown: the automatic check
does not bring it up again in this run, and the **Update to ...** menu item
is there as after any check that found one.

### The new Commander after an update

Started with `--updated-from <version>` (the old version string as stamped,
`v` included), it logs `updated from <old> to <new>`. Because the old process
may still be ending, it retries taking the run lock and the per-user lock for
up to 10 s before it gives up with the usual "already running" message. Once
its tray icon is there it shows a balloon "Commander updated to v...". 10 s later it
notes that it is up, writes its version in the apps list of Windows, and deletes
`<exe>.old-<n>`; if the delete fails it is left for the next start, which,
like every start, quietly deletes the files an update noted and no others. The
argument parser accepts the flag next to the folder; the flag is not
remembered and not written to the `Run` value.

### Settings

`%APPDATA%\Commander\settings.toml` gains `check_updates = true|false`
(missing = false). Ticking the menu item writes it. "Start with Windows" needs
no change: it points at the path of the executable, which stays the same.

### Code layout (suggested)

An `internal/update` package without Windows calls: version parsing and
comparison, picking the update from a release list, reading
`SHA256SUMS.txt`, downloading with a checksum and a size limit. It takes the
base URL and an `http.Client`, so tests run against `httptest`. The swap,
restart and menu wiring live in `cmd/commander` (Windows only). The tray gets
balloon clicks (`NIN_BALLOONUSERCLICK`): a balloon may carry its own click
action, and a click counts only for the balloon shown last when that one has
an action. Menu items get a label and a visibility that are asked each time
the menu opens, like `Checked` today.

## Testing

- Unit tests: version parsing and ordering (including pre-releases, numeric
  pre-release parts and invalid tags), picking the update (drafts, missing
  assets, older and equal versions, `dev`), checksum file parsing, download
  with a good checksum, a bad one, a too-large body and a server error, all
  against `httptest`; the swap's rename-and-undo with temporary files; the
  argument parser with `--updated-from`.
- A desktop check: a `dev`-built Commander says it is a development build; a
  build stamped with an older version finds the current release, asks,
  installs, restarts with the stored lighting kept in between, deletes
  `.old`, and still starts with Windows after a reboot.

## Open for the implementation

The exact wording of the menu items, balloons and message box; how the daily
check is timed; how the release-page link is shown in the message box; the
package and function names.

## Desktop check (2026-11-18, Windows 11)

A Commander built from `main` and stamped `v0.1.0-beta.1` was put in place of
our own Commander and updated itself to the published `v0.1.0-beta.2`.

| Check | Result |
|---|---|
| **Check now** finds the newer release | Balloon "Commander v0.1.0-beta.2 is available" |
| **Update to v0.1.0-beta.2** in the menu, confirm Yes | Downloaded, swapped and restarted within 2 s; log `updated from v0.1.0-beta.1 to v0.1.0-beta.2` |
| The new file | SHA-256 equal to the release's `SHA256SUMS.txt`; `.old` removed |
| After the restart | Same path, Start with Windows unchanged, keyboard taken over, stored lighting shown on the desktop profile |

Second run, `v0.1.0-beta.2` to `v0.1.0-beta.3` on our own Commander:
ticking **Check for updates automatically** checked at once and offered the update;
**clicking the "available" balloon** opened the confirmation, Yes installed
it (SHA-256 equal to the release, `.old` removed), and **Check now** then said
it was up to date.

Not checked yet: answering No, a `dev` build's **Check now**, and the daily
check.

Seen: typing on the KB7 stalled for a moment during the restart. Not measured
further; whether it also happens at an ordinary start of Commander is not
known yet.
