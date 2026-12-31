# family-razer

What is known of the packets, with the sources, is in
[`../../design/device-test.md`](../../design/device-test.md) under Razer.

## Packets

- A packet is 91 bytes: the report number `00`, which neither device lists, and
  the 90 bytes of the report. Byte 89 is the XOR of bytes 3 to 88.
- `WAIT` is the time between a packet and the next step, and between two reads of
  one answer. The Go code waits as long, and a shorter wait was never tried.
- `Asks` names a list of questions per device, not one transaction number. The
  BlackWidow V4 takes `ff` for three of its questions and `1f` for two.
- `paint` always gives every row, and black for what has no color. A row that is
  left out may keep its old color.
- The size byte of a color row counts the colors that follow: `26` for 11 and
  `4a` for 23. OpenRGB counts it so, and the Basilisk V3 showed the right colors with
  `26`. OpenRazer sends `47` for both, and that form isn't in the code.

## The gate

- `gate.rs` has its own numbers and doesn't use `packet.rs`. One mistake in
  shared code would pass both.
- It gives no room for an answer that is only a little different: the
  transaction, the size and every unused byte must be as in the Go code.
- Colors are free. A lit cell counts for the model's rights, a black one doesn't.
- `RazerGate` has no public constructor. `Models` puts it together with a model
  from this crate, or with a made-up one that fits no real device. So nobody can hand
  it a model of their own for a device that exists.

## Models

- `models/` has a file per model, and `src/models.rs` the list that builds them
  in. They are read once, at the first question about a device. The evidence is in
  [`../../devices/razer/`](../../devices/razer/).
- [`adding-a-model.md`](adding-a-model.md) says how to add one. Allowing colors on a model
  touches its file, the list below and its page.
- `Models::built_in` has those models, and `Models::made_up` takes others for a test.
  Those can only have the numbers `1532:ff00` to `1532:ffff`. The toys in `crates/sim/toys/`
  are such models: a mouse and a keyboard that get colors, and a mouse that only reads.
- No test may count on what one real model may do. A test that needs a model with
  colors, or one without, takes a toy. A test of all real models takes what it expects from
  their files.
- `MAY_BE_SENT_COLORS` in `src/may_change.rs` has every device that may be sent
  colors, with the firmware. It is compared each time a program reads the models.
  A model file that gives colors to another device or firmware stops all of them
  until that list is changed too, so a build that ran no test keeps to it as well.
- A device without a file has no checks at all, so it isn't even asked anything.

## Answers

- An answer has to have the length, the report number, the checksum, the
  transaction, the protocol, the class, the command and the packets left that
  belong to its question. For a brightness the
  number of the light counts too, or an old answer about the logo could pass for
  one about the wheel. The Go code looks only at the class, the command and the
  status. Every answer of both devices in the reports of December 27 and 30, 2026 passes
  this check. `fixtures/heard.txt` has the bytes of the Basilisk V3 of December 30.
- An answer that was done also has to have the size of its question. Two questions
  are known to differ, and `has_an_answer_of` names them: the device mode of the
  BlackWidow V4 comes with size 1 instead of 2, and its polling rate with 2 instead
  of 1. The Viper V3 Pro answers that same polling rate with 1. It has no model here, but
  a size belongs to a question and not to a device, so both sizes are good for every
  device. No BlackWidow V4 was ever seen with 1. A wrong rate would only be shown, as
  it decides nothing. The firmware always needs size 2, as it is what unlocks the colors. The size
  of an answer to a color isn't compared, as it unlocks nothing. The Basilisk V3 repeats
  the whole packet, size included. The BlackWidow V4 isn't asked for an answer.
- `may_end_in` says for each question which "no" of the device may be passed over:
  "not supported" for all but the firmware, and "failed" for a brightness, as the
  Basilisk V3 said to the one of `00`. Any other "no" ends the session, "timed out"
  too.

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
6. `look` sends nothing. It says whether the device is still there and who else has it.
7. Dropping the session lets the device go.

[`devices.md`](devices.md) says what `commander-devices` makes of a session, and what a
model without a file would need.

- An answer can be late. `nothing yet` (status `00`), `busy`, and an answer to
  another packet, such as the one before, all lead to another read after `WAIT`. Nothing is
  sent for that. A quick device is read once, as before, so a moving color loses no time.
- `PATIENCE` is the limit for one packet: 100 ms from the first read, and the last read comes
  after that. The first read comes at least `WAIT` after the packet, so the time that the
  look at the running programs takes doesn't count. The device test had its answers from a
  Basilisk V3 after about 30 ms. OpenRazer waits 0.6 ms for most models, 31 ms for some, and
  59.9 ms for the slowest but four. So 100 ms leaves room for one more read and for a clock
  of Windows that is 15 ms late. For those four, all wireless mice, OpenRazer waits 400 ms.
  None of them has a model here, and one that gets it needs a longer limit.
- What is still wrong at the limit goes as before. A device that is still busy is asked
  again, five times at most, so that takes a little over half a second. After a color, busy
  counts as taken, as in the Go code. `nothing yet` and the answer to another packet end the
  session.
- A stop ends the wait between two reads at once. `Tell` hears of a packet once, with the
  last answer that was read.
- After a wrong answer or a failure the session is over, for colors too. Whoever
  wants to go on opens a new one. A program of Razer that runs doesn't end it:
  that is asked again at the next step. Only when that program started halfway a
  frame, the session is over too.
- That program can also start after the look and before the answer. Its packet then takes
  the place of ours. So when a device is still busy at the limit, says `nothing yet` or
  answers another packet, the session looks once more who has the device. A program that is found is
  named, in place of the wrong answer.
- A session sends whole frames only: every row, then the packet that shows them.
  The gate doesn't check that, as it sees one packet at a time. Outside this crate
  nobody can get a port that takes a single one.
- A stop can cut a frame. The packet that shows the frame then stays out, and the
  session is over.
- `Tell` hears of every packet that was given to the system, with its time, once its
  transfer has ended. `went_out` is false when the system refused it at once. The next packet goes out only after `Tell` has returned. A packet that a
  stop or a program kept back isn't told. Before the first packet of a frame `Tell`
  gets `MayChange`.
- Only an answer that is good is told as a whole. Of any other one, busy and failed
  included, `Tell` gets the first nine bytes. The rest could be the serial number
  that another program just asked for.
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

The answers of real devices in [`../../../recordings/`](../../../recordings/README.md) come
from PeriHub (github.com/hex-dump/perihub, MIT). A test in `crates/standards` reads them.
