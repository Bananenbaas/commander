# module

The design is in `docs/design/device-modules.md`.

- `Host.Report` and `Values.Values` must not block. A module can call `Report`
  while it holds a lock of its own.
- `Registry.OnSwitch`: the function must not switch or add a module. The registry calls
  it for one switch at a time, so a switch from there never returns. It is also
  called when a module starts late, so look at the instances once more after setting
  it.
- `Registry.OnRename`: the function must not rename a device, or it calls itself
  again. The same goes for `Registry.OnOrder` and `Reorder`.
- `Registry.Modules` and `Batteries` have the order the user chose, for lists.
  Starting, reloading and stopping keep the order of the modules.
- No lock is held while a module starts or stops, so the registry still answers
  meanwhile and a device that hangs doesn't hold up another one. `Registry.smu` is
  only for saving the settings, and `Stop` and `Pause` don't need it.
- `Instance.Stop` can be called again, also while it still waits. It doesn't stop a
  second time, but waits again for the same end. It returns false only after its whole wait.
  A module may answer true only when nothing of it uses the device anymore.
- `Registry.changing` has the modules that are stopping or starting, each with one
  goroutine, `carryOut`. It stops the old instance, looks whether the module should
  run now (`due`), starts it, and looks again before it makes the instance known: one
  that came too late is stopped. So only the last switch counts, also hours later,
  and a module never has two instances. Everything that wants a change of such a
  module only waits for that goroutine.
- `Registry.Add` is for a device that is found while Commander runs. It doesn't wait
  for the start, and `OnSwitch` is told once when the module is known and once more
  when it has started. What the user saved for its id (off, name, place in the list)
  counts at once. It makes new lists (`setModules`) and never changes the old ones, so
  a loop over `Registry.modules` needs no lock.
- `Registry.Phase` says what a module does now. `Starting` and `Stopping` can use the
  device, and so can `StillStopping`: its stop took longer than the wait, and it says so the moment that wait is over, counted from the request. Only
  `Stopped` means that nothing of it uses the device. A module that failed to start
  is `Stopped` too, and so is an unknown id. The window doesn't show it yet.
- A module that says no before its wait is over is asked again, a moment later: at once
  would keep a processor busy.
- The registry asks a module for its `Info` once, before it takes its lock, and keeps the
  answer (`known`). So `Info` may ask the registry something, and it must not change.
- `Start` and `Resume` start the modules in their order and give them `StopWait`
  together. One that takes longer goes on by itself, and the others start.
- `Stop` and `Pause` ask every module at once and wait `wait` for all of them
  together, one that is still starting included. No module needs another one while it
  stops: they share only
  `Host.Switch`, the plugins and the list of running programs, which all outlive them.
- `Switcher`: the channel also closes when the loop ends without having done what
  was asked.
