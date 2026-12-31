# commander

The start and the stop (`order_test.go` keeps their order)

- `commanderRun`: only `Serve` calls `onState`, and its calls never overlap, so `prev` needs no lock. `tr` and `svc` must be set before `Serve` starts.
- `onState`: a panic there is logged and the update dropped. It can run on the loop's goroutine, where ending the process would skip the clean stop.
- `crash`: is for the goroutine of `Serve`, which has stopped the loop and given back the locks before a panic gets there.
- `showTray`: when the tray can't be shown, `sup.End` comes before `stopDevices`. The supervisor never served, and the KB7's module would wait for an answer to its switch.
- `stopDevices`: gives back the locks only when every device has stopped. Otherwise they stay until Windows closes them with the process, so another Commander can't use a device beside this one.
- `guestdevices.StopTogether`: asks the device modules and the second program ([`guestdevices`](guestdevices.md)) to stop at the same moment, so the modules get the same 5 s as without it. The program gets 8 s, and the whole takes at most 10 s. When a module didn't stop and the program ran at the start of the stop and is gone, the modules are asked once more, for 1 s: a device of the program that hung is free by then. Without a program nothing was freed, so nobody waits for that second. Yes means that Windows says the program has ended. A change of the folder uses the same, through `pausesBoth`.
- `makeGuests`: comes before `control.New`, so nothing is written to the window's functions while somebody reads them. `Begin` comes last in `startModules`, after the devices have started and somebody hears of a switch. Without a second file in this build it does nothing. `trayIsUp` begins with `guests.PluggedChanged`, because Windows reports a USB change only to the tray window, which comes after `Begin`.
- `fetchFor`: takes the context of the whole run. With the one of the window, closing it would break off the download.
- `stop`: the new Commander after an update starts only once the icon is gone. It waits up to `lockWait` for the locks, which are free by then unless a device didn't stop.
- `handoverOf`: when a device doesn't stop, the plugins and the locks are left alone. Taking the locks again would wait for the supervisor, which can be waiting for the KB7. When the locks can't be taken again, the devices stay paused and the plugins closed, because another Commander can be using them. The user can try the change again, which takes the locks again if it fails, or quit Commander: neither needs the locks.
- `pressedKeys`: the one `action.Keys` of the program, for the KB7's loop and for every module. `commanderRun.starts` is the one launcher in the same way.
- `outside`: everything that reaches out of Commander's own folder. Add a new thing of that kind there, so that a test version with [pretend devices](guestdevices.md#it-leaves-the-pc-alone) leaves it alone.
- `portableHome`: isn't the configuration folder itself, because `settings.toml` there is the folder's own file, which names the default profile.

The tray

- `OnSuspend`: tells the second program that the PC sleeps, on the tray's thread, and takes at most 1.5 s. On a wake the modules hear it first, and then the program, which doesn't wait.

- `outcomeBalloons`: a loop that has just started is recognized by a `Run` of `{Profile: -1}` without `Waiting`. Only the supervisor reports that.
- `openFailureText`: the shell reports "file not found" also for a file that is there but has no program to open it, so the text says "missing" only after a look at the disk.
- `controlDeps`: `Reload` and `Apply` also reload the device modules. A save for the KB7 can change the game profiles, which the DisplayPad follows too.

Calls to Windows

- `shellOpen` and `runElevated`: the shell may use COM, so the thread is locked and COM is set up on it. `seeMaskNoAsync` is there because the caller has no message loop.
- `allowForeground`: Windows lets the window's process come to the front only when the process the user is working with, Commander, allows it first.
- `windowKids.start`: holds the lock across the start, so a connection from the new process waits in `has` until the process is listed.
- `servedConn`: leaves `windowConn` as soon as it is closed, while calls of the old window may still run. So a new window can connect at once.
- `setupLostPreferences`: is 3 because a Go program that panicked ends with 2. The Setup has the same number (`LOST_PREFERENCES`).
- `failMark` and `serviceBadArgs`: exit codes with the mark can't be mistaken for the 2 of a Go program that panicked, or for the codes Windows gives a process that crashed, which have bit 31 set.
- `packFields`: `TASKDIALOGCONFIG` and `TASKDIALOG_BUTTON` have no padding, which a Go struct can't express, so they are written field by field.
- `taskDialogMemory`: holds everything Windows gets an address of, the strings included, in one object on the heap. The dialog runs Go code in its callback, which can move the stack.
- `taskDialogCallback`: is made once, because callbacks are never freed and their number is limited.

Updates

- `swapMu`: is held for the steps of a swap, so Commander never ends between them. `waitSwap` only waits for it; after `updCtx` has ended no new swap starts.
- `updater.install`: opens the download right after it is written, and holds it through the fetch of [the second program](secondfile.md), the swap and the start. The lock on the program folder is held as long, and given back right before the start, because the new version takes it.
- `updater.watch`: only when every device stopped and the locks are free (`hasLetGo`). Otherwise the new version would wait for this one, and this one for the new version.
- `lookAtUpdate`: comes before everything else that can fail, so a version that can't read its settings is put back too. It hands the arguments on without `--updated-from`.
- `ownProgram.settle`: writes `up` 10 s after the icon came, and only then removes the old program and changes the version in the apps list. `ownProgram.ended` writes it at a normal end, before the devices stop, because Windows gives a program little time at the end of a session.
- `ownProgram.comeUp`: when `up` can't be written, the note goes. With the note `tried` the next start would put a good version away. When that fails too, because another program holds the note, the version stays on trial: `settle` tries again, and `ended` once more. Until then it keeps the lock, so no other update begins.
- `ownProgram.notStarted`: gives the first try back when another Commander runs or is changing its folder. It comes before the message about that, which can stay open for long.
- `ownProgram.note`: `update_old_sum` decides whether an old program may be put back, see [`ownfiles`](ownfiles.md).
- `notedNothing`: only versions up to v0.3.0-beta.3 left an old program without a note. For a later one, `<exe>.old` is a file of the user.
- When the Windows session ends after a swap, the new version isn't started. The next start is its first.
- `devices`: set with `-X main.devices=<version>:<SHA-256>`. The linker says nothing about a wrong name, so a release searches the finished program for the text.
