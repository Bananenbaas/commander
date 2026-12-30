# everest

The reports are in [EVEREST.md](../EVEREST.md).

- `modules/everest` starts the loop, reports its state and passes on reloads,
  changes of devices and resume. The module uses the same process list and
  Base Camp service as the DisplayPad. It releases the keyboard while Base
  Camp runs. A save then answers with `refused` set to `held`.
- The loop alone reads and writes. It checks the collection with
  `device.Layout`, reports a mismatch through `device.Judge` and opens
  it with `device.OpenInOut`. If Windows lists the keyboard but can't read
  its lighting collection, the loop checks again every two seconds until
  `device.Judge` decides. If the keyboard is missing, it checks every ten seconds.
  The transport adds the zero report ID and checks all 64 bytes with
  `Allowed`. The check has its own bounds so a change in the builders
  cannot extend the list of allowed reports.
- `selected` follows the game switch and the order in which programs
  started. The profile files have the same names as the DisplayPad files.
  The default profile supplies lighting for a profile without a file.
  Without either file, the loop only checks the parts. It compares reports
  with the last acknowledged lighting and forgets that report after a
  disconnect, a resume or a change of parts.
- The port keeps the last state answer it read. `dockAllowed` compares the media
  dock's settings with that answer, and every write uses the answer up, so settings
  go out only right after a state query and no other byte can change.
- `dockDue` asks for the settings to be compared with the dock: after a save, at a
  connection, and when the dock is attached. `dockTried` stops a second write until
  the next save, a resume, or a dock or keyboard that was really gone. A keyboard
  that only missed an answer is opened again without another write.
- Without a `[dock]` table the loop sends the dock nothing. With one it sends the
  time at a connection, when the dock is attached, after a save, once an hour, and
  when Windows' local time jumps by more than two seconds. That covers the clock,
  the time zone, and daylight saving time. `pcinfo.LocalTime` asks Windows, because
  Go reads the time zone only once.
- PC values go out right after a state answer, only for what the dial has open or
  the screensaver is set to. A value that can't be read is left out. The first value
  of a load comes a second later, as it needs two measurements.
- `saveEverestDock` accepts `settings` and answers as `saveEverest` does. `sent` is
  set only when a state query after the write shows the saved settings.
- `dockSettings` in the state holds the saved settings with `saved` true, else what
  the dock said last, else the defaults. `dockChoices` holds what can be chosen.
- `gameProfile` says in `lighting` whose lighting the keyboard uses (`lightingUses`):
  `own`, `desktop`, or `desktop-none` when the default profile has none either. The default
  profile always has `own`, as with the DisplayPad's buttons. Lighting that can't be read
  leaves the row out, and the log has the reason.
- `saveEverest` accepts a game profile ID and lighting or null. A save uses
  the store's lock, file check, backup and replacement. The loop reads the
  saved settings again before it answers. A successful save has `sent` set
  only when the keyboard answered the lighting for that file.
- The window reads `profiles` by game profile ID, with `desktop` for the
  default. A null value means no file. `active` gives the selected game
  even if the default supplies its lighting. `adjusts` gives the kinds,
  number of colors, speed, directions and brightness of each effect.
  For an effect with kinds, the number of colors is the maximum.
  One uses the first color, two uses both and rainbow uses neither.

## A file in devices/everest/profiles

```toml
[lighting]
effect = "wave"
kind = "two"
color = "#12AB34"
color2 = "#FC3075"
speed = 3
direction = "left"
brightness = 75
```

Speed step 1 is the slowest and has the highest byte. Brightness defaults to 75. Off always
uses the captured value of 75.

## devices/everest/settings.toml

```toml
[dock]
clock = "digital"
menu_color = "#F0CC20"
screensaver = true
screensaver_after = 30
screensaver_shows = "clock"
screen_off = false
screen_off_after = 30

[dock.menus]
clock = true
profile = true
lighting = true
volume = true
brightness = true
pc_info = true
```

Every key is needed, at least one menu is on, and times are 5 to 3600 seconds.
`screensaver_shows` can also be `stopwatch`, `timer`, `volume`, `brightness`, `cpu`,
`gpu`, `disk`, `internet`, `memory`, `picture`, or `apm`. The window offers `apm` only
while it is set.
