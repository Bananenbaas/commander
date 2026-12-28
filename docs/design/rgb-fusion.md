# Motherboard lighting (Gigabyte RGB Fusion 2) in Commander

Status: approach approved on 2026-12-02; zones, effects and power off measured
on 2026-12-24, and the page and its texts approved that day. The core and the
page are built (see "As built"). The sections up to "What is known" are the
design of 2026-12-02; where they differ, "Decisions (2026-12-24)" and what
follows it count. Protocol notes: `docs/RGBFUSION.md`.

## Intent

Our Gigabyte X570 AORUS MASTER has an RGB Fusion 2 USB controller
(ITE IT8297, USB `048d:8297`). It lights the board itself and what hangs on
its headers, among them the RGB of our case fans. Today only Gigabyte's RGB
Fusion can set that lighting, and it is used reluctantly. The goal is to set
the board's lighting in Commander, next to the KB7, the G703 and the
DisplayPad, and close Fusion for good.

## Goals

- The board shows as a device in the window, with one tab: Lighting.
- Per zone, as RGB Fusion shows them on this board: LED_C1, LED_C2, the two
  digital LED headers and the board's own strips (exact names and count from
  our Fusion screen, see questions):
  - Off.
  - Static color (in Commander's words: One color).
  - Brightness.
  - "Not set by Commander": the zone is not written and keeps what it has.
- Effects: static first. Then, only for effects the controller has built in
  (OpenRGB's effect ids for `CC 20`..`CC 27`), and each one measured before
  it is offered: pulse (Breathing), flash, color cycle. Built-in effects
  run in the controller, so they need no program running.
- The streamed effects of the digital headers (per-LED colors, `CC 58` and
  `CC 59`) later, through Commander's own lighting engine (the KB7's layers
  and effects), as a second step.
- The lighting stays on the board after Commander closes, as far as the
  controller keeps it (measured for static: yes, while powered).
- The module can be switched off in Settings; then Commander never opens the
  controller.

## Non-goals

- Fan speed, pump, temperatures, cooling of any kind.
- Calibration (`CC 33`): it writes to the controller's flash.
- Saving to flash (`CC 5E`): not seen in any capture. Not sent until it has
  been measured on its own, and only after an explicit start.
- Lighting per game profile. The settings are one set for the board; a link
  to the game profiles can follow the way the DisplayPad does it.
- Other Gigabyte boards, other RGB Fusion controllers (`048d:5702`, `8950`
  and the like). Only our controller is measured.
- Lighting on the RAM, the graphics card or other parts that Fusion also
  drives through their own controllers.
- Linux: pages and logic build there; device access Windows first.

## Anti-goals

- No board layout from OpenRGB: `GigabyteFusion2USB_Devices.cpp` is
  GPL-2.0-only and is not read for this work. Which register is which zone
  comes from our captures only.
- No command that is not listed as confirmed or observed in
  `docs/RGBFUSION.md`. No reset commands of other chips.
- No fight with RGB Fusion: while it is in use, Commander sends nothing.
- No claim on the page about what the board shows unless it was seen: the
  controller cannot be read back for effects.
- No write to the controller at Commander's start unless the user saved
  lighting for it in Commander.

## What is known

| Item | Source |
|---|---|
| USB `048d:8297`, answers `IT8297BX-GBX` to `CC 60` (GET, from byte 12) | measured, captures 64 and 65 |
| Feature report `CC`, 64 bytes, vendor collection | measured |
| `CC 20`..`CC 27`: one zone each; byte 2 zone bit, byte 11 effect (`01` static), byte 12 brightness, bytes 14..16 blue, green, red | measured, see `docs/RGBFUSION.md`; layout as OpenRGB's `PktEffect` |
| Fusion clears `CC 20`..`CC 27` to zero, then writes, then `CC 28 ff` | observed |
| `CC 28 ff` applies | measured; OpenRGB: fast apply |
| Static colors stay after Fusion closes; Fusion sends nothing on close | seen (65) |
| `CC 32 nn` built-in effect of a digital header on or off | observed; meaning from OpenRGB |
| `CC 34` LEDs per digital header | observed at Fusion's start; meaning from OpenRGB |
| `CC 58`, `CC 59` per-LED colors, 19 LEDs a report; about 7700 during a rainbow | observed; meaning from OpenRGB |
| Effect ids `02` (Breathing) and `04` (Color cycle), five timings each | measured on 2026-12-24, see `docs/RGBFUSION.md`; the other ids OpenRGB only |
| `CC 5E` save to flash | OpenRGB only, not seen |

Measured since, on 2026-12-24: which register is which zone, Off as static
black, a digital header with a color through its register after `CC 32`, one
zone applied without touching the others, Breathing and Color cycle on every
zone, and that a full power off loses the colors. On the digital headers also
the five speeds of both effects, and Color cycle at four levels of brightness.
The results are in `docs/RGBFUSION.md`.

Still to measure:

1. One color below 100 % brightness (byte 12), in a test build.
2. Whether the colors survive sleep.
3. Whether RGB Fusion still sends anything while it runs without a window, and
   how long its programs run after Windows starts.
4. Whether RGB Fusion is without a window for 2 s or more while it starts, for
   example between a start window and its main window. Commander would then
   take it for closed and send. The log shows it as "RGB Fusion has closed".

## The page

The motherboard has one tab, Lighting. The top card shows the board with
a card for each part beside it. Select a card or click its light on the
drawing. The card and its line take the accent color. Both connectors
of a pair select the same part. The keyboard and screen reader use the
cards. Below the drawing, Effect and the settings for the selected effect
stand side by side where they fit.

Each card shows the name, effect, color mark, speed in words and brightness
as on the G703. Off and a part that says "Not set by Commander" are dark.
The latter keeps its "?". The picture shows the draft, including changes
to other parts. Breathing and Color cycle use the five timings of each
effect. Reduced motion keeps the preview still.

Save and Discard as on the other pages.
There is no Advanced tab: the controller can't be read, so there are no
default settings to save or restore, and the notice about RGB Fusion stands on
the Lighting tab. Once the page has more tabs, the card of that notice goes on an
Advanced tab as well, as on the other devices.

## Storage

In the configuration folder, `devices/motherboard/settings.toml`, written only
by `internal/store`, atomic and with a copy of a file edited by hand as the
other files:

```toml
[[board]]
name = "X570 AORUS MASTER"

[[board.zone]]
id = "d_led"
effect = "color"
color = "#00AAFF"
brightness = 100
speed = 3
```

- `effect` is `color`, `cycle`, `breathing` or `off`. Off keeps its color.
- A zone that was never set isn't in the file.
- One `[[board]]` per motherboard, so a folder shared by two computers keeps
  both. A save changes only this computer's board.
- An `id` this board doesn't have stays in the file, is never sent and is
  named in the log.
- The register of a zone is in the code, never in the file.

## What Commander sends, and when

Nothing is sent until the user saves. After that the saved zones are sent:

- on Save;
- at every start of Commander, and when the device is switched on in Settings;
- when the controller comes back, and after resume from sleep;
- when RGB Fusion's window has closed.

A send is `CC 60` (who are you), the reset below when it is needed, `CC 32` when a digital header is among the
zones, one effect per saved zone and one `CC 28` with only their bits. The
controller is opened for it and closed after. With nothing saved the controller
is never opened, and a zone that was never set is never sent.

### The reset before a moving effect

After a full power off, Color cycle and Breathing leave the lights in the
controller's own orange until it had a full reset (measured on 2026-12-26, see
"The reset" in `docs/RGBFUSION.md`). So Commander sends that reset itself:

