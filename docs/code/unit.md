# unit

A unit is a device that Commander only knows as data: a name, a maker, a kind,
`read` or `write`, and parts. The first part is lighting, with zones and effects.
`layout.Unit` is the description, `unit.Link` is what sends to the device, and this
package turns the two into an ordinary device module. No device id, maker, or product
name is in this code. [`guestdevices`](guestdevices.md) has the only `unit.Devices` and the only link.

"Unit" is a word for the code. It's in no text that users see.

## The description

- `layout.TakeUnit` is the only way in, for a device that is found and for one that is
  read from the folder. It refuses a bad id, a missing or long text, a control
  character, an access other than `read` or `write`, more than 32 parts, zones, or
  effects, and anything that is there twice. What it doesn't know, it leaves out and
  names for the log: another part, another version or scope, another effect.
- An id has lowercase letters, digits, and hyphens, with a hyphen inside. The hyphen
  keeps it apart from the ids of the built-in devices and from names that Windows
  keeps for itself. A zone's id needs no hyphen, so `constructor` is a valid one.
- These limits are rules for every file that describes a model, because a device that
  breaks one is refused whole and gets no row and no page:

  | What | Limit |
  |---|---|
  | The id of the device | 64 characters, with a hyphen inside, such as `acme-comet` |
  | The id of a zone | 64 characters |
  | Name, maker, kind, software, and the label of a zone | 64 characters each. Only software can be empty |
  | Parts, zones, and effects | 32 each |

- `Unit.Shown` is the one place that says which forms have a page: with access `write` a
  keyboard with one zone, a mouse with two or more, and a lighting controller with one to eight channels of
  which at least one can be set, and with access `read` every one of those kinds. Another form gets no row, no page, and no new file, and the log says
  so.
- A device with access `read` (`Unit.ReadOnly`) is used like any other, so its status and
  what was read from it come in. It gets no `Apply` and follows no game profile, so its row
  in "What each device does" on a game profile's page says "Not affected".
- A zone with `untried` is a part on which nobody saw a color work. People see it, and nothing is
  ever sent to it. A zone with `empty` has no lights connected, as far as the device last said. Both
  are left out of the file when they aren't so.
- `wireless` only changes the kind in the line under the heading: "wireless mouse".
- `software_stays` says that the maker's program keeps running in the system tray after its
  window is closed, and that its icon there has a menu with Exit. Only then the notice of a
  device that is held has a "?", because its text says exactly that. Check it on a PC
  before a maker gets it. NZXT CAM has it because its text was approved. Nobody has checked its icon and its menu on a
  PC yet.
- `kind` is a word with underscores. The line under the heading shows it with spaces: "lighting controller".

## The link

- `Use` takes the device and gets a function for its status. `Apply` sends the whole
  lighting. `Release` is true once nothing uses the device anymore; it's asked again
  until then, also after a `Use` that failed.
- Every status is whole and comes in the order in which it was true, those from during
  `Use` and `Apply` included. `see` never blocks. A status of an earlier `Use` counts for
  nothing.
- `Status.Read` is what was read from the device: the firmware, the report rate in Hz, and
  the battery. What wasn't read is empty or 0, and `HasBattery` says whether the level
  counts. The window shows none of it while the device isn't ready.
- `Status.Read.Lights` has the zones with lights connected, and is nil when the link can't tell. While
  the device is ready it sets `empty` of each zone in the unit, and that stays while the device is
  held or away and after a restart. Before the first answer no zone is `empty`, so the window never says that nothing
  is connected while nobody asked.
- `Status.OnlyReads` says that a device whose description says `write` can't be changed
  now, such as one with firmware that nobody tried. `View` then gives its unit with access
  `read`, so the window and the loop treat it like any device that only reads. The remembered
  file keeps `write`. The link has to say it in every status until the device can be changed
  again. Then it gets its lighting at once.
- `Status.TakesOther` says that the device said no to the last lighting. The loop goes on choosing
  the lighting, and sends it as soon as it's another one. The same one isn't sent again.
- `Status.Rev` is the number of the lighting that the device has, and 0 is none from
  Commander. The numbers only go up while Commander runs, also after the device was off
  or got a new link.
- `Apply` gets every zone that can be set, of a lighting controller only those that were set. It gets colors as `#RRGGBB` in capitals, and no color or brightness
  for an effect that doesn't take them.
- The context of `Use` and `Apply` ends after 10 seconds, and at once when the device is
  gone, gets another link, or is turned off.
