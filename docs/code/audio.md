# audio

## Calls to Windows

- `scalar`: on amd64, Go's `syscall.SyscallN` also copies the first four arguments into XMM0 to XMM3, so the bits of a `float32` in a `uintptr` reach a method that takes a float. On arm64 Go doesn't do that, so the mixer is built for amd64 only.
- `Windows.serve` never unlocks its thread. The thread ends with the goroutine, and what COM set up on it ends too.
- `winDevice.track`: for a session of several processes, `GetProcessId` answers with a success code other than `S_OK` and the ID of one of them. Test it with `failed`, not against `sOK`.

## Callbacks

- `openDevice` asks for the session enumerator once before it registers. Without that, Windows doesn't report new sessions.
- `hub`: Windows calls the callbacks on its own threads, so they touch nothing but the hub.
- `live` keeps a callback reachable while Windows holds its address. Go doesn't move objects on the heap.
- `makeVtables` runs once per process, because functions made with `syscall.NewCallback` are never freed and their number is limited.
- `winDevice.close`: Windows may call a shared callback once more after a device is gone. That does no harm, because the callbacks live as long as the engine and only set a flag and signal.
- `OnPropertyValueChanged` gets its `PROPERTYKEY` by reference on x64, so it counts as one argument.

## Devices

- `winEngine.updateDevices` marks the devices as changed when one can't be followed, but doesn't signal. A signal makes the caller read again at once, and that would go on without end.
- `deviceSet.update` puts the default device first, because Windows doesn't promise a stable order and a program on several devices shows the level of the first.
- `winEngine.pruneNames` forgets the name of a process without sessions, because Windows uses process IDs again.
