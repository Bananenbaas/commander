# control

## What Commander supplies

- `Deps`: `Load`, `Autostart`, `SetAutostart`, `CheckUpdates`, `SetCheckUpdates`, `Theme`, `SetTheme`, `CheckNow`, `Offered`, `Install` and `Open` are required. Any other function may be nil: its setting then has the default, or its call isn't available.

## States

- `SetState` has to keep what only one state carries, such as the note of a save (`noteSaved`) and the mark of work for the default settings (`defaultsErr`). The worker sees only the newest state, so a later one can overtake it.
- `batchLimit` ends a batch of saves whose `saveEnd` never came because the window went away. Without it, what was written would not be loaded.

## Buttons and plugins

- `confirmOff` of a button carries the page and position it was given for. The window moves and copies buttons in its own drafts, so a save can't see where a button came from. `toFile` drops a `confirmOff` of another place, and the button has to be held again. That goes for a moved button too: the window takes its `confirmOff` off with every move, also when the button goes back to its old place, and says that the button has to be held again.
- `renderButton` with `large` draws a text that doesn't fit as far as it fits, with `cut` in the answer, so the popup keeps its preview while the user types. Without `large` it is an error, as the device can't draw that button either.
- `titleThatFits` cuts the title of a button that goes to another game profile or device, and `titleCut` in the answer tells the window. A title under a picture or a plugin's value stays whole: the button doesn't show it, and a save doesn't measure it. `cutTitle` needs the place of the title too, because a name above a value gets less room at a place of its own. The name before a plugin's value may be longer than a title: it is drawn smaller there, and cut.
- `errorAt` is the one place that words a refused button for the window. `picture.ErrTitleTooLong` is for the logs and `kb7screen`.
- `plugins` with `icons` answers only the icons, and with `values` only the values of the plugin it names: with the lists they could pass the limit of 1 MiB a line between Commander and its window. The 1000 values of one plugin take at most about 700 KB, because JSON writes some characters, such as U+2028, as 6 bytes; those of two plugins can already be too much. With `refresh` false it doesn't look at the folder.
- `fitPlugins` keeps the lists of all plugins together under half of that limit, in the state and in `plugins`. The plugins with the largest lists lose theirs first; to the window they look like a plugin that has not said yet what it offers. Their buttons keep working, as those don't need the lists.
- `symbols` leaves a file of `used` that can't be read out of its answer. The button itself says what is wrong when `renderButton` draws it.
- No call of the window takes a new symbol, picture or font outside the configuration folder: `layout.PreviewButton` and the saves in `store` refuse it, and `symbols` leaves it out of its answer. `layout` still loads a file with such a path, because a user can have written one by hand and one button must not stop a whole folder. A save lets it pass when the saved file already has it (see `store.md`), so `toPad` leaves such a button to `store`, without looking at the file. A link inside the folder counts as inside.
- `pngAnswer` makes a picture smaller until it fits in a line of `bridge`. The large picture of a KB7 button that is all noise takes about 1.7 MB.

## The G703

- `mouseHere` is taken before every use of the mouse, and `noteMouse` gets it back with the
  result. A result from before the G703 was turned off counts for nothing, because the mouse
  can be gone by then. `checkMouse` then looks again. When you turn the G703 back on,
  `ModulesChanged` starts a fresh check as soon as the module is ready. This also
  works when the switch in Settings has already timed out.

## Devices that come as data

- `units` in the state has one entry per device that is on, by its id: `kind`, `zones`, `effects`, `active`, `profiles`, and `loadError`. It's a map of its own, because an id beside keys such as `keyboard` could be the same word. `profiles` has the lighting per game profile and zone, or null without a file. A zone can have `empty`, for no lights connected, and `untried`, for a part that can't be set. A channel of a lighting controller that was never set isn't in its profile. Without such a device the state has no `units`.
- A device that only reads has `readOnly` in `units` with `firmware` and `reportRate`, each only when it was read, and no zones or profiles. Its battery is in `devices`, as for every device. It never is the device of `activeGame`.
- `Deps.MissingFile` gives the name of the second program's file while that file is missing, else nothing. Every device that comes as data and isn't ready or held then has `failed` with `missing`. It's asked for every state, so it has to answer from memory.
- `fetchFile` runs `Deps.FetchFile`, one try. Its error is the sentence that the window shows after "Could not download the missing file (...)." The cause itself is for the log. Once it answers, `MissingFile` has to give the new answer.
- Whether the device is connected, held, refused, or not responding stands only in `devices`. `heldLines` has the sentences for a held one, from `module.HeldLines`, and `heldHelp` the "?" beside them, from `module.HeldHelp`.
- `saveUnitLighting` takes `device`, `profile`, and `lighting`, with every zone of the device that can be set and no other, or null to remove it. For a lighting controller one zone is enough, and a channel that isn't there counts as never set. It answers as `saveEverest` does. A device held by a program without a known name answers with an error, because its page has no notice about that program.
- `control` keeps nothing of these devices and asks `Registry.Instance` each time.

## Locks

- `Service.mu` is never held during a `Load` or a send. Hold it when you call `noteSaved` or `noteUnplug`, never when you call `mouseEntry`, `padEntry` or `boardEntry`: they look for the device's folder on the disk.
- `push` never waits while it holds `qmu`: it tries to send, and drops the oldest event when the queue is full.
- `workList` has a mutex of its own. Hold it when you call `add`, `drop`, `send` or `event`. `drop` sends the last event under it, so a tick that read the list earlier can't come after it.

## Tests

- `hashScrollOnBack` is the SHA-256 of the G703's sector 1 after a real write on 2026-11-30, with Scroll Lock on Back. Change it only after a new write to a G703.
