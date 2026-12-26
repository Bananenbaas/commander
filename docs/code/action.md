# action

## Steps

- `Executor.Plugins` and `Executor.Game` run under the lock that `Tap` holds, so
  they must not wait for the plugin to act or the devices to follow.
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
