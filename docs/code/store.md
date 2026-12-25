# store

## Versions

- `GameData`: pass `rewrite` as the opposite of the `NoLayout` of the save or delete that follows. Otherwise the version it leads to isn't the one that `SaveGame` and `DeleteGame` check.
- `sectionVersion`: sections that can't be encoded share a version when they fail in the same way, so the version check passes. The save still fails, when it encodes the edited file.

## Titles on the DisplayPad

- `withPadButtons` refuses a title that doesn't fit, as `apply.CheckPictures` does for the KB7: the key would go black. A title the file already had passes. Older versions saved those, and one of them would otherwise stop every save of its game profile.

## Copies

- `layout.HoldingAgain` takes `confirm_off` out of every copy of a game profile (`kb7Copy`, for `DuplicateGame` and `defaultKB7`, and the second game profile of a shared place in `rewrite.plan`); `deviceCopies` does the same for the DisplayPad. The choice was made for one button. `LoadKept` puts back the user's own files and leaves them as they are.
- `DuplicateGame` takes no version: the copy is made of what the folder holds now, so a change from outside goes into it. A game profile that is gone gives `ErrChanged`.
- `DuplicateGame` copies the files of a device that is switched off too, as the window says that everything is copied. Only the copy's own files are new. With `noLayout` the copy gets no place on the KB7, as a new game profile made then has none, and layouts in the root of the folder stay as they are, so a copy made then has no KB7 file.
- A device that gets settings per game profile gets its copy in `deviceCopies`.

## Order of writing

- `writeSynced` flushes the file before `put` renames it, so a power loss after the rename can't leave an empty file.
- `commitWhole` writes everything or puts everything back, with the game file last. A crash in between leaves only files that no game profile uses.
- `removeGame` with `Files` takes the game file away first. A stop after it leaves only files that no game profile uses, and those load.
