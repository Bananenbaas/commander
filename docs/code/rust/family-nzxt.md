# family-nzxt

The RGB Controller and the RGB & Fan Controller of NZXT. What every brand shares is in
[`family.md`](family.md).

## Fans come first

The RGB & Fan Controller drives fans too, and a wrong packet could stop one. So no packet for a fan
exists in this code, and none can pass:

- There is no list of bad packets. Only the known packets for lights pass, at two places that share
  no number: the list in `crates/hid/src/makers/nzxt.rs` (the kind, the length and the first bytes)
  and the gate (every byte).
- Windows offers the same numbers as feature reports too, also `60` and `62`, which are for the
  fans. So the kind counts, and only output reports pass.
- The reports about fans (`67`) that come in by themselves are thrown away. Nothing in them is used.
- `gate_tests.rs` tries every pair of first bytes, with the rest of each known packet behind it, and
  each known packet with every byte changed to every other value. Only a color, the half (`10` or
  `11`) and the channel may change, so what passes is always a packet for lights.

## Packets

Each is an output report of 64 bytes. What isn't here is zero.

| Packet | Bytes |
|---|---|
| Firmware | `10 01` |
| What is connected | `20 03` |
| LEDs 1 to 20 | `22 10 mm 00`, then green, red and blue for each LED |
| LEDs 21 to 40 | `22 11 mm 00`, then the same |
| Show | `22 a0 mm 00 01 00 00 28 00 00 80 00 32 00 00 01` |

- `mm` has one bit, for one channel. The gate refuses none, two, and a channel that the controller
  doesn't have.
- A channel is a row and its 40 LEDs are the columns. The gate names every LED of a packet, also a
  dark one. So a packet for a channel without a zone in the model is refused, also when it only
  turns that channel off.
- The Go code has a second form of the packet that shows a color. It was never needed, so it isn't
  here.
- `PACE` waits 130 ms after each packet. The device test waited 125 to 133 ms on one controller
  and 75 to 84 ms on the other. Nobody tried a shorter wait. Three channels take 1.2 s.
- A color is darker in itself, as for Razer. Nobody has seen a value between `00` and `ff` yet.

## Answers

- An answer comes in as an input report, and others can come before it. So a report with another
  start is no answer yet, and the session reads on. It waits up to 1 s for the first report. From
  there it reads on for 1.5 s, and then once more. Each read can take 1 s.
- The slowest answer ever seen took 691 ms, with two other reports before it. A packet with the
  longest wait for its answer takes 5.5 s. No single transfer of that takes more than 1 s, so the
  controller doesn't count as hanging.
- A controller that only talks about its fans in that time is silent, and it is tried again. It
  isn't refused, as nobody plugs in a controller inside a PC again.
- Bytes 2 to 13 of every answer are the number of the chip. They are zero in what `Tell` hears, and
  `xx` in a report of the tester.
- The firmware is in bytes 17 to 19. Byte 14 of the other answer is the number of channels, and
  from byte 15 each channel has six codes.
- Another length, or another number of channels than the model has, ends the session. The Go code
  then tried every channel. A program that runs every day doesn't.

## What is connected

- It is asked at each opening, right after the firmware. A session that doesn't know it can't be
  unlocked.
- A channel with six times `00` is empty. It gets no packet, and `status` leaves it out.
- A code that nobody knows counts as something. There is no list of codes, as every channel gets
  40 LEDs.
- Something that is plugged in later is seen at the next opening: after a sleep, after NZXT CAM was
  open, or after the device was turned off and on in Commander. Whether the controller names it
  without a restart was never seen.
- A channel that nobody tried is `[[untried]]` in the model file. `found` has it with `untried`, and
  `status` tells whether something is connected to it. It never gets a packet. A test checks that every
  channel of a controller is in its file, as a zone or as untried.

## In Commander

- The controller has the page of every lighting controller, see [`../gui.md`](../gui.md#devicepagejs).
- A channel gets a color only after somebody chose one for it in Commander. Until then it keeps what
  it has. A test sends one channel and sees no packet for the others.
- NZXT CAM has to be closed for the colors. It may be what steers the fans, and nobody has measured what
  they do while it's closed. The window says nothing about that.
- `stays` of NZXT CAM is true, so the notice about it has a "?" on how to close it. That it keeps running
  in the system tray, with Exit in the menu of its icon, wasn't checked on a PC.

## The packets of the Go code

`fixtures/packets.txt` was printed by the Go code, from `screen/internal/devicetest/nzxt.go`. To
print it again:

1. Copy `fixtures/print_packets_test.go` to `screen/internal/devicetest/`.
2. Set `NZXT_PACKETS` to the full path of `fixtures/packets.txt`.
3. In `screen/`, run
   `go test -count=1 -run TestPrintNZXTPackets ./internal/devicetest`.
4. Remove the copy.

The lines with `second` are the other form of the packet that shows a color. They are there to be
refused.

## Sources

The packets come from the Go code of this repository. It took them from OpenRGB
(github.com/CalcProgrammer1/OpenRGB, GPL-2.0-or-later). Nothing was taken from it for the Rust code
directly. The answers come from the two reports in [`../../devices/nzxt/`](../../devices/nzxt/).
