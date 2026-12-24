# battery

- `Reader.OnChange` runs on the goroutine that brought the change: that of `Run`,
  or that of whoever called `Report` or `SetDevices`. It must not wait for one
  of them. The G703 calls `Report` while its owner in `internal/mouse` holds its
  lock, so `OnChange` must not call that owner either.
- `Retry` is short because a wireless device that slept at a read is back within
  seconds of use.
- `settle` gives a device that was just plugged in the time to have its HID
  collections ready.
