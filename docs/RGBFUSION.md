# Gigabyte RGB Fusion 2 USB controller: notes

What is known about the RGB controller on the owner's Gigabyte X570 AORUS
MASTER: USB `048d:8297`, an ITE IT8297 (it answers `IT8297BX-GBX...`). It
drives the board's own lighting and its RGB and addressable RGB headers.
Fan speed is not part of it and is out of scope.

## Where it comes from

- **Captures of the owner's controller** with Gigabyte's RGB Fusion software,
  2026-12-02, only the controller's USB address captured (USBPcap `--devices`):
  `64-fusion-rgb-1` (Fusion starting, then all zones set to a static
  `FF2100`) and `65-fusion-rgb-blue-close-1` (some zones set to static blue,
  then Fusion closed).
- **OpenRGB** (gitlab.com/CalcProgrammer1/OpenRGB), the controller source
  `Controllers/GigabyteRGBFusion2USBController/GigabyteRGBFusion2USBController.cpp`
  and `.h`, `SPDX-License-Identifier: GPL-2.0-or-later`: command meanings
  and the packet layout. The board layout tables in
  `GigabyteFusion2USB_Devices.cpp` are GPL-2.0-only and are not used.

Status tags as in `PROTOCOL.md`.

## Reports

Everything is feature report `CC`, 64 bytes (report id included), on the
controller's vendor collection.

| First bytes | Meaning | Status |
|---|---|---|
| `CC 60` then GET | information; the answer holds `IT8297BX-GBX` from byte 12 | **confirmed** (64, 65) |
| `CC 20`..`CC 27` | effect of one zone: byte 2 the zone bit, byte 11 the effect (`01` static), byte 12 the brightness (`5a` here), bytes 14..16 the colour as blue, green, red | **confirmed** (64, 65: `FF2100` sent as `00 21 ff`, blue as `ff 00 00`); layout as OpenRGB's `PktEffect` |
| `CC 20`..`CC 27` all zero, then `CC 28 ff` | the zones cleared before new effects are written | observed |
| `CC 28 ff` | apply | **confirmed**; OpenRGB: fast apply |
| `CC 32 nn` | OpenRGB: the built-in effect of a digital header on or off | observed |
| `CC 34` | OpenRGB: the number of LEDs per digital header | observed (at Fusion's start) |
| `CC 58`, `CC 59` | per-LED colours of digital header 1 and 2, 19 LEDs per report (OpenRGB) | observed: about 7700 in 64 while Fusion played its rainbow |
| `CC 5E` | OpenRGB: save the lighting to the controller's flash | **not seen** in either capture; not sent |

## What the owner saw

- With Fusion closed, the controller keeps the colours last applied (65:
  Fusion sends nothing when it closes, and the zones set to blue stayed
  blue). Static colours therefore need no program running; the moving
  effects of the digital headers are streamed by the software.
- Whether the colours survive a restart or power off: not yet seen.

## Do not send

Anything not listed above as confirmed or observed, in particular `CC 5E`
(flash), `CC 33` (calibration, which OpenRGB writes to flash), and the
reset commands OpenRGB names for other chips.