- It is owed after each start of Commander, each resume from sleep, and each
  return of the controller. Turning the device on in Settings counts as a start.
  Only a controller that was really gone counts as a return, not a list of
  devices that couldn't be read or a controller that was refused for a while.
- It goes out right before the saved zones, in the same send, as soon as one of
  them has Color cycle or Breathing. One color and Off don't need it, so the first
  save of a moving effect can be the one that carries it.
- Then it is done, so other saves don't make the lights flicker. If a packet
  fails before the last `CC 28`, it stays owed, and the next try sends the reset
  and all saved zones again.
- Once it has begun, the reset and the zones after it are sent to the end, also
  when Commander stops meanwhile, unless the controller fails. The stop waits for
  it. Otherwise the board would stay dark.
- When Commander sees RGB Fusion since then, the reset is no longer owed, because
  RGB Fusion sends it when it starts. This counts when a check finds RGB Fusion in
  use, and when it finds it without a window while the check before found it not
  running. What was seen before doesn't count, and neither does a check that
  couldn't read the windows, or RGB Fusion seen while the controller was gone.

**The reset turns every zone dark, also a zone that was never set in Commander.**
Commander doesn't write a look to that zone, so it stays dark until it is set in
Commander or in RGB Fusion. The "?" after "Not set by Commander" on the page says
that such a part can go dark, and what to do.

