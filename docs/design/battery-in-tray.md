# The battery of a wireless device in the notification area

Status: approved on 2026-12-02, texts included. Built on
2026-12-02, tested against fakes only; not yet tried on our PC.

## Intent

The goal is to see how full a wireless mouse is without opening the
window: in the tooltip of Commander's icon, and, as an option, as a battery
icon of its own whose bar moves with the level.

## Goals

- Commander reads the battery of every connected wireless device with one
  (today the G703) every 5 minutes, read only; not while the device's own
  software runs (G HUB for the G703), as the mouse page does.
- The tooltip of Commander's icon adds each one: `· G703 95%` (or
  `· G703 95%, charging`).
- A setting "Battery in the notification area": Off (the default) or one of
  the wireless devices with a battery. When one is chosen, a second icon
  next to Commander's shows a battery whose bar fills with the level: green,
  orange below 30 %, red below 15 %, blue while charging; gray without a bar
  while the level is not known. Its tooltip gives the exact level.
- One battery icon at a time. A device that appears later shows up in the
  choice by itself.

## Drawn

As previewed on 2026-12-02 (`kb7-transfer/battery-icon-preview.png`):
a horizontal battery with its nub on the right, outline white, the bar
inside it, at 16 to 32 px. No bolt for charging: it did not read at 16 px;
charging is the blue bar.

## Texts (approved)

| Place | Text |
|---|---|
| Settings heading | Notification area (on the tab General) |
| Label | Battery |
| Choice | Off, or the device's name (G703) |
| Explanation | Shows a battery icon next to Commander's icon. Point at it for the exact level. |
| Battery icon tooltip | G703 battery: 95% / G703 battery: 95%, charging |
| Level not known | G703 battery: not known |
| Commander icon tooltip | ... · G703 95% (also while the battery icon is off) |

## Open for the implementation

The second tray icon (its own id in the notification area, added and
removed with the setting), the drawing at the sizes the tray asks for, the
5-minute read beside the mouse page's reads, the tests.

## As built

- **Package `internal/battery`.** `Reader` reads each device when Commander
  starts, again once 5 minutes have passed since its last read, and every
  device 2 s after Windows reports a device change (`WM_DEVICECHANGE` with
  `DBT_DEVNODES_CHANGED`, which every top-level window gets, the tray's
  hidden one included). A G703 switched on behind a receiver that stays
  plugged in is no device change: it is seen at the next 5-minute read.
  The texts of both tooltips are made here (`IconTip`, `TipPart`).
- **The read** is `mouse.Owner.Battery`: the same owner, and so the same
  lock, as the mouse page's calls. While a G HUB process runs, or the
  processes cannot be listed, nothing is opened and the level is not known.
  Otherwise it opens the mouse with the usual check (ping, name, onboard
  description) and asks for the battery voltage only; nothing is written.
  A read that is skipped still counts for the 5 minutes.
- **While charging** the level is the voltage's estimate, as the approved
  text "G703 battery: 95%, charging" shows a level. The mouse page still
  leaves the level out while it charges.
- **Commander's tooltip** shows only levels that are known; the status in
  front of it is cut, with an ellipsis, so the battery part stays whole
  within 127 UTF-16 units.
- **The setting** is `battery_tray` in `%APPDATA%\Commander\settings.toml`,
  beside the theme: absent for Off, else the device's id (`g703`). Settings
  shows the section once Commander offers a device: one whose battery was
  read since it started, one the window knows (the G703 in the sidebar), or
  the one chosen.
- **The second icon** has id 2 in the notification area. `tray.SetSecond`
  adds, changes or removes it; it is added after Commander's own icon, again
  after Explorer restarts, and a refused add is tried again every second.
  It is drawn pixel by pixel (`icon.DrawBattery`) at 16, 20, 24 and 32 px:
  the inside of the battery is dark, so the white outline also shows on a
  light taskbar. A click on it does what a click on Commander's icon does:
  the left button opens the window, the right one the menu.

## Commander's icon or an icon of its own (2026-12-04)

Tried on our PC on 2026-12-04, the second icon surprised: Commander has one
window and one icon, and Windows 11 puts every new icon behind the arrow of
the notification area, so the battery looked as if it never came. Since
then the setting has a second choice, shown while a device is chosen.

| Place | Text |
|---|---|
| Label | Show it as |
| Choices | Commander's icon (the default) / Separate icon |
| Explanation, Commander's icon | Commander's icon turns into a battery. When something is wrong, the helmet comes back with its warning. Point at it for the exact level. |
| Explanation, its own icon | Shows a battery icon next to Commander's icon. Windows puts a new icon behind the arrow at first: drag it to the taskbar once. Point at it for the exact level. |

- **Commander's icon** shows the same battery drawing in place of the
  helmet (`tray.SetMain`), and there is no second icon. While the loop has
  failed or the KB7 does not answer, the helmet is back with its red dot or
  its blinking lamp (`useMain`): a warning always wins. The tooltip is
  Commander's own, which names the level already.
- **A helmet with a bar under it** was drawn and dropped: at 16 px the bar
  has no room for a fill (`kb7-transfer/drafts/tray-battery-preview.png`).
- **The choice** is `battery_own_icon = true` in `settings.toml`, absent
  for Commander's icon. A settings file from before the choice has
  `battery_tray` alone, so its battery moves into Commander's icon.
- Tried on our PC on 2026-12-05: the helmet turns into the battery, and
  the choice changes both icons at once, both ways, without a restart.
  The helmet coming back for a warning is tested against fakes only.