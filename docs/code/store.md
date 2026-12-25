# store

## Versions

- `GameData`: pass `rewrite` as the opposite of the `NoLayout` of the save or delete that follows. Otherwise the version it leads to isn't the one that `SaveGame` and `DeleteGame` check.
- `sectionVersion`: sections that can't be encoded share a version when they fail in the same way, so the version check passes. The save still fails, when it encodes the edited file.

## Titles on the DisplayPad

- `withPadButtons` refuses a title that doesn't fit, as `apply.CheckPictures` does for the KB7: the key would go black. A title the file already had passes. Older versions saved those, and one of them would otherwise stop every save of its game profile. It passes as often as the file had it, at the same position first, so a copy of it is refused.

## Files outside the configuration folder

- `checkButtons` and `checkPadButtons` refuse a symbol, picture or font outside the configuration folder, except one that a button of the saved file already has in the same field. The window sends all buttons with every save, so a path written by hand would otherwise stop every save of its game profile. It may move to another place of the profile, not to another profile. `SavePadSettings` does the same for the lock picture, which comes along with the brightness. The check comes after the one of the version, so that a path that has left the file since ends in `ErrChanged` and the window reads the file again.

## Copies

- `layout.HoldingAgain` takes `confirm_off` out of every copy of a game profile (`DuplicateProfile`, `defaultKB7`, the second game profile of a shared place in `rewrite.plan`). The choice was made for one button. `LoadKept` puts back the user's own files and leaves them as they are.

## Order of writing

- `Write.had` is the file as the save read it. `commitAll` compares every file with it before it writes the first one, and `replace` once more right before the rename, so a change that comes while a save works is never written over: the save ends with `ErrChanged` and puts the files it already wrote back, except one that has changed again since. A write without `had` replaces whatever is there.
- `writeSynced` flushes the file before `put` renames it, so a power loss after the rename can't leave an empty file.
- `removeGame` with `Files` takes the game file away first. A stop after it leaves only files that no game profile uses, and those load.
