# module

The design is in `docs/design/device-modules.md`.

- `Host.Report` and `Values.Values` must not block. A module can call `Report`
  while it holds a lock of its own.
- `Registry.OnSwitch`: the function must not switch a module. The registry calls
  it for one switch at a time, so a switch from there never returns. It is also
  called when a module starts late.
- `Registry.OnRename`: the function must not rename a device, or it calls itself
  again. The same goes for `Registry.OnOrder` and `Reorder`.
- `Registry.Modules` and `Batteries` have the order the user chose, for lists.
  Starting, reloading and stopping keep the order of the modules.
- `Registry.mu` is never held while a module starts or stops, so the registry
  still answers meanwhile. `Registry.smu` is held while a module starts, but not
  while one stops: a device that hangs doesn't hold up another one.
- `Instance.Stop` can be called again, also while it still waits. It asks only once
  and then waits again for the same end. It returns false only after its whole wait.
  A module may answer true only when nothing of it uses the device anymore.
- `Registry.stopping` has the instances that were asked to stop and haven't ended.
  Nothing starts a module that is in it. `finish` is the one place that takes it out,
  also when it ends hours later, and then starts the module if it is on and the
  registry isn't stopped or paused. So only the last switch counts. An instance has
  no name there but its module's, which is enough: a new one can't exist yet.
- `Stop` and `Pause` ask every module at once and wait `wait` for all of them
  together. No module needs another one while it stops: they share only
  `Host.Switch`, the plugins and the list of running programs, which all outlive them.
- `Switcher`: the channel also closes when the loop ends without having done what
  was asked.
