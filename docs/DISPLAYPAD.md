# Mountain DisplayPad: protocol notes

What Commander knows about the Mountain DisplayPad, USB `3282:0009`: twelve
keys, each with its own 102 x 102 pixel screen.

## Where it comes from

- **JeLuF/mountain-displaypad** (npm `mountain-displaypad`, MIT licence,
  github.com/JeLuF/mountain-displaypad): the start command, the key report,
  the image announce, the image upload and its acknowledgements.
- **Captures of the owner's DisplayPad**, firmware v. 8: `60-basecamp-displaypad-start-1`
  (Mountain's Base Camp starting, the owner pressing the
  keys in order, the brightness slider moved) and
  `62-commander-displaypad-proof-2` (a proof program of this project: start,
  one key image, key reports). Only the DisplayPad's own USB address was
  captured (USBPcap `--devices`), so nothing of the keyboard is in them.
- Not used: projects that say they come from analysing Base Camp itself,
  and the forks built on them; Mountain's own SDK demo. See the clean-room
  rule in `DEVELOPMENT.md`.

Status tags as in `PROTOCOL.md`: **confirmed** when seen in a capture of
this project and in its effect on the device, observed, hypothesis.

## Interfaces

From Windows (the device test, 2026-12-02):

| Interface | Collection | Reports | Use |
|---|---|---|---|
| 0 | keyboard, consumer, system, mouse | standard | not used by Commander |
| 3 | vendor page `ff00` usage 1 | input, output and feature, 64 bytes plus report id 0 | commands and key reports (endpoints `04` out, `83` in) |
| 1 | vendor page `ff01` usage 2 | output only, 1024 bytes plus report id 0 | image data (endpoint `02`) |

The bytes below are as on the wire, without the report id.

## Start

| Out (interface 3) | In | Status |
|---|---|---|
| `11 80 00 00 01`, rest zero | the same five bytes | **confirmed** (60, 62) |
| `11 00 00 00 00`, rest zero | `11 00 00 00 08 00 00 00 06 00 01` | observed (60); byte 4 `08` may be the firmware version (Base Camp shows "v. 8"), the rest unknown; Commander does not send it |

## Keys

An input report on interface 3 that starts with `01`. Pressed keys are bits,
key 1 at the top left, keys 1 to 6 the top row, 7 to 12 the bottom row:

| Keys | Byte | Bits |
|---|---|---|
| 1 to 7 | 42 | `02`, `04`, `08`, `10`, `20`, `40`, `80` |
| 8 to 12 | 47 | `01`, `02`, `04`, `08`, `10` |

A report comes on every press and every release, with all keys that are down.
**Confirmed**: the owner pressed the twelve keys in order (60) and a few at
random (62), each read back as the key he pressed.

## A key image

1. Interface 3: `21 00 00 00 <key> 3d 00 00 65 65`, rest zero; `<key>` is 0
   to 11. The DisplayPad answers with the same bytes.
2. Interface 1: 31 reports of 1024 bytes, together 31744 bytes: 306 zero
   bytes, then 102 x 102 pixels, three bytes each in the order blue, green,
   red, row by row from the top, then zeros.
3. Interface 3 answers `21 00 ff ff ...` when the image is taken.

**Confirmed**: the images Base Camp sent (60) decode to what the owner's
keys showed; a plain red image sent by the proof program (62) showed on key
1. From the announce to the last answer took 15 ms (both captures). One key
at a time: the next announce only after the answer.

Base Camp sends images all the time for keys with moving content (a clock,
CPU and memory use): about once a second per such key (60). The DisplayPad
keeps no image of its own: Base Camp sends them all again when it starts.

Not interpreted: `3d` (61, the number of 512-byte blocks the source gives
as the reason) and `65 65` (101, 101: the last pixel's column and row, as a
hypothesis).

## The whole panel

1. Interface 3: `21 00 00 01 65 04 00 00 00 00 1f 03 ef`, rest zero. The
   DisplayPad answers with the same bytes. `1f 03` and `ef` read as 799 and
   239, the last column and row (hypothesis).
2. Interface 1: 563 reports of 1024 bytes, together 576512 bytes: 800 x 240
   pixels from the first byte, blue, green, red, row by row from the top,
   then zeros.
3. Interface 3 answers `21 00 ff ff ...`; the whole took about 0.2 s.

**Confirmed** (63, `63-basecamp-displaypad-lock-1`): the owner locked the PC
twice; each time Base Camp sent the start command, a black panel and then
the panel with the owner's lock picture, which decodes to the picture he
saw on the pad. On unlocking it sent the panel black twice, then the key
images again. When Base Camp starts it sends the panel black twice (60).

## Who does what on a lock

The pad does not know that the PC is locked: Base Camp sends the picture
when Windows locks and the key images when it unlocks (63).

## Brightness

Interface 3: `12 03 00 00 <percent>`, 0 to 100; the DisplayPad answers with
the same bytes. **Observed** (60): the owner moved the slider to the left,
the middle and the right; Base Camp sent 0, 25, 50, 75 and 100. Its effect
on the screens was not looked at with a known value.

## Other software

Base Camp (`Base Camp`, `BaseCamp.UI`, `Makalu Monitor`,
`MountainDisplayPadWorker`, and the Windows service `BaseCampService`) uses
the same interfaces and sends images about once a second; while any of it
runs, Commander does not use the DisplayPad.

## Do not send

Anything not listed above. In particular nothing that the sources name for
memory sectors or firmware.
