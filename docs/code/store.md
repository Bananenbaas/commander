# store

## Versions

- `GameData`: pass `rewrite` as the opposite of the `NoLayout` of the save or delete that follows. Otherwise the version it leads to isn't the one that `SaveGame` and `DeleteGame` check.
- `sectionVersion`: sections that can't be encoded share a version when they fail in the same way, so the version check passes. The save still fails, when it encodes the edited file.

## Titles on the DisplayPad

- `withPadButtons` refuses a title that doesn't fit, as `apply.CheckPictures` does for the KB7: the key would go black. A title the file already had passes. Older versions saved those, and one of them would otherwise stop every save of its game profile.

## Copies

- `layout.HoldingAgain` takes `confirm_off` out of every copy of a game profile (`DuplicateProfile`, `defaultKB7`, the second game profile of a shared place in `rewrite.plan`). The choice was made for one button. `LoadKept` puts back the user's own files and leaves them as they are.

## Order of writing

- `writeSynced` flushes the file before `put` renames it, so a power loss after the rename can't leave an empty file.
- `removeGame` with `Files` takes the game file away first. A stop after it leaves only files that no game profile uses, and those load.
