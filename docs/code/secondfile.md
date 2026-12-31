# secondfile

The file `commander-devices-<version>.exe` beside `commander.exe`: whether it is there,
fetching it, and removing old ones. When it is started is up to [`guestdevices`](guestdevices.md).

`commander.exe` holds one text, `main.devices`, as `<version>:<SHA-256>`. Nothing else
decides which file is right. The version is that of the release in which the program last
changed, so it can be older than Commander's own. Version `dev` has no second file. A
release without the text, or with one of another form, acts the same and logs it.

## For who builds on it

| Call | What |
|---|---|
| `Program()` | the path and the SHA-256 that `guest.Options` wants. No for a version `dev` and for a release without the text, and then nothing of the second program is in use. `Version` there is Commander's own |
| `Look()` | `None`, `Ready`, `Missing`, `Other`, `Unreadable`. Reads the whole file, asks nothing of GitHub |
| `Fetch(ctx)` | one try, for the button in the window. At most 5 minutes |
| `ByItself(ctx, isUpdated, isNeeded)` | one `Fetch` per run, only right after an update and only when a device needs the file |

In `cmd/commander` it is `commanderRun.second`. Whether a device needs the file is
`guestdevices.NeedsFile`: a USB device of a known maker is plugged in, and it is new or a device of that maker is on.
With only remembered devices that are away, nothing is fetched by itself.
After `Fetched`, `FileIsThere` starts the program and waits until it had its first list, so the window goes from
"Downloading" to a device that works.

| `Fetch` answers | When |
|---|---|
| `Fetched` | the right file is there, also when it already was |
| `Busy` | an update, a check for one, or another `Fetch` runs, also in another Windows session. They share the updater's lock and the lock file beside the program |
| `NoInternet` | no connection was made |
| `CantSave` | the folder, a full drive, the settings, or a file that another program holds |
| `Gone` | downloaded and right, and then gone. A virus scanner does that |
| `Failed` | the rest: not on GitHub, a wrong SHA-256, a refused address, the time limit, canceled |

After an update that was installed the lock stays taken until Commander ends.

## With an update

`WithUpdate` runs between the download of the new `commander.exe` and the swap. It returns
nothing, so nothing in it can stop an update. Only quitting Commander ends both.

- The name comes from `SHA256SUMS.txt`: exactly one line of this form. The address is built
  from the release's tag and that name, and never taken from the list of the release.
  `update/testdata/second-file-names.json` says which names are good.
- A file that is there with that SHA-256 isn't downloaded again.
- The own file is never replaced by one with another SHA-256. It is needed when the update
  is undone.
- It takes at most 60 s and 16 MB.

## In a release, the Setup and the zip

`.github/scripts/devices_file.py` makes the file, or takes the unchanged one of an
earlier release; see "The second program in a release" in
[`DEVELOPMENT.md`](../DEVELOPMENT.md). The Setup and the zip put it beside
`commander.exe`. A move and a removal with the Setup also take the files that are noted.

The uninstaller of v0.4.0-beta.1 and v0.4.0-beta.2 doesn't know those notes, and an update
from inside Commander doesn't replace it. So after a removal the file of the last update
stays in the program folder, and the folder with it. Running a newer Setup once before
that replaces the uninstaller.

## Notes and old files

- Every name is noted in the settings (`devices_files`) before the file is made, and the own
  file at every start and at `--setup`. So a file from the Setup or the zip is noted too, and
  a note comes back after an older Commander dropped the key.
- A finished file is noted with its SHA-256, as `path*sum`. A download has no sum, because it can
  be half, and a random number in its name instead.
- A download is checked once more through the handle that gives it its final name
  ([`ownfiles`](ownfiles.md)), so a file that was put in its place in between isn't used. It
  never takes a name that is taken.
- A wrong file under the right name is always kept, as `<name>.old-<n>`, also when that name was
  noted. A link counts as a wrong file, and what it points at isn't touched.
- `Tidy` removes a noted file only when it is beside this Commander, has a name of this form,
  still has the noted SHA-256, and isn't the own file. From the note it takes only the name, and
  looks for it in its own folder: the noted folder can be a link that leads somewhere else by
  then. For a file with another content only the note goes. It needs the updater's lock.
- `settleFiles` in `cmd/commander` calls `Tidy` once per start, when the icon is up and nothing of
  an update is left: until then the old `commander.exe` can come back, or another user of the PC
  can still run it. A program that isn't installed and has no `config` folder does it only at a
  start that ends an update: two versions can stand in one Downloads folder, and would remove each other's
  file at every start. After an update it still happens. The other version then finds its
  file missing, and can fetch it again.
- While fetching, a look, a rename or a removal is tried again for 5 s: a scanner often
  holds a file for a moment. `Tidy` tries once, and the next start tries again.
- A file that still can't be read after that is left as it is, and nothing is downloaded:
  it can be the right one. After the download Commander looks once more, and sets aside only a
  file that it could read and that has another SHA-256.
- At most 32 notes. The oldest of another folder goes first.

`stop_test.go` here and `secondfile_stop_windows_test.go` in `cmd/commander` end a process at
every step and start again on what is left.
