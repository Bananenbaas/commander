# action

## Steps

- `Executor.Plugin` and `Executor.Game` run under the lock that `Tap` holds, so
  they must not wait for the plugin to act or the devices to follow.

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
