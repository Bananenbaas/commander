# The battery of a wireless device in the notification area

Status: approved by the owner on 2026-12-02, texts included. Not built.

## Intent

The owner wants to see how full his wireless mouse is without opening the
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
  orange below 30 %, red below 15 %, blue while charging; grey without a bar
  while the level is not known. Its tooltip gives the exact level.
- One battery icon at a time. A device that appears later shows up in the
  choice by itself.

## Drawn

As previewed to the owner on 2026-12-02 (`kb7-transfer/battery-icon-preview.png`):
a horizontal battery with its nub on the right, outline white, the bar
inside it, at 16 to 32 px. No bolt for charging: it did not read at 16 px;
charging is the blue bar.

## Texts (approved)

| Place | Text |
|---|---|
| Settings heading | Battery in the notification area |
| Choice | Off, or the device's name (G703) |
| Explanation | Shows a battery icon next to Commander's icon. Point at it for the exact level. |
| Battery icon tooltip | G703 battery: 95% / G703 battery: 95%, charging |
| Level not known | G703 battery: not known |
| Commander icon tooltip | ... · G703 95% (also while the battery icon is off) |

## Left to the builder

The second tray icon (its own id in the notification area, added and
removed with the setting), the drawing at the sizes the tray asks for, the
5-minute read beside the mouse page's reads, the tests.
