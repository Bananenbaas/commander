# Motherboard lighting (Gigabyte RGB Fusion 2) in Commander

Status: approach approved by the owner on 2026-12-02. Texts stay proposed
until the measurements give the zone names. Not built; nothing sent to the
controller. Protocol notes: `docs/RGBFUSION.md`. Written as one module of
the device library.

## Intent

The owner's Gigabyte X570 AORUS MASTER has an RGB Fusion 2 USB controller
(ITE IT8297, USB `048d:8297`). It lights the board itself and what hangs on
its headers, among them the RGB of his case fans. Today only Gigabyte's RGB
Fusion can set that lighting, and he uses it reluctantly. He wants to set
the board's lighting in Commander, next to the KB7, the G703 and the
DisplayPad, and close Fusion for good.

## Goals

- The board shows as a device in the window, with one tab: Lighting.
- Per zone, as RGB Fusion shows them on this board: LED_C1, LED_C2, the two
  digital LED headers and the board's own strips (exact names and count from
  the owner's Fusion screen, see questions):
  - Off.
  - Static colour (in Commander's words: One colour).
  - Brightness.
  - "Not set by Commander": the zone is not written and keeps what it has.
- Effects: static first. Then, only for effects the controller has built in
  (OpenRGB's effect ids for `CC 20`..`CC 27`), and each one measured before
  it is offered: pulse (Breathing), flash, colour cycle. Built-in effects
  run in the controller, so they need no program running.
- The streamed effects of the digital headers (per-LED colours, `CC 58` and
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
  been measured on its own, and only after the owner's explicit start.
- Lighting per game profile. The settings are one set for the board; a link
  to the game profiles can follow the way the DisplayPad does it.
- Other Gigabyte boards, other RGB Fusion controllers (`048d:5702`, `8950`
  and the like). Only the owner's controller is measured.
- Lighting on the RAM, the graphics card or other parts that Fusion also
  drives through their own controllers.
- Linux: pages and logic build there; device access Windows first.

## Anti-goals

- No board layout from OpenRGB: `GigabyteFusion2USB_Devices.cpp` is
  GPL-2.0-only and is not read for this work. Which register is which zone
  comes from the owner's captures only.
- No command that is not listed as confirmed or observed in
  `docs/RGBFUSION.md`. No reset commands of other chips.
- No fight with RGB Fusion: while it runs, Commander sends nothing.
- No claim on the page about what the board shows unless it was seen: the
  controller cannot be read back for effects.
- No write to the controller at Commander's start unless the player saved
  lighting for it in Commander.

## What is known

| Item | Source |
|---|---|
| USB `048d:8297`, answers `IT8297BX-GBX` to `CC 60` (GET, from byte 12) | measured, captures 64 and 65 |
| Feature report `CC`, 64 bytes, vendor collection | measured |
| `CC 20`..`CC 27`: one zone each; byte 2 zone bit, byte 11 effect (`01` static), byte 12 brightness (`5a` seen), bytes 14..16 blue, green, red | measured for static; layout as OpenRGB's `PktEffect` |
| Fusion clears `CC 20`..`CC 27` to zero, then writes, then `CC 28 ff` | observed |
| `CC 28 ff` applies | measured; OpenRGB: fast apply |
| Static colours stay after Fusion closes; Fusion sends nothing on close | seen by the owner (65) |
| `CC 32 nn` built-in effect of a digital header on or off | observed; meaning from OpenRGB |
| `CC 34` LEDs per digital header | observed at Fusion's start; meaning from OpenRGB |
| `CC 58`, `CC 59` per-LED colours, 19 LEDs a report; about 7700 during a rainbow | observed; meaning from OpenRGB |
| Effect ids other than `01`, their speed and timing fields | OpenRGB only (GPL-2.0-or-later controller source); to be copied into `docs/RGBFUSION.md` as "taken from OpenRGB" before use |
| `CC 5E` save to flash | OpenRGB only, not seen |

Still to measure:

1. Which `CC 2x` register is which zone of Fusion (LED_C1, LED_C2, the
   digital headers, each board strip).
2. What Fusion sends for Off: effect `00`, or static black.
3. The range of the brightness byte (`5a` seen at Fusion's default).
4. Whether a digital header takes a static colour through `CC 2x`, or needs
   `CC 32` or a stream.
5. Whether writing one zone and `CC 28 ff` leaves the other zones as they
   are.
6. Whether colours survive a restart, a full power off, sleep.
7. The built-in effects: whether the controller runs pulse, flash and colour
   cycle by itself, and on which zones.
8. The process names of RGB Fusion on the owner's computer.

### Measurements with the owner

One step per message. Steps marked "write" are done only after the owner's
"start", with RGB Fusion closed. The controller has no read for effects, so
nothing is read back: the owner's eyes are the check, and every step has a
positive control (a zone that must change) in the same step.

1. Capture only, no write by Commander: in Fusion, set one zone at a time
   to a distinct static colour (LED_C1 red, LED_C2 green, and so on), one
   capture per zone. Gives the register per zone (1). Then Off on one zone
   (2), and the brightness slider at its lowest and highest (3).
2. Write: Commander's test tool sends one static colour to LED_C1 and
   `CC 28 ff`. The owner reports what LED_C1 and every other zone show (5).
3. Write: the same for one digital header with a static colour (4).
4. Write: Off on LED_C1 as Fusion sent it.
5. Write: one brightness value below Fusion's default on LED_C1.
6. No write: the owner restarts the computer and reports the colours before
   Windows starts and after; then once from full power off (6). Commander's
   start-up send is off for this step.
7. Write, one per message: each built-in effect on LED_C1 (7).
8. Only if step 6 shows the colours are lost, and only after a separate
   decision: `CC 5E` once, then step 6 again.

## The page

A page per device as the others, in the sidebar under its model name. One
tab: Lighting. No Defaults tab: the controller cannot be read, so Commander
cannot save the board's settings from before it used it. The Lighting tab
says so in one line.

The Lighting tab lists the zones in Fusion's order, each a row with: the
zone's name as Fusion shows it, the effect (Not set by Commander, Off, One
colour, and later Breathing, Flash, Colour cycle), the colour, the
brightness slider in % and, for the moving effects, Speed. Save and Discard
as on the KB7's Lighting tab. A small preview swatch per zone shows the
saved colour; the page does not draw the board.

Zones the board has but the owner's Fusion screen does not show are not
listed. Digital headers show the same choices as the others until the
streamed effects come.

## Storage

In the configuration folder, `rgbfusion/settings.toml`, written only by
`internal/store`, atomic and with a backup as the other files:

```toml
[[zone]]
name = "LED_C1"        # as Fusion shows it; the key in the file
effect = "static"      # "unset", "off", "static"; later "pulse", "flash", "cycle"
colour = "#FF2100"
brightness = 90        # percent
```

The register per zone is in the code, from measurement 1, not in the file.
Whether the module is on is in the Settings of the module design.

## What Commander sends, and when

- At start, when the module is on, the controller is connected, RGB Fusion
  does not run and `rgbfusion/settings.toml` holds at least one zone that is
  not "unset": `CC 60` (who are you), then per set zone its `CC 2x`, then
  `CC 28 ff`. Nothing else. The controller is opened for this and closed.
- On Save: the same, for all set zones.
- When the controller arrives again (USB), and after resume from sleep if
  measurement 6 shows the colours are lost then.
- When RGB Fusion closes: the same, if the owner wants Commander to take the
  lighting back then (question 4).
- Zones set to "Not set by Commander" are not written. Whether they are
  cleared by Commander's `CC 28 ff` is measurement 5; if they are, Fusion's
  pattern (clear all, write all) is followed and "Not set by Commander" is
  dropped.
- Never `CC 5E`, `CC 33`, `CC 34`, `CC 58`, `CC 59` in this step.

## When RGB Fusion runs

Commander checks for its processes as it does for Swarm II, G HUB and Base
Camp (`internal/procs`). While any runs: nothing is sent, the page shows the
notice and the controls are disabled, Save is refused. The names are found
with the owner in Task Manager while Fusion runs and after it closes (some
of Gigabyte's services may stay). `docs/VENDOR-SOFTWARE.md` gets a section.

## Approaches

| Approach | For | Against |
|---|---|---|
| **A. Built-in effects, sent once** (`CC 2x` + `CC 28 ff`) | Few writes; works with Commander closed (measured for static); small code | Only what the controller runs by itself |
| B. Commander's lighting engine streams to the board (`CC 58`/`CC 59`, repeated `CC 2x`) | Any effect, in step with the KB7's layers and states | Commander must run; thousands of reports; another loop; nothing stays when it stops |
| C. OpenRGB as a helper (its SDK server) | Many boards at once | Another program to run; its board tables are GPL-2.0-only |
| D. Save to flash (`CC 5E`) after each save | Lighting from power on, without software | Not seen, not measured, flash wear unknown |

**Recommendation: A now**, static and Off first, the built-in effects one by
one as measured. **B later** for the digital headers only, as part of the
lighting engine, once A works. D only if measurement 6 shows the colours are
lost and the owner decides. C not.

## Texts (proposed)

Following `docs/UI-TEXT.md`. "X570 AORUS MASTER" is the model name; the
kind word is "motherboard". All proposed, none decided.

| Place | Text |
|---|---|
| Settings, module name | Gigabyte motherboard lighting |
| Settings, module line | Lighting of the X570 AORUS MASTER and of what is connected to its LED headers. Fan speed is not part of it. |
| Sidebar name and heading | X570 AORUS MASTER |
| Sidebar sub line | connected / not connected |
| Line under the heading | Gigabyte X570 AORUS MASTER · motherboard lighting |
| Tab | Lighting |
| Zone names | as RGB Fusion shows them: LED_C1, LED_C2, the digital LED headers, the board's strips |
| Effect choices | Not set by Commander / Off / One colour / Breathing / Flash / Colour cycle |
| Labels | Effect, Colour, Brightness, Speed |
| Brightness value | 90 % |
| Not set by Commander, hint | Commander does not change this part. |
| Line on the tab | Commander cannot read the lighting from the motherboard. This page shows what you saved here. |
| Before the first save | Commander has not set this lighting yet. The motherboard shows what it last got. |
| Buttons | Save, Discard |
| Status while saving | Saving to the X570 AORUS MASTER |
| After a save | Saved to the X570 AORUS MASTER. It keeps the lighting while the computer has power. |
| After a save, once measurement 6 shows it | Saved to the X570 AORUS MASTER. It keeps the lighting after a restart. |
| RGB Fusion running | RGB Fusion is running and controls the lighting of the X570 AORUS MASTER. Close RGB Fusion to change it here. |
| Not connected | X570 AORUS MASTER not connected. |
| Save failed | Could not save. The X570 AORUS MASTER did not answer. The lighting may be partly changed. |
| Unknown answer to `CC 60` | Could not use this motherboard. Its lighting controller is not the one Commander knows. |
| Module switched off | Commander no longer changes the lighting of the X570 AORUS MASTER. It keeps the colours it has. |
| Later, streamed effect hint | This effect needs Commander to run. |

"RGB" appears only inside the product name "RGB Fusion"; the page says
lighting, effect, colour, brightness as the KB7's pages do.

## Testing

- Unit: the `CC 2x` packet from a zone setting against the bytes of
  captures 64 and 65 (`FF2100` as `00 21 ff`, blue as `ff 00 00`, brightness
  `5a`); the order of a send; the refusal while RGB Fusion runs; that an
  "unset" zone is not written; that nothing outside the allowed list can be
  built; the file read and write.
- On the board: the measurements above, then the page, Save, restart,
  RGB Fusion started and closed.

## Questions for the owner

1. The exact zone names and count in your Fusion screen, and their order.
2. The name in the sidebar: "X570 AORUS MASTER", or shorter?
3. Which Gigabyte program you have: RGB Fusion 2.0 or Gigabyte Control
   Center, and its process names (Task Manager, with it running and after
   closing it).
4. When RGB Fusion closes: should Commander put your saved lighting back,
   or leave what Fusion set?
5. Should Commander send the lighting at every start, or only on Save
   (static colours stay while powered)?
6. Is "Not set by Commander" per zone wanted, or does Commander always set
   every zone?

## Decisions (owner, 2026-12-02)

- Approach A: the controller's built-in effects, sent once.
- Names: the product's type name ("X570 AORUS MASTER"), and the player can
  rename any device (part of the module design).
- Commander sends the saved lighting when it is saved and at every start of
  Commander, so it is back after a power loss even if the chip forgets it.
- When RGB Fusion closes, Commander puts its own lighting back.
