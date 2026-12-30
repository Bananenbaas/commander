# family-razer

What is known of the packets, with the sources, is in
[`../../design/device-test.md`](../../design/device-test.md) under Razer.

## Packets

- A packet is 91 bytes: the report number `00`, which neither device lists, and
  the 90 bytes of the report. Byte 89 is the XOR of bytes 3 to 88.
- `WAIT` is the time between a packet and the next step. The Go code waits as
  long, and a shorter wait was never tried.
- `Asks` names a list of questions per device, not one transaction number. The
  BlackWidow V4 takes `ff` for three of its questions and `1f` for two.
- `paint` always gives every row, and black for what has no color. A row that is
  left out may keep its old color.
- The size byte of a color row counts the colors that follow: `26` for 11 and
  `4a` for 23. OpenRGB counts it so. OpenRazer sends `47` for both, and that form
  isn't in the code.

## The gate

- `gate.rs` has its own numbers and doesn't use `packet.rs`. One mistake in
  shared code would pass both.
- It gives no room for an answer that is only a little different: the
  transaction, the size and every unused byte must be as in the Go code.
- Colors are free. A lit cell counts for the model's rights, a black one doesn't.
- `RazerGate` has no public constructor. `checks` puts it together with a model
  from this crate, so nobody can hand it a model of their own.

## Models

- `models/` has a file per model, and `src/models.rs` the list that builds them
  in. They are read once, at the first question about a device. The evidence is in
  [`../../devices/razer/`](../../devices/razer/).
- [`adding-a-model.md`](adding-a-model.md) says how to add one.
- `MAY_BE_SENT_COLORS` in `tests/models.rs` has every device that may be sent
  colors, with the firmware. A model file that gives colors to another one fails
  until that list is changed too.
- The Basilisk V3 only reads. Its color packets are known and its gate takes
  them, but nobody has seen a color on that mouse.
- A device without a file has no checks at all, so it isn't even asked anything.

## Answers

- An answer has to have the length, the checksum, the transaction, the class, the
  command and the packets left that belong to its question. For a brightness the
  number of the light counts too, or an old answer about the logo could pass for
  one about the wheel. The Go code looks only at the class, the command and the
  status. Every answer of both devices in the report of December 27, 2026 passes
  this check. No answer to a color has ever been seen.
- The size byte isn't compared: the BlackWidow V4 gives another size for two of
  its questions.
- "Failed", "timed out" and "not supported" are answers of the device itself. The
  Basilisk V3 said "failed" to the brightness of `00`.

## A session

`Session` is one conversation over one port.

1. `open` opens the device and sends nothing.
2. `firmware` is the first question, whatever is asked first. A device that
   doesn't answer it is asked nothing more.
3. `unlock` uses the firmware that this session heard. Nobody can give it another
   one: only `session.rs` can make a `Firmware`, and no port of this family opens
   for changes without it.
4. `information` asks the rest of the model's list, each question once.
5. `show` gives each named part one color with a brightness, or off. Every other
   part goes dark. There is no packet for brightness: the color itself gets
   darker, as with the G703.
6. Dropping the session lets the device go.

- A busy device is asked again, five times at most. After a color, busy counts as
  taken, as in the Go code.
- After a wrong answer or a failure the session is over, for colors too. Whoever
  wants to go on opens a new one. A program of Razer that runs doesn't end it:
  that is asked again at the next step. Only when that program started halfway a
  frame, the session is over too.
- A session sends whole frames only: every row, then the packet that shows them.
  The gate doesn't check that, as it sees one packet at a time. Outside this crate
  nobody can get a port that takes a single one.
- A stop can cut a frame. The packet that shows the frame then stays out, and the
  session is over.
- `Tell` hears of every packet and answer, after it went through. Of an answer to
  something else it gets the first nine bytes only. The rest could be the serial
  number that another program just asked for.
- `try_out` is for a model nobody tried. Only the tester may call it, see
  [`tester.md`](tester.md).

## The packets of the Go code

`fixtures/packets.txt` was printed by the Go code of commit 9846facf, from
`screen/internal/devicetest/razer.go`. To print it again:

1. Copy `fixtures/print_packets_test.go` to `screen/internal/devicetest/`. It
   needs that folder, as it uses what the package doesn't export.
2. Set `RAZER_PACKETS` to the full path of `fixtures/packets.txt`.
3. In `screen/`, run
   `go test -count=1 -run TestPrintRazerPackets ./internal/devicetest`.
4. Remove the copy.

The lines with `strip` are colors for light strips on the sides, which the
BlackWidow V4 doesn't have. They are there to be refused.

## Sources

The packets come from the Go code of this repository. It took them from
OpenRazer (github.com/openrazer/openrazer, GPL-2.0-or-later) and OpenRGB
(github.com/CalcProgrammer1/OpenRGB, GPL-2.0-or-later). Nothing was taken from
either of them for the Rust code directly.
