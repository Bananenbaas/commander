# Gigabyte RGB Fusion 2 USB controller: notes

What is known about the RGB controller on our Gigabyte X570 AORUS
MASTER: USB `048d:8297`, an ITE IT8297 (it answers `IT8297BX-GBX...`). It
drives the board's own lighting and its RGB and addressable RGB headers.
Fan speed is not part of it and is out of scope.

## Where it comes from

- **Captures of our controller** with Gigabyte's RGB Fusion software,
  2026-12-02, only the controller's USB address captured (USBPcap `--devices`):
  `64-fusion-rgb-1` (Fusion starting, then all zones set to a static
  `FF2100`) and `65-fusion-rgb-blue-close-1` (some zones set to static blue,
  then Fusion closed).
- **OpenRGB** (gitlab.com/CalcProgrammer1/OpenRGB), the controller source
  `Controllers/GigabyteRGBFusion2USBController/GigabyteRGBFusion2USBController.cpp`
  and `.h`, `SPDX-License-Identifier: GPL-2.0-or-later`: command meanings
  and the packet layout. The board layout tables in
  `GigabyteFusion2USB_Devices.cpp` are GPL-2.0-only and are not used.
- **The board itself**, 2026-12-24: a test program of our own sent the
  packets below to our controller, one step at a time with RGB Fusion closed,
  and we wrote down what lit up. Later that day a second run did the same for
  the speeds and the brightness, on the digital headers. Marked "measured
  2026-12-24".

Status tags as in `PROTOCOL.md`.

## Reports

Everything is feature report `CC`, 64 bytes (report id included), on the
controller's vendor collection.

