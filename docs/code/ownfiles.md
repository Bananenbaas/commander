# ownfiles

Replaces `commander.exe` with a new version, keeps a way back until that version is up, and
moves, starts and deletes a file only after a check of its content. The updater, the start of
Commander and [`secondfile`](secondfile.md) use it.

## Beside commander.exe

| File | What |
|---|---|
| `commander.exe.new-<n>` | the download, and after the way back the version that didn't come up |
| `commander.exe.old-<n>` | the way back |
| `commander.exe.update` | the note about the update. Only there during one |
| `commander.exe.update.tmp` | the next note, before it is renamed |
| `.commander-update.lock` | the lock. Windows removes it with the process |

`<n>` is random (`update.SpareName`), so a file with a noted name is Commander's, also when it is
half a download. The names start with the program's own name, whatever the user called it.

## Why commander.exe is never missing

Windows doesn't let a file be put over a running program that has one name. It does when that
file has a second name. So the running file gets `.old-<n>` as a hard link, and then the new one
takes the name `commander.exe` in one call. The way back is the same with the roles changed.
Two renames, and also `ReplaceFileW`, leave a moment without `commander.exe`.

A drive that says it has no hard links (FAT32, exFAT) gets two renames, and that moment stays.
After any other refusal the update stops, and the old program stays as it was. A file in use is
tried again for 5 s first. Two renames could still work then, but not without that moment.

A virus scanner can block the new program, so that Windows neither starts it nor lets it be read.
The old Commander that waits then puts `.old-<n>` over it without reading it. When Windows
refuses that too, it first moves the blocked file aside. That leaves a moment without
`commander.exe`, but the blocked one couldn't start anyway.

## The note

JSON: `state`, `from`, `to` (tags), `old`, `new` (names without a folder), `oldSum`, `newSum`
(SHA-256), and `adopted` when this version made it for an older updater.

| State | Meaning |
|---|---|
| `made` | the swap may begin, or is done. The new version hasn't started yet |
| `tried` | the new version started once |
| `up` | the new version came up |
| `undone` | the old version is being put back, or is back |

It is flushed, and renamed over the last one in one call. It isn't in the settings: those can be
on another drive, where the order of writes isn't kept, and another account has its own. A state
or a name that this version doesn't know counts as no note.

When there can't be a new note, for example on a full drive, the new state is written over the last
one in its place. Spaces fill up a shorter one. Going back never waits for a note: what
`commander.exe` is decides at the next start, whatever the note says.

Anybody who can add a file to the folder can also add a note, with a program of their own beside it.
A web page can do that in a Downloads folder. So the note never decides alone. An old program is only
put back and started when its SHA-256 is in the settings (`update_old_sum`), or when this process did
the swap itself. The folder doesn't count for that: a USB stick can get another drive letter. The updater saves them before the download. An updater up to
v0.4.0-beta.2 saved the name alone, and v0.3.0-beta.3 and older nothing: then the first start of the
new version adds what is missing. An account without them has no way back, and leaves it to the account
that did the update.

A file with one of these two names that doesn't begin as a note does is someone else's
(`ErrInTheWay`). It stays, and an update stops.

## The plan

`Plan` decides from what is there and touches nothing. `Disk.Run` looks, asks it, and does the
steps. There is no separate way to undo: after an error `Run` looks again. Which version
`commander.exe` is comes from its SHA-256, never from the caller.

What a start does, with the lock held:

| Note | `commander.exe` | `.old-<n>` | Then |
|---|---|---|---|
| none | any | not noted | nothing |
| none | another program than `.old` | noted in the settings | an older updater did this: writes the note, on trial |
| any | the old one | any | cleans up |
| `made` | the new one | there | writes `tried`, on trial |
| `tried`, `undone` | the new one | there, and noted in the settings | puts the old one back and starts it |
| `tried`, `undone` | the new one | there, but not noted in the settings | on trial, without a way back |
| `tried`, `undone` | the new one | can't be read | on trial. The next start looks again |
| not `up` | the new one | gone, or another file | cleans up: there is no way back |
| `up` | the new one | any | cleans up |
| any | a third program | noted in the settings | writes a new note for it, on trial |
| any | a third program | not noted | cleans up |
| any | can't be read | any | nothing |

v0.4.0-beta.2 and older don't know the note, so one can stay behind when they are put back. Their next
update would then find `tried`. So after a start with `--updated-from`, which is always the first one of
an update, a note with `adopted` is made anew.

A first start that ends because another Commander runs, or is changing its folder, is no try: it sets
`tried` back to `made`.

`up` is written also when `commander.exe` can't be read, because the program that asks for it runs.
When the note can't be read, `Run` gives that as an error, and the version stays on trial.

Cleaning up deletes `.old` and `.new` only with the noted SHA-256, and the note last. So a stop in
between leaves the note, and the next start goes on.

## Held files

`Hold` opens a file for reading and renaming, lets others only read, and checks its SHA-256. Until
it is closed nobody can write, rename, delete or replace it, or rename its folder. Moving,
deleting and starting go through that one handle. A link is never followed, and counts as another
file. `MoveToFree` refuses a name that is taken.

Outside Windows an open file can be changed by others, so there it is only the check.

## The tests

- `stop_test.go` stops after every step, and after that at every later step, with a good
  and a bad new version, with and without the old one waiting, and with and without hard links.
  It also does the two renames of v0.4.0-beta.2, and after a stop the same update again.
- `held_windows_test.go` replaces a program that runs, both ways, while another thread looks
  whether `commander.exe` is there.
- `realupdate_windows_test.go` in `cmd/commander` does the whole update with programs that run from
  the files they replace.