## When RGB Fusion runs

Measured on 2026-12-24: RGB Fusion 3.24 is one program, `RGBFusion.exe`, with
administrator rights and without a Windows service. Closing its window leaves
the process running, without a visible window and without an icon in the system
tray. It keeps the controller open but shared, so Commander can still open it.
Whether that hidden process sends anything isn't known.

So a running program isn't enough to count as in use, or closing RGB Fusion
would never give the lighting back. Commander checks every 2 s, and RGB Fusion
is in use while:

- `RGBFusion.exe` has a visible top-level window (`procs.Shown`), also when it
  is minimized. A window hidden in the background doesn't count. Windows lists
  the windows of a program with administrator rights to a Commander without
  them.
- `SelLed.exe` or `SelLedV2.exe` runs, with or without a window. They set RGB
  Fusion's lighting at logon and end. If they counted only with a window,
  Commander would send while they still run, and their colors would come last
  and stay.

When the list of windows can't be read, or `RGBFusion.exe` runs in another
session, whose windows Windows doesn't list, it is in use as long as it runs,
and the log says why. The session comes from the list of running programs, as
Windows refuses it to a Commander that asks about a program of another account.

A program without a window that sends would leave its colors on the board until
the next send: Commander sends nothing when that program ends. The log names it
once each time it starts to run without a window.

While RGB Fusion is in use nothing is sent, also not at the start; the page
shows the notice, its settings can't be changed and Save is refused before
anything is written; the sidebar shows the warning as for the other devices.
RGB Fusion counts as closed after two clear checks in a row, as its programs
don't end at the same moment. A save doesn't wait for the second check.

## Switching RGB Fusion off

Approved on 2026-12-24. RGB Fusion keeps running after its window is closed, and
nothing in Windows offers to stop it. So the page shows the notice of the vendor
services while RGB Fusion runs without a window, with a power button that
switches it off. There is no button to switch it back on: opening RGB Fusion does
that. The two sentences while its window is open have no power button.

It goes the way of the services: Commander starts itself once with administrator
rights, as `commander.exe --service off RGBFusion.exe`. The name is fixed, `on`
is refused, and no path, process number or registry name comes from outside. The
result is in the exit code. That run does this and nothing else:

1. It finds `RGBFusion.exe` in the user's own session, opens it and checks,
   through that same handle, that it is the `RGBFusion.exe` of
   `GIGABYTE\RGBFusion` in the folder for 32-bit programs, as Windows gives it.
   The paths are compared as Windows compares them, so a folder whose name only
   looks the same doesn't count.
2. If it has a visible window by now, nothing is changed.
3. It removes one registry value, `SelLed` under
   `HKLM\Software\WOW6432Node\Microsoft\Windows\CurrentVersion\RunOnce`, and only
   if it starts `RunLed.exe` from that folder. A missing value counts as done;
   with anything else in it, nothing is changed. The key is opened once for both
   the check and the removal. Windows has no call that removes a value only if it
   still has a given content, so a change right between the two isn't seen.
4. It looks for a visible window once more, right before it ends
   `RGBFusion.exe`, and stops there if there is one. Then it waits up to 10 s.
5. It reads the value once more and removes it if it came back.

`SelLed.exe`, `SelLedV2.exe`, `GvLedServices.exe`, the driver and the files are
never touched. When a step fails the run stops there. A value it removed before
that stays removed; RGB Fusion is then still running, the page says so, and the
button can be used again.

