# control

## What Commander supplies

- `Deps`: `Load`, `Autostart`, `SetAutostart`, `CheckUpdates`, `SetCheckUpdates`, `Theme`, `SetTheme`, `CheckNow`, `Offered`, `Install` and `Open` are required. Any other function may be nil: its setting then has the default, or its call isn't available.

## States

- `SetState` has to keep what only one state carries, such as the note of a save (`noteSaved`) and the mark of work for the default settings (`defaultsErr`). The worker sees only the newest state, so a later one can overtake it.
- `batchLimit` ends a batch of saves whose `saveEnd` never came because the window went away. Without it, what was written would not be loaded.

## Locks

- `Service.mu` is never held during a `Load` or a send. Hold it when you call `noteSaved` or `noteUnplug`, never when you call `mouseEntry`, `padEntry` or `boardEntry`: they look for the device's folder on the disk.
- `push` never waits while it holds `qmu`: it tries to send, and drops the oldest event when the queue is full.
- `workList` has a mutex of its own. Hold it when you call `add`, `drop`, `send` or `event`. `drop` sends the last event under it, so a tick that read the list earlier can't come after it.

## Tests

- `hashScrollOnBack` is the SHA-256 of the G703's sector 1 after a real write on 2026-11-30, with Scroll Lock on Back. Change it only after a new write to a G703.
