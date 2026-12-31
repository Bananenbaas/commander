# store

## Versions

- `GameData`: pass `rewrite` as the opposite of the `NoLayout` of the save or delete that follows. Otherwise the version it leads to isn't the one that `SaveGame` and `DeleteGame` check.
- `ButtonsVersion` and `LightVersion` also cover the name of the KB7 file. The window saves by the place on the KB7, and another game profile with the same buttons or lighting can take that place while a save is on its way. The version differs then, so the save ends in `ErrChanged`. The answers of `deviceProfile` and `placeButton` name the file too: the page of the buttons brings its changes together with the newer file by itself, and it asks first when that file belongs to another game profile (`isOther` in `buttons/draft.js`).
- `gameProfile` answers with an empty version when the file changed at every read. No save goes through with it. The game profile's page takes an empty version as a version like any other: when a later read has another one, the page says that the file was changed (`outside` in `games.js`).
- `sectionVersion`: sections that can't be encoded share a version when they fail in the same way, so the version check passes. The save still fails, when it encodes the edited file.

## Titles on the DisplayPad

- `withPadButtons` refuses a title that doesn't fit, as `apply.CheckPictures` does for the KB7: the key would go black. A title the file already had passes. Older versions saved those, and one of them would otherwise stop every save of its game profile. It passes as often as the file had it, at the same position first, so a copy of it is refused.

## Files outside the configuration folder

- `checkButtons` and `checkPadButtons` refuse a symbol, picture or font outside the configuration folder, except one that a button of the saved file already has in the same field. The window sends all buttons with every save, so a path written by hand would otherwise stop every save of its game profile. It may move to another place of the profile, not to another profile: `placeButton` in `control` already refuses that, so that no button waits for a save that can't work. `SavePadSettings` does the same for the lock picture. The window sends the brightness and the lock picture each only when the user changed it, and the other one stays as the file has it. The check comes after the one of the version, so that a path that has left the file since ends in `ErrChanged` and the window reads the file again.

## Copies

- `layout.HoldingAgain` takes `confirm_off` out of every copy of a game profile (`kb7Copy`, for `DuplicateGame` and `defaultKB7`, and the second game profile of a shared place in `rewrite.plan`); `deviceCopies` does the same for the DisplayPad. The choice was made for one button. `LoadKept` puts back the user's own files and leaves them as they are.
- `DuplicateGame` takes no version: the copy is made of what the folder holds now, so a change from outside goes into it. A game profile that is gone gives `ErrChanged`.
- `DuplicateGame` copies the files of a device that is switched off too, as the window says that everything is copied. Only the copy's own files are new. With `noLayout` the copy gets no place on the KB7, as a new game profile made then has none.
- Layouts in the root of the folder have no room for a copy that is off the KB7, and they aren't rewritten while the KB7 is off. The copy's KB7 settings then wait in `devices/kb7/copies/` (`layout.CopiesFolder`), which loading doesn't read. The rewrite puts every file of it in `devices/kb7/profiles/` (`addCopies`) and removes the folder. A rewrite that stopped after its `ready` mark and goes on later takes them along too: a copy can have been made in between.
- A game profile with a place on the KB7 but without its KB7 file gives a copy with the default profile's, which is what `SaveGame` fills the missing file with.
- A device that gets settings per game profile gets its copy in `deviceCopies`.

## Devices that come as data

- Delete and duplicate find these devices on the disk (`folder.Units`), so one that is away is included. Duplicate skips the ids in `Off`. Delete skips none: two deleted game profiles can have had the same file name, and lighting that stayed in place would go to the first one that is loaded.
- A deleted game profile keeps a copy of the device's `settings.toml` beside its lighting. `LoadKept` writes it only when the device's folder has none, so that the folder counts again at once and the next delete finds the lighting.
- `LoadKept` puts back every lighting file of the kept copy, also for a device that is off or whose folder is gone, because the kept copy is removed at the end. A damaged one refuses the load, and the kept copy stays.
- A file that is in the way at a load counts only for a device of which the kept copy has a file too.
- `SaveUnitLighting` keeps an entry of the file as it is when the save says what `UnitPart.Looks` made of it, so an unknown effect survives a save of another zone. A zone that the device doesn't have or that is `untried` keeps its entry too. A channel of a lighting controller that the save leaves out loses its entry: it isn't set anymore. It writes the device's `settings.toml` first when that is missing.
- `RememberUnit` writes only when something changed, and makes no folder for a device without a page.

