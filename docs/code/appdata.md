# appdata

The settings

- `settingsMu`: doesn't let a function take it twice. `loadUnlocked` and `save` are for a caller that holds it already.
- `MinSideWidth` and `MaxSideWidth`: the smallest width still shows the marks, a few letters of every name and the GitHub mark; at the largest, the page is still the larger part of a window of 1100 px.
- `plugin_confirm`: which actions of a plugin are dangerous, without a seal. Taking an id out by hand lasts until the plugin's next hello, and an earlier version of Commander drops the table when it saves.

The logs

- `OpenWindowLog`: the window has a log of its own because two processes must never write and rotate the same file. So `SetLogLimit` leaves the current `window.log` alone; the window reads the new limit from the settings, at most a minute later.
- `logFile.rotate`: closes the file first, because Windows doesn't rename an open one.
- `logFile.Write`: give it whole lines, as `log.Logger` does. A profile folder that is split over two calls isn't replaced.
- `startsFolder`: outside Windows, a match right after a letter, a digit, ".", "_" or "-" is refused, so that `/var/root` isn't damaged when the home folder is `/root`. It leaves `-I/home/ann` as it is; that is accepted.