| First bytes | Meaning | Status |
|---|---|---|
| `CC 60` then GET | information; the answer holds `IT8297BX-GBX` from byte 12. Its first byte is `00` on our controller, not `CC`; both are taken | **confirmed** (64, 65; measured 2026-12-24) |
| `CC 20`..`CC 27` | effect of one zone: byte 2 the zone bit, byte 11 the effect (`01` static), byte 12 the brightness (`5a` is 100 percent, see "Brightness"), bytes 14..16 the color as blue, green, red | **confirmed** (64, 65: `FF2100` sent as `00 21 ff`, blue as `ff 00 00`); layout as OpenRGB's `PktEffect` |
| `CC 20`..`CC 27` all zero, then `CC 28 ff` | the full reset: every register cleared, before new effects are written. See "The reset" | **confirmed** (64, 2026-12-02; measured 2026-12-26) |
| `CC 28 ff` | apply | **confirmed**; OpenRGB: fast apply |
| `CC 28 nn` | apply only the zones whose bits are in `nn`; the other zones keep what they show | **confirmed** (measured 2026-12-24) |
| `CC 32 nn` | OpenRGB: the built-in effect of a digital header on or off | observed; `CC 32 00` sent once before the first effect of a digital header, and 50 ms waited, works (measured 2026-12-24) |
| `CC 34` | OpenRGB: the number of LEDs per digital header | observed (at Fusion's start) |
| `CC 58`, `CC 59` | per-LED colors of digital header 1 and 2, 19 LEDs per report (OpenRGB) | observed: about 7700 in 64 while Fusion played its rainbow |
| `CC 5E` | OpenRGB: save the lighting to the controller's flash | **not seen** in either capture; not sent |

## The zones of the X570 AORUS MASTER

Measured 2026-12-24, each zone red, green, blue and off:

| Register | Zone bit | What it lights |
|---|---|---|
| `CC 25` | `20` | the digital headers D_LED1 and D_LED2: all our fans, a strip and the ring of the pump |
| `CC 26` | `40` | the I/O cover |
| `CC 23` | `08` | the light on the audio cover, beside the PCIe slots; the slots themselves have no light. Commander calls it "PCIe lights" |
| `CC 24` | `10` | the headers LED_C1 and LED_C2; nothing is connected to them here, so nothing was seen |

The two digital headers share one register, and so do the two others: they
can't show different colors this way. Another board may use other registers.

## The effects

Measured 2026-12-24 on all four zones at once, at speed 3 and with byte 12 at
`5a`. Bytes 22 and up hold the timing in ms, two bytes a value, low byte first.

| Effect | Byte 11 | Color | Timing |
|---|---|---|---|
| One color | `01` | bytes 14 to 16 | zeros |
| Off | `01` | black | zeros |
| Breathing | `02` | bytes 14 to 16 | rise, fall and a hold of 200 |
| Color cycle | `04` | zeros; the controller makes the colors | rise, fall, no hold, 7 colors in byte 30 |

The controller runs Breathing and Color cycle by itself, with no program
running.

### The reset

Measured 2026-12-26 on the digital headers, after a full power off and with RGB
Fusion never started since. The answer to `CC 60` was byte for byte the one of
2026-12-24.

| Sent, in this order | What the lights did |
|---|---|
| One color on `CC 25` | the color showed |
| `CC 32 00`, Color cycle on `CC 25`, `CC 28 20` | they stayed in the controller's own orange; Breathing did the same |
| `CC 20` to `CC 27` with only zeros, `CC 28 ff`, then the three packets of the row above | they changed color |
| A save in Commander: all set zones, without the reset | they kept changing color |

So the moving effects need the full reset, once after the power was off. RGB
Fusion sends the same nine packets when it starts (64). That is why the same
effects worked without a reset of our own on 2026-12-24: RGB Fusion had run.

- `CC 34` was never sent and isn't needed.
- No pause is needed after the reset: `CC 32 00` followed `CC 28 ff` after 3 ms.
- The reset turns every zone dark until a new effect is applied to it.
- Not known: which register holds the orange. One color `FF2100` on `CC 20`,
  `CC 21`, and `CC 22` with `CC 28 07` didn't bring it back. Only the full reset is
  proven, so a shorter one is never sent.
- Not seen: Breathing after the reset, the other zones after a power off,
  whether sleep brings the orange back, and whether `SelLed.exe` and
  `SelLedV2.exe` send the reset too.

### Speed

Five steps for each moving effect, inside the ranges of OpenRGB's source.
Measured 2026-12-24 on the digital headers: each step was faster than the one
before.

| Speed | Breathing: rise and fall | Color cycle: rise / fall |
|---|---|---|
| 1, the slowest | 1600 | 2400 / 2200 |
| 2 | 1200 | 1100 / 900 |
| 3, the default | 800 | 700 / 500 |
| 4 | 600 | 500 / 300 |
| 5, the fastest | 400 | 300 / 100 |

### Brightness

Byte 12 is the brightness for all three effects, and the color stays as it was
chosen. Percent goes to the byte in a straight line, rounded: 100 is `5a`, 1 is
`01`, and `00` is never sent. Off is black with byte 12 at `5a`.

| Effect | Status |
|---|---|
| Color cycle | measured 2026-12-24 with `5a`, `2d`, `12` and `05` (100, 50, 20 and 5 percent): each dimmer than the one before, and at 5 percent the lights still show |
| Breathing | sent with `2d` (50 percent) on 2026-12-24. It didn't look the same as a color half as bright with byte 12 at `5a`, so Commander uses the byte for every effect, and none is dimmed by a darker color |
| One color | not seen yet with any other value than `5a`. It uses the same byte; to be looked at in a test build |

Different effects on different zones under one `CC 28` work: One color on the
digital headers, Breathing on the I/O cover and Color cycle on the PCIe lights,
seen on 2026-12-24. The speeds and the brightness on the I/O
cover, the PCIe lights and the headers LED_C1 and LED_C2 weren't looked at.

## What we saw

- After a full power off the controller has forgotten the colors and shows an
  orange of its own until something sends new ones (2026-12-24). Nothing we
  send is saved on the board.
- With Fusion closed, the controller keeps the colors last applied (65:
  Fusion sends nothing when it closes, and the zones set to blue stayed
  blue). Static colors therefore need no program running; the moving
  effects of the digital headers are streamed by the software.
- RGB Fusion 3.24 runs as one program, `RGBFusion.exe`, with administrator
  rights and without a Windows service (2026-12-24). When its window is closed
  the same process stays, without a visible window and without an icon in the
  system tray. It keeps the lighting controller open but shared: another
  program can still open it for reading and writing.
- RGB Fusion starts with Windows through one registry value (seen on our
  computer, 2026-12-24): `SelLed` under
  `HKLM\Software\WOW6432Node\Microsoft\Windows\CurrentVersion\RunOnce`, the text
  `C:\Program Files (x86)\GIGABYTE\RGBFusion\RunLed.exe`. Windows removes a
  RunOnce value when it runs it, so RGB Fusion has to write it again.
- Not yet seen: whether the colors survive sleep, whether RGB Fusion still
  sends anything while it runs without a window, and whether it is ever
  without one for a few seconds while it starts.

## What Commander sends

`allowed` in `screen/internal/gigabyte/allow.go` checks every packet byte for
byte before it is sent. It is a closed table:

- `CC 60` and `CC 32 00`;
- an effect above on one of the four zones above, with its register and zone
  bit together, byte 12 from `01` to `5a`, one of the effect's five timings as a
  whole, and any color for One color and Breathing;
- `CC 28` with only the bits of those zones;
- the full reset: `CC 20` to `CC 27` with only zeros, in that order, and `CC 28 ff`
  directly after those eight. Any other packet in between, or one that fails,
  ends it, and `CC 28 ff` is then refused.

Nothing else passes: no rise of one speed with the fall of another, no color in
a Color cycle, no brightness `00` or above `5a`. The table of boards
(`models.go`) never widens that list.

Commander sends only while RGB Fusion isn't in use. It is in use while:

- `RGBFusion.exe` has a visible top-level window. A minimized window counts, a
  hidden one doesn't.
- `SelLed.exe` or `SelLedV2.exe` runs, with or without a window. They apply RGB
  Fusion's lighting at logon and end, so Commander's colors have to come after
  theirs.

When the windows can't be listed, or `RGBFusion.exe` runs in another session,
where its windows can't be seen, it is in use as long as it runs. The names are
in `procs.RGBFusion`. `RunLed.exe` only starts these programs, and
`GvLedServices.exe` didn't run on our computer after the window was closed, so
neither is in the list.

While `RGBFusion.exe` runs without a window, the user can switch it off on the
motherboard's page: see "Switching RGB Fusion off" in
[`design/rgb-fusion.md`](design/rgb-fusion.md).

## Do not send

Anything outside "What Commander sends", in particular `CC 5E` (flash),
`CC 33` (calibration, which OpenRGB writes to flash), `CC 34`, an effect of
only zeros or `CC 28 ff` outside the full reset, and the reset commands OpenRGB names for other chips.