Commander then checks, without those rights, that the program and the value are
both gone; only then does the switch count as done. Once the program is gone, the
saved lighting is sent once more, if there is any.

When the program is gone but the value is still there, and still starts
`RunLed.exe` from that folder, the notice stays with a red line in place of the
sentence: "Gigabyte's RGB Fusion has stopped, but it still starts with Windows."
The power button beside it tries again. The same run then finds no program and
only removes the value, and the lighting isn't sent again. Without a use of the
button the page says nothing about the value.

Commander remembers this itself, not the page, so the line is still there when
the window is closed and opened again. It goes away once Commander reads that
the value is gone or starts something else, or that RGB Fusion runs, once RGB
Fusion's window was open, and when Commander is started again. While the state
can't be read the page shows nothing.

The red line about any other switch that failed goes away once Commander reads
that RGB Fusion has ended, or once its window was open while the page was shown.
A new RGB Fusion then starts with the normal sentence.

Unlike a service, RGB Fusion needs no time to settle after a switch, so the button
can be used again at once. Only after a run with administrator rights that didn't
end in time does Commander wait, as for a service.

## Approaches

| Approach | For | Against |
|---|---|---|
| **A. Built-in effects, sent once** (`CC 2x` + `CC 28 ff`) | Few writes; works with Commander closed (measured for static); small code | Only what the controller runs by itself |
| B. Commander's lighting engine streams to the board (`CC 58`/`CC 59`, repeated `CC 2x`) | Any effect, in step with the KB7's layers and states | Commander must run; thousands of reports; another loop; nothing stays when it stops |
| C. OpenRGB as a helper (its SDK server) | Many boards at once | Another program to run; its board tables are GPL-2.0-only |
| D. Save to flash (`CC 5E`) after each save | Lighting from power on, without software | Not seen, not measured, flash wear unknown |

**Recommendation: A now**, static and Off first, the built-in effects one by
one as measured. **B later** for the digital headers only, as part of the
lighting engine, once A works. D only if measurement 6 shows the colors are
lost and it is decided so. C not.

## Texts

Approved on 2026-12-24. All other words on the page are those the window has
already.

| Place | Text |
|---|---|
| Name in the sidebar and heading | the board's name, or the one the user gave it |
| Line under the heading | Gigabyte X570 AORUS MASTER · motherboard |
| Zones | Fans and strips (D_LED1, D_LED2) / I/O cover / PCIe lights / Fans and strips (LED_C1, LED_C2) |
| A zone that was never set | Not set by Commander |
| After a save | Saved to the X570 AORUS MASTER. |
| RGB Fusion running | RGB Fusion is running and controls the X570 AORUS MASTER. |
| | Close RGB Fusion to use the X570 AORUS MASTER here. |
| RGB Fusion running without a window | the texts in `docs/UI-TEXT.md`, "A device page" |

## Testing

- Unit: the `CC 2x` packet from a zone setting against the bytes of
  captures 64 and 65 (`FF2100` as `00 21 ff`, blue as `ff 00 00`, brightness
  `5a`); the order of a send; the refusal while RGB Fusion is in use; that an
  "unset" zone is not written; that nothing outside the allowed list can be
  built; the file read and write.
- On the board: the measurements above, then the page, Save, restart,
  RGB Fusion started and closed.

## Decisions (2026-12-02)

- Approach A: the controller's built-in effects, sent once.
- Names: the product's type name ("X570 AORUS MASTER"), and the user can
  rename any device (part of the module design).
- Commander sends the saved lighting when it is saved and at every start of
  Commander, so it is back after a power loss even if the chip forgets it.
- When RGB Fusion closes, Commander puts its own lighting back.

## Decisions (2026-12-24)

- Nothing is sent until Save, and "Not set by Commander" stays per zone.
- The saved lighting is sent again at every start, when the controller comes
  back, after resume and when RGB Fusion has closed.
- RGB Fusion is in use only while its window is open, minimized included, and
  while its two logon programs run (see "When RGB Fusion runs").
