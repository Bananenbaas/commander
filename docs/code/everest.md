# everest

The reports are in [EVEREST.md](../EVEREST.md).

- `modules/everest` starts the loop, reports its state and passes on reloads,
  changes of devices and resume. The module uses the same process list and
  Base Camp service as the DisplayPad. It releases the keyboard while Base
  Camp runs. A save then answers with `refused` set to `held`.
- The loop alone reads and writes. It checks the collection with
  `device.Layout`, reports a mismatch through `device.Judge` and opens
  it with `device.OpenInOut`. The transport adds the zero report ID and
  checks all 64 bytes with `Allowed`. The check has its own bounds so a
  change in the builders cannot extend the list of allowed reports.
- `selected` follows the game switch and the order in which programs
  started. The profile files have the same names as the DisplayPad files.
  The default profile supplies lighting for a profile without a file.
  Without either file, the loop only checks the parts. It compares reports
  with the last acknowledged lighting and forgets that report after a
  disconnect, a resume or a change of parts.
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

Speed steps 1 through 5 start at the lowest measured byte. The Tornado
steps are 06, 06, 07, 08 and 08. Brightness defaults to 75. Off always
uses the captured value of 75.
