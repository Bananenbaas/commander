# module

The design is in `docs/design/device-modules.md`.

- `Host.Report` and `Values.Values` must not block. A module can call `Report`
  while it holds a lock of its own.
- `Registry.OnSwitch`: the function must not switch a module. `SetOn` calls it
  while it still holds the lock for switching, so a switch from there never
  returns.
- `Registry.OnRename`: the function must not rename a device, or it calls itself
  again. The same goes for `Registry.OnOrder` and `Reorder`.
- `Registry.Modules` and `Batteries` have the order the user chose, for lists.
  Starting, reloading and stopping keep the order of the modules.
- `Registry.mu` is never held while a module starts or stops, so the registry
  still answers meanwhile. `Registry.smu` is.
- `Switcher`: the channel also closes when the loop ends without having done what
  was asked.