- `View.Holder` is who holds a device: Windows Dynamic Lighting, or `Unit.Software`. The
  sentences and the "?" come from `module.HeldLines` and `module.HeldHelp`.
- `Unit.Software` is the name of the program that windows and logs use for a device that
  is held. The name of the process is for the link's own log lines.

## Devices

- `Remembered` adds the devices from `layout.LoadUnits`, `Found` adds or replaces one,
  and `Gone` leaves its row and takes its link. `Lost` does that too, and says why, for a
  device that can't be used because nothing is left that could talk to it. The reason stays until
  the next `Found` or `Gone`, also while the device is turned off and on. Call them from one goroutine. They hold
  no lock while they call `Host` or a link.
- A device that is found again gets its new zones and effects at once. Its name, maker,
  and kind in the lists change at the next start.
- A device that turns into a form without a page is `Hidden`: `Registry.Modules` leaves
  it out, and its link is released. `Hidden` reads one atomic value, because the registry
  asks it under its own lock.
- `Device.keep` hands the unit to `Host.Remember`: when the device is found, and when the zones
  with lights changed. `startKeeping` lets only one write at a time, and that one also writes what changed
  in the meantime. The loop starts it on a goroutine of its own, so a slow disk doesn't hold up the lighting.
  `Stop` waits at most one second for it, after the device is released.
- When `Host.Remember` fails, the device works as usual. Only its row while it's away is
  missing after the next start.

## The loop

- One goroutine per device that is on. Without a link, or while the device isn't
  connected, it waits without a timer.
- A new link first waits until the old one has released the device.
- While the device is connected or held, the loop looks once a second which programs
  run. The first look comes before the first `Apply`, so Desktop's lighting doesn't flash
  before a game profile's. Without a good look nothing is sent, and later the choice
  stays as it was.
- It sends when the lighting differs from what the device took, or when a status that
  came since says `Rev` 0. A lower `Rev` is an old status.
- What failed is sent again after 5 seconds. A save, another game profile, and a new
  connection don't wait for that. A device that keeps saying `Rev` 0 gets the same
  lighting at most once per 5 seconds.
- `Send` reads the files again and answers within 5 seconds. It says "sent" when the file
  supplies the lighting that counts now, or is the active game profile's, and the device
  has that lighting. So removing the lighting of the active game profile is sent once
  Desktop's is there.

## Files

`devices/<id>/settings.toml` remembers the device, so that it has its row and page while
it's away. A folder in `devices/` counts as such a device only with a valid id and the
`[device]` table in this file (`folder.Units`). `Units` looks for the line that opens the
table and doesn't decode the file, so a device with a damaged file still counts and its
lighting goes along with a game profile. A file that can't be read counts too. Another
folder, such as a copy of `devices/kb7/` made by hand, is never read, watched, or
changed when a game profile is saved, deleted, duplicated, or loaded.

```toml
[device]
maker = "Acme"
name = "Comet"
kind = "mouse"
access = "write"
software = "Acme Studio"
software_stays = true

[[device.part]]
part = "lighting"
v = 1
scope = "profile"

[[device.part.zone]]
id = "logo"
label = "Logo"

[[device.part.effect]]
id = "color"
colors = 1
brightness = true

[[device.part.effect]]
id = "off"
```

`devices/<id>/profiles/<file of the game profile>` has the lighting, with
`desktop.toml` for Desktop:

```toml
[[zone]]
id = "logo"
effect = "color"
colors = ["#FF9A3D"]
brightness = 80
```

`UnitPart.Looks` says what a file means for the zones that the device has now, for the
window and for the link. `UnitPart.Sent` makes the form for the link.

| Case | What happens |
|---|---|
| No file | Desktop's lighting. Without that nothing is sent, and the device keeps its last look |
| A zone in the file that the device doesn't have | It stays in the file and isn't sent or shown |
| A zone of the device that isn't in the file | Shown and sent as Off. A channel of a lighting controller was never set then: it's shown as such, isn't sent, and keeps what it has |
| A zone that is `untried` | Never in the lighting, not sent, and never saved. An entry in the file stays there |
| An effect that Commander doesn't know | Shown and sent as Off. The entry stays until the user changes that zone |
| Off with a color | The color stays in the file and isn't sent |
| No brightness | 75. It goes from 1 to 100 |
| An unknown key or a damaged file | Refused with the line. Nothing is sent, also not Desktop's lighting, and the file is never written over |