- Nothing is ever saved on the board: no `CC 5E` and no calibration.
- The product's name comes from the board itself, as Windows gives it, and the
  user can rename the device like any other.
- The zones stand in one table per board, so a next board with the same
  controller is one more entry, after its zones were measured on that board.
  On a board that isn't in the table Commander shows nothing and sends nothing.
- Breathing and Color cycle have five speeds, 3 as the default. One color,
  Breathing and Color cycle have a brightness from 1 to 100 %.
- The brightness goes to the controller by its own brightness byte for every
  effect, never by a darker color: for Breathing the two didn't look the same,
  and Color cycle has no color to darken.

## Decisions (2026-12-26)

- Commander sends the full reset itself before a moving effect, at most once after
  each start, resume, and return of the controller. Before, it sent no reset at
  all.
- Only the reset that was measured is sent, whole and in order.
- A zone that was never set in Commander goes dark with it, and isn't given a look.

## As built

- `internal/gigabyte`: the packets and the allowlist, the table of boards
  (`models.go`), and the loop (`Owner`), the only owner of the controller. One
  goroutine does every send and keeps one mark, whether the saved settings
  still have to go out, so a save, a resume and a start together are one send.
  A send that fails is tried again after 2, 5, 10 and 30 s and then every
  minute; a save, a device change and a resume try again at once.
- A send looks for RGB Fusion before the controller is opened, before the first
  zone and after the last one. Seen in the last look, the send counts as not
  done and is made again once RGB Fusion has closed.
- `Owner.resetOwed` remembers that the reset is still owed. `Board.ShowAfterReset`
  sends it and the zones, and `checkNext` in `allow.go` takes its nine packets only
  in order. The log has a line for each reset.
- Once the module is stopped, no packet goes out anymore, also not the rest of
  a send in progress on a controller that answers late. The one exception is a send
  that has begun a reset.
- `Status` tells three things apart: the controller is in Windows' list, it is
  in use, and RGB Fusion has it. So the device has its place in the sidebar at
  first use, also while RGB Fusion runs.
- `Adjusts` says per effect whether brightness and speed reach the controller.
  The window gets it with the state (`adjusts`) and shows a slider only where
  it does something: brightness for One color, Breathing and Color cycle, speed
  for Breathing and Color cycle. The five timings of an effect are in
  `packet.go` (`timingsOf`), and `allow.go` takes those and no others.
- `internal/modules/gigabyte`: the device module, id `motherboard` for any
  board. `module.For` leaves it out of the registry on a board that isn't in
  the table (`internal/pcinfo` reads the board's name), so Settings has no
  switch for it there. `module.System` brings a module Windows' device changes
  and resume notices.
- `internal/control/motherboard.go`: `motherboard` in the state, and the call
  `saveMotherboard`. It takes only the settings of a zone that change; the others
  stay as the file has them. Its answer is `refused: "held"` while RGB Fusion is
  in use; once the settings are written it is `ok` with `sent`, `connected` and
  `held`.
- `internal/winsvc`: RGB Fusion is the one entry of the table that is a program
  (`Program`) and not a service. `program.go` has the five steps of the switch
  behind two small interfaces, so the tests run them with fakes; `program_windows.go`
  has the calls to Windows. One test ends a program it started itself, with a
  registry key of its own under HKCU.
- `web/service.js`: the words that differ are fields of the motherboard's entry
  (`running`, `switchOff`, `about`, `refusedOff`, `starts`). The page reads the
  state when it is opened and when RGB Fusion's window has closed. The state
  `starts` is a program that ended but still starts with Windows after a switch
  off (`stillStarts` in `internal/control/service.go`).
- `web/motherboard.js` gets the parts and their names from the state.
  `web/boardmodel.js` holds the ATX coordinates and connector routes for
  the X570 AORUS MASTER. The product from the module and all the zone
  IDs must match. A different layout or too little room for a drawing
  gives the cards in the order sent by Commander. `web/boardpic.js` draws
  the board with the stage from `web/mousepic.js`. The two cards below
  share the width. Effect takes it all when there are no settings for
  the selected part. Save sends only the changes.
