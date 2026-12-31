# appdata

The settings

- `settingsMu`: doesn't let a function take it twice. `loadUnlocked` and `save` are for a caller that holds it already.
- `order` in `[devices]` and `profile_order`: v0.4.0-beta.1 reads a file that has them and ignores them, but leaves them out when it saves a setting.
- `show_disconnected_devices`: without it the devices show, so `ShowDisconnected` is a pointer. An earlier version of Commander leaves the key out when it saves a setting, and the devices show again.
- `MinSideWidth` and `MaxSideWidth`: the smallest width still shows the marks, a few letters of every name and the GitHub mark; at the largest, the page is still the larger part of a window of 1100 px.
- `plugin_confirm`: which actions of a plugin are dangerous, without a seal. Taking an id out by hand lasts until the plugin's next hello, and an earlier version of Commander drops the table when it saves. `"*"` (`action.EveryID`) in the list stands for every action of the plugin, and as the name of the plugin for every plugin. `withConfirms` puts it there when the lists of a take-over don't fit, and nothing but editing the file takes it out.
- `devices_files`: one text with `|` between the files, each a path or `path*sum` with its SHA-256, because the Setup's script reads only texts before the first table. `ChangeDevicesFiles` writes only when something is different. An earlier version of Commander drops the key when it saves.
- `update_old_sum`: the SHA-256 of the program in `update_old`. An earlier version of Commander drops the key when it saves, so it never stands beside the name of a later update.
- `LoadUpdateFiles`: reads only its own keys. A new version that can't read another setting still knows the program it has to put back.
- `save`: flushes the file before it replaces the old one. After a power cut the settings could have the right name and nothing in them.
- `readPortableSettings`: refuses a file the TOML library can't bear, before the library sees it. Go can't catch a full stack or a lack of memory: either ends Commander. A nested array takes about 0.5 KB of stack per bracket (537 MB for 1 MiB of them, twice that with `-race`, and Go stops at 1 GB). Nested inline tables and dotted keys take memory that grows with the square of their depth, as the library keeps the full path of every key: 64 KiB of `{a=` took 17 GB. `maxPortableNesting` counts every `[`, `{` and `.`, also those in texts, which is at least the depth. `maxPortableSettings` is there for one very long table name above many keys. With both limits the worst file found took 1 MB of stack and 340 MB of memory.

The logs

- `OpenWindowLog`: the window has a log of its own because two processes must never write and rotate the same file. So `SetLogLimit` leaves the current `window.log` alone; the window reads the new limit from the settings, at most a minute later.
- `logFile.rotate`: closes the file first, because Windows doesn't rename an open one.
- `logFile.Write`: give it whole lines, as `log.Logger` does. A profile folder that is split over two calls isn't replaced.
- `startsFolder`: outside Windows, a match right after a letter, a digit, ".", "_" or "-" is refused, so that `/var/root` isn't damaged when the home folder is `/root`. It leaves `-I/home/ann` as it is; that is accepted.
