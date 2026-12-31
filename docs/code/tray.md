# tray

The window

- `create`: makes a normal top-level window. A message-only window gets no TaskbarCreated broadcast, no device changes and no end of the session. `ChangeWindowMessageFilterEx` lets TaskbarCreated through when Commander runs elevated.
- `showMenu`: without `SetForegroundWindow` the menu stays open when the user clicks elsewhere.
- `Options.OnEndSession`: runs on the window's thread while Windows waits for the answer, so it must return within 5 s. It may call `SetTip`, `SetFailed` and `Balloon`, which only post, but must not wait for the tray. When the end is called off, the tray stays and `Done` stays open; the caller starts again what it stopped.
- `Options.OnSuspend`: runs on the window's thread too, and Windows waits about 2 s for the answer before the PC sleeps. So it must return within that. A PC with Modern Standby can sleep without telling.

The icons

- `add` and `syncSecond`: `NIM_ADD` can report a failure while the icon was added after all (a time-out at sign-in), and it fails when the shell still holds the icon. A `NIM_MODIFY` that works shows that the icon is there.
- `addWait`: at sign-in the notification area may not be there yet. `Run` then returns after this wait, and the icon follows as soon as it can.
- `remove` and `removeSecond`: ask the shell even when no add was seen to work, so no icon is left behind.
- `syncMain`: gives the shell the new icon before it destroys the old one.
