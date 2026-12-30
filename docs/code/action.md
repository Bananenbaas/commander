# action

## Steps

- `Tap` holds no lock during a wait or a step, so `HoldDown`, `HoldUp` and
  `ReleaseAll` don't wait for a macro. The caller keeps macros one after the other
  (see `run.md`). A lock for it here would let a step that hangs in a loop that has
  ended hold up the macros of the next loop.
- `Executor.Plugins` and `Executor.Game` hold up the macros after this one, and a
  stop can't interrupt them. So they must not wait for the plugin to act or the
  devices to follow.
- `Keys` knows which keys are down and who holds each one. There is one for the
  whole program, because Windows has only one keyboard: with one per device, a
  device that lets a key go would end it for another one. Give every `Executor` the
  same `Keys`.
- A `claim` is what one press holds: a button that is held, or one key combination
  of a macro. Several claims can hold a key, also of different devices. It goes up
  when the last one ends. Every press still sends its own down, as a keyboard
  repeats a key that is held.
- A press that fails halfway lets go at once of what it pressed, and the button then
  holds nothing. `HoldUp` ends the claim of its button and never looks at the keys
  the button should have.
- `ReleaseAll` ends the claims of the buttons of its own device. A key that a macro
  has down at that moment stays with the macro, which lets it go within `tapHold`
  (40 ms). Cutting it short could make a game miss the key.
- A key whose up failed, for example because the lock screen or an administrator
  prompt is up, stays in `Keys.down` without a claim. `keepTrying` tries it again, first
  after 0.1 s and later once a second, until it is up or `Keys.Close`. It leaves a key
  alone that somebody holds again. `ReleaseAll` of any device tries at once.
- `leaveBehind`: a start of a program or a link that Windows doesn't answer goes on by
  itself when its loop stops. It touches no device and no key, no later step runs, and
  its answer is dropped. `Limited` lets at most `MaxStarts` (8) of them wait at a time in
  the whole program, so give every `Executor` the same launcher.
- The context of `Tap` ends a wait at once, and no later step runs: the result is
  `ErrStopped`. What the macro has down goes up first. A `Sleep` for a test gets
  the same context.
- `Press.Report` can be called twice: with the result of the steps, and with
  an error when the plugin says that its action failed, which can also come
  first. It is called from different goroutines and must not wait.

## Dangerous actions

- `Tap` checks every step before it runs the first one, so a button with a
  dangerous action runs completely or not at all. A device asks `HoldFor` how
  long to wait, and gives back in `Press.Held` how long the button was really
  held. A device that leaves `Held` out can't run a dangerous action.
- An action that `Press.Off` names counts as dangerous too, even when the plugin
  is off and nobody remembers it. So such a button doesn't run its other steps
  while the plugin is off.
- `Press.Confirm` wins from `Press.Off`: a file that says both is held.
- `maxDangerWait`: steps of an earlier button can take up to a minute each. An
  action that costs a ship must not come out of that queue long after the press.

## Key codes

- `Pause` is really the sequence `E1 1D 45`, which can't be sent as one scan
  code. Plain `45` is what Windows takes as Pause.
- `NumLock` has the extended form of `45`, as Windows reports it.
- `PrintScreen` is 99 on Linux: `KEY_SYSRQ`, which desktops take as Print
  Screen. There is no other code for it.
- The table in `keyvalues_test.go` was written apart from `keyTable`. Correct it
  from a reference, never by copying from `keyTable`.

## Windows and Linux calls

- `winInput`: the padding makes it as large as Windows' `INPUT`, whose union is
  sized by the mouse member. The build fails when the size is off.
- `ioctlPtr` turns the pointer into a number inside the call itself. Done
  earlier, the memory may be freed before the kernel reads it.
- `create` writes `uinputUserDev` when `UI_DEV_SETUP` fails, because older
  kernels don't have that call.