## Names of new files

- `takenFiles` also gives the file that `settings.toml` names as the default profile, also when that file is gone. A new game profile with that name would become the default profile by itself.
- `Migration` gives a program's game profile the name of its layout when the DisplayPad has buttons under that name. They belong to the game profile by that name. Any other name it gives is free in every folder, so the game profile gets no buttons that belonged to something else.
- `layout.Leftovers` gives only names of files in the root of the folder. The list can come with a folder from elsewhere, and the rewrite moves away what it names. The record of a conversion that stopped (`conversion-started.toml`) can come along too: it isn't used when it names a file outside the folder (`isInside`).
- A rewrite that stopped after its `ready` mark still has game files to put in `profiles/`. `takenFiles` counts their names as taken.

## A rewrite that goes on

- The user can save with the KB7 off between the stop and the rest of the rewrite, and those saves don't touch the prepared files. `stagedGame` therefore takes the game file as it is now, and does to it what the rewrite had to do: take it off a place on the KB7 that it shared, and give it the short name of its layout when it has none. A game profile with a program whose file is gone was deleted, and stays gone. Without a program it can be one that the rewrite still has to make, so it's put there.
- When the prepared files don't load together with what was saved since, the rewrite is planned anew.

## Order of writing

- `Write.had` is the file as the save read it. `commitAll` compares every file with it before it writes the first one, and `replace` once more right before the rename, so a change that comes while a save works is never written over: the save ends with `ErrChanged` and puts the files it already wrote back, except one that has changed again since. A write without `had` replaces whatever is there. A file that has to be new has `had(nil)`, as every file of `DuplicateGame`, `NewProfile`, and `LoadKept`.
- `writeSynced` flushes the file before `put` renames it, so a power loss after the rename can't leave an empty file.
- On Windows, `replace` retries if checking the file against `had` or renaming the temporary file fails with a sharing violation, a lock violation, or access denied. It waits up to one second in all and checks the file against `had` after each pause. If the file changed, the save ends with `ErrChanged`. If the file stays in use, the save returns the last error. In either case, `replace` removes the temporary file.
- `MoveProfiles` changes the places of several game profiles, and two game files on one place don't load. So it writes `devices/kb7/moving.toml` (`layout.Moving`) first, with the old and the new place of each file. While that move is half done, `layout.LoadWith` gives the game profiles that still have the old place their new one (`unfinished` in `layout/moving.go`). It is half done when every file it names has its old or its new place, at least one each, and the result has no two profiles on one place. All on the old places means it was put back, all on the new ones that it was completed. A file still on its old place that was changed after the record was written ends the move too, unless the files without the record have two profiles on one place, as then the folder would not load. A record that does not count, or that can't be read, is ignored. `openView` puts the rest of the move in the files that every save writes first (`readMoving`, `finishMoving`), so the versions of the game files are those after the move. It removes the record then; a removal that fails is a line in the log and the next save tries again. When a write fails and the first file can't be put back either, `commitMoves` keeps the record and the move counts as saved. After a failed write it removes the record only when the folder loads with the old places. When the folder doesn't load at that moment, the record stays, because without it two profiles could be on one place for good. A list of files with `layout.MovingFile` as nil loads without it. One profile that moves is one write and needs no record.
- `PlacesVersion` covers which game file is on which place of the KB7, and nothing else.
- `commitWhole` writes everything or puts everything back, with the game file last. A crash in between leaves only files that no game profile uses.
- A rename writes the game file and every button that names it with one `commitAll`, and so does a migration with its layouts and game files. A write that fails puts all of them back: a button never names a game profile that isn't there, and no program loses its game profile.
- `renameSteps` changes the files of a device that is off too (`NoLayout`, `NoPad`), or its buttons would name a game profile that's gone once it's on again. A file of such a device that can't be read or has an error is left alone, and `Result.LeftAlone` says why, for the log. A file of a device that is on still stops the rename. An error in a KB7 file stops it in both cases, because then `layout.Load` refuses the whole folder. Layouts in the root of the folder keep the old name while the KB7 is off.
- `removeGame` with `Files` moves every file to `backup/changed/`, also one that Commander wrote, and lists them in `Result.Moved`. `Result.Backups` has only the copies made before a file was rewritten. It takes the game file away first. A stop after it leaves only files that no game profile uses, and those load.
