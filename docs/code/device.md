# device

## Errors

- `ErrMultiple` wraps `ErrNotFound`, so test for `ErrMultiple` first.
- `Device`: after `ErrTimeout` the device can still be used. After
  `ErrDisconnected`, close it and open it again. After any error other than
  these and `ErrClosed`, treat it as unusable.
- `NoAnswer`: Windows reports a feature report it gave up on as
  `ERROR_SEM_TIMEOUT`. `ioErr` passes that on and doesn't turn it into
  `ErrTimeout`, because a profile switch closes and opens the keyboard again on
  it. That is how a keyboard that stopped answering commands is reported after
  three tries.
- `gone`: `ERROR_BAD_COMMAND` is `STATUS_INVALID_DEVICE_STATE`, which HID
  requests give after the device was pulled out. `ERROR_FILE_NOT_FOUND` is
  `STATUS_NO_SUCH_DEVICE`. `ERROR_GEN_FAILURE` on a feature request can also
  come from a connected keyboard that refuses the report.
  `ERROR_INVALID_HANDLE` doesn't count, because the handles stay valid until
  `Close`: it is a mistake in the code.
- `ioErr` on Linux: a removed hidraw device gives `EIO` on a read and `ENODEV`
  on a write or an ioctl.

- `Judge.Weigh` counts a missing first answer as `Silent` only if the next try
  also gets no answer. After a reply (`Weigh(nil, ...)`), one missed answer
  counts as `Silent`. A missing device or `ErrDisconnected` starts the count
  over. Other errors count as `Failed`. Windows can list a device before it
  can read all of it, so an unreadable collection counts as `Failed` only
  after ten seconds. The KB7 uses `See` and counts failures itself.

## Windows

- `kb7Layout`: usage 0 means that the usage isn't checked. On release 0139 only
  the stream's usage was recorded. In `kb7Collections` in the tests, the usages
  of `ff01` to `ff03` and the lengths of the keyboard, consumer and system
  control collections are placeholders.
- `overlapped.do` waits until a canceled read or write has ended, because
  Windows uses the buffer until then. It stays on one system thread, because
  `CancelIo`, used when `CancelIoEx` fails, cancels only what the calling thread
  started.
- `hidPaths`: the size to give for `SP_DEVICE_INTERFACE_DETAIL_DATA_W` is 6 on
  32-bit Windows and 8 on 64-bit Windows. The path starts at byte 4 on both.
- `find`: a call to a function that Windows doesn't have panics
  (`LazyProc.Call`), so look for it before the first call.
- `OpenFeature`: Windows refuses read and write access to keyboard and mouse
  collections. Feature reports also work on a collection that was opened without
  access.
- `PluggedIn` only reads names, and opens nothing. It is for a list that is made at each USB
  change. The numbers come from the path, so a device without them in its path isn't in it.
- `describeAny` opens a collection without read or write access. That is enough
  for its attributes and capabilities, and nothing is sent to the device.
- `HIDCollection.Path` can hold the device's serial number. Use it to open the
  device, never show it.

## Linux

- `readiness`: hidraw keeps `POLLIN` set after the keyboard is gone while it
  still has reports, so read those before the hang-up counts.
- `streamWriteTimeout` is 5 s because the kernel gives up on an interrupt
  transfer after 5 s.
- `maxIoctlLen`: the length in an ioctl number has 13 bits on mips, powerpc and
  sparc, and 14 bits on other processors.
- `hidioc`: the direction bits are `0xC0000000` and the length starts at bit 16
  on every processor.

## Trace

- `collapseBack` is 32 because a set of lighting frames mixes about a dozen
  kinds of calls. `collapseSpan` keeps some detail in time.
