# The guided write test

Status: replaced on 2026-12-24. The write test is no longer a program of its
own: its six steps for the Stream Deck XL are part of the
[device test](device-test.md), `commander-devicetest.exe`, in
`screen/internal/devicetest/streamdeck.go`.

What still holds here: the approved steps and their questions
([First device](#first-device-elgato-stream-deck-xl-0fd9006c)), the sources,
the [commands](#the-commands), the [pictures](#the-pictures) and what is
[not certain for this model](#not-certain-for-this-model). What the device
test does differently is in its section
[One program](device-test.md#one-program-2026-12-24). The rest describes the
old program: approved with its texts and built on 2026-12-03, tested against
fakes only.

## Intent

The device test only reads. It shows that a device answers as a public
source describes, but not that Commander can change anything on it. A
device gets commands in Commander only after they were tried on that
device, and most devices people report are not ours. The guided write test
is how a tester with such a device tries the first harmless commands, one
step at a time, and reports what they saw.

It is a program of its own, `commander-writetest.exe`, so the device test
keeps its promise that it writes nothing.

## Rules

- Only commands from a named public source, in a fixed list per device,
  with a safety test that fails when anything else would be sent.
- Only changes that do not stay: nothing that the device keeps after the
  maker's software starts again or the device is plugged in again.
- The maker's software must be closed. The program checks, and refuses to
  start a step while it runs.
- Every step waits for Enter. The tester can stop at any step; the program
  then first sends the last step, which puts the device back.
- No serial number is read or reported.
- After each step the program asks what the tester sees, with fixed
  answers, and writes question and answer in the report.
- The report is one file next to the program, and one GitHub issue, as in
  the device test.

## First device: Elgato Stream Deck XL (0fd9:006c)

Source: Elgato's HID documentation (docs.elgato.com/streamdeck/hid), with
the MIT-licensed libraries as a second reading. Chosen first because the
maker documents the protocol, nothing on it can be harmed, and it is close
to the DisplayPad: keys with pictures.

| # | What the program does | Question |
|---|---|---|
| 0 | The reads of the device test (firmware, layout). No answer: the test stops. | none |
| 1 | Listens only: asks to press the top-left key. | none: the program says which key it saw |
| 2 | Brightness to 30 % | Did the keys get darker? |
| 3 | Brightness to 100 % | Are the keys bright again? |
| 4 | One picture on the top-left key: red with "1" | Which key shows it, and is it upright? |
| 5 | One picture on the bottom-right key: green with "32" | Which key shows it, and is it upright? |
| 6 | Shows Elgato's logo again (the documented reset) | Is the logo back? |

Step 1 is a control that sends nothing. Steps 4 and 5 settle the key
numbering and the rotation of the pictures, which the documentation gives
for newer models and is not yet seen on this one.

Not sent: the sleep duration and any other setting the device keeps, the
serial number read, a full-screen picture, a background.

## Texts (approved)

| Place | Text |
|---|---|
| Title | Commander write test |
| Start | This test changes what your Stream Deck shows: its brightness and two key pictures. It changes nothing that stays: when you start the Stream Deck software again, everything is as before. Close the Stream Deck software first. Type y and press Enter to begin, or n to stop. |
| Maker's software runs | The Stream Deck software is running. Close it, also in the notification area, and press Enter. |
| Before a step | Step 2 of 6: the brightness goes to 30 %. Press Enter to go on, or type stop and press Enter. |
| Step 1 | Press the top-left key of the Stream Deck. |
| Step 1 seen | Seen: key 1. |
| Step 1 nothing | No key press was seen in 20 seconds. |
| Answers | Type y, n or o (something else) and press Enter. |
| Something else | Describe in a few words what you see, and press Enter. |
| Key questions | Which key shows the picture? Type its row and column, counted from the top left (for example 1 1), or none. |
| Upright | Is the picture upright? Type y, n or o and press Enter. |
| Stopped | Stopped. The Stream Deck shows its logo again. |
| Done | The report is saved as %s next to this program. |

## After the test

When a tester confirms every step, the Stream Deck XL can come into
Commander as an experimental device, reusing the DisplayPad's button
editor where it fits. That is a design of its own.

## Open for the implementation

The exact bytes of each command, taken from the documentation and pinned
in tests; how the pictures are made (a JPEG of 96 by 96 from Go's standard
library); the process names of the maker's software; the layout of the
report.

## As built (2026-12-03)

The program is `screen/cmd/writetest`, released as
`commander-writetest.exe` next to the device test. It has run against
fakes only: no command below was seen on a Stream Deck yet. That is what
the first tester's report is for.

### Sources

| Source | Used for |
|---|---|
| Elgato's HID documentation, General Reference, https://docs.elgato.com/streamdeck/hid/general (vendor documentation, all rights reserved: its facts only) | The report structures (feature reports of 32 bytes, output reports of 1024 bytes, both padded with zeros), the key press input report, Show Logo, Set Backlight Brightness, the reads |
| Elgato's HID documentation, Stream Deck XL, https://docs.elgato.com/streamdeck/hid/stream-deck-xl (the same) | Update Key Image, the key index layout, the key picture: 96 x 96 pixels, JPEG, turned 180 degrees before upload |
| python-elgato-streamdeck, `src/StreamDeck/Devices/StreamDeckXL.py`, https://github.com/abcminiuser/python-elgato-streamdeck (MIT by the file's header) | A second reading, facts only and no code: it builds the same three commands with the same bytes, flips the key picture on both axes, which is the same as 180 degrees, and reads the keys from byte 4 of the input report |
| Elgato's command line tool, `src/stream-deck.ts` (`isStreamDeckRunning`), https://github.com/elgatosf/cli (MIT) | The process name of the Stream Deck software on Windows: `StreamDeck.exe`. The name only |

### The commands

Byte 0 is the report id, as Windows puts it in the buffer. Numbers of two
bytes are little endian.

| Step | Sent | Bytes | Source |
|---|---|---|---|
| 0 | Get feature report, 32 bytes, for `05`, `04`, `07`, `08`, `0a`, each only when Windows lists its id | the report id, then 31 zeros | General Reference, "Getter Feature Reports"; the code is shared with the device test (`internal/streamdeck`) |
| 1 | Nothing. Input reports are read for at most 20 seconds | a key press report is `01 00`, at 2 and 3 the number of keys, from byte 4 one byte per key, `01` when pressed | General Reference, "Key / Button Press State Change" |
| 2 | Set feature report, 32 bytes: Set Backlight Brightness, 30 | `03 08 1e`, then 29 zeros | General Reference, "Set Backlight Brightness" (value `00` to `64`) |
| 3 | Set feature report, 32 bytes: Set Backlight Brightness, 100 | `03 08 64`, then 29 zeros | the same |
| 4 | Output reports of 1024 bytes: Update Key Image, key 0 | header `02 07 00 <done> <size> <chunk>`, then at most 1016 bytes of the JPEG, then zeros | Stream Deck XL page, "Update Key Image" |
| 5 | Output reports of 1024 bytes: Update Key Image, key 31 | header `02 07 1f <done> <size> <chunk>`, then the same | the same |
| 6 | Set feature report, 32 bytes: Show Logo | `03 02`, then 30 zeros | General Reference, "Show Logo", and its advice to use it before a connection is closed |

In the header of an Update Key Image report `<done>` (byte 3) is `01` on
the last chunk and `00` before it, `<size>` (bytes 4 and 5) is the number
of bytes of the picture in this chunk, and `<chunk>` (bytes 6 and 7) is
the chunk's number from 0. With Go 1.27 the picture with 1 is a JPEG of
1678 bytes in 2 chunks (headers `02 07 00 00 f8 03 00 00` and
`02 07 00 01 96 02 01 00`) and the picture with 32 one of 3449 bytes in 4
chunks; the tests work the headers out from the size instead of pinning
the encoder's output.

The keys are numbered 0 at the top left to 31 at the bottom right, row by
row, as the picture "Keypad Keys Index Layout" of the Stream Deck XL page
shows. The window and the report count keys from 1, so "Seen: key 1" is
key index 0.

### The list and its check

`newAllowed` (`deck.go`) builds every report the program may write, byte
for byte: the three feature reports above, and the output reports that
carry the two pictures to their two keys. The session compares each write
with that list before it is sent, so a picture cannot go to another key
and no other picture can go to these two. A read goes through the reads of
the device test, with the serial number (`06`) and the setter id (`03`)
refused by name. `TestSendsOnlyTheList` offers the session every report id
with every command, as a feature report and as an output report, every
brightness, every key, and by name the sleep duration (`03 0d`), the fills
(`03 05`, `03 06`), a full-screen picture (`02 08`), a background (`02 0d`,
`03 13`) and an empty report `02`, and fails when one reaches the device.

Not sent although a library does: python-elgato-streamdeck writes an
output report `02` of zeros before its first picture. The documentation
does not describe it, so it is not on the list.

### The pictures

Drawn in `picture.go` with Go's standard library: 96 x 96 pixels, red
(200, 0, 0) with a white 1 and green (0, 140, 0) with a white 32, the
digits from a built-in table of 5 by 7 cells of 8 pixels. They do not look
the same mirrored or turned, so "upright" has one answer. The picture is
turned 180 degrees and encoded with `image/jpeg` at quality 90, which
writes a baseline JPEG with 4:2:0 color and no JFIF header.

### The flow

- The Start text asks for y or n. After y the program looks for the Stream
  Deck software (`procs.StreamDeck`), then for a device `0fd9:006c`, and
  does step 0 without a further Enter. Steps 1 to 6 each wait for Enter.
- The program looks for the Stream Deck software after the Enter of every
  step, and before the reset when a test is stopped. While it runs the
  "Maker's software runs" text is shown and nothing is sent; Enter looks
  again. When the running programs cannot be listed, the test ends and
  nothing more is sent.
- Step 0 stops the test, with nothing written, when no read is answered,
  when the collection cannot be opened, when the layout read (`08`) is
  answered with anything but 4 rows, 8 columns and keys of 96 x 96, or when
  Windows does not list a collection with feature reports of 32 bytes,
  output reports of 1024 bytes and input reports of at least 36 bytes.
- Step 1 drops the input reports Windows has queued (nothing is sent for
  that), then reads until a report shows a key pressed, for at most 20
  seconds and at most 64 reports. Without a press it says so and the test
  goes on: the step is a control.
- `stop` at any prompt from step 1 on, or the end of the input, sends Show
  Logo once and ends with the Stopped text; after step 6 it is not sent
  again. The reads of step 0 count as something sent, so a stop before
  step 2 sends it too: the Stopped text is then true. `n` or `stop` at the
  Start text sends nothing.
- A write the device does not take, or a read error while listening, ends
  the test: the report has the error, Show Logo is tried once (not again
  when it was the command that failed), and the report is saved.
- A stopped or failed test still saves its report and offers the issue
  page: what happened up to there is what a tester would report.
- The reset does not set the brightness. A test that ends between steps 2
  and 3 first sets it to 100 % (decided on 2026-12-03), then shows the
  logo. Only when that command is not taken, or nothing more may be sent,
  the brightness stays at 30 % and the report says so. The value before the
  test is not known: the documentation has no read for it.

### Texts added

The approved table does not cover a test that ends outside its steps.
These were added and are open for a better wording:

| Place | Text |
|---|---|
| Before a step, steps 1 and 3 to 6 | Step 1 of 6: the program waits for a key press and sends nothing. / Step 3 of 6: the brightness goes to 100 %. / Step 4 of 6: a red picture with 1 goes to the top-left key. / Step 5 of 6: a green picture with 32 goes to the bottom-right key. / Step 6 of 6: the Stream Deck shows its logo again. Each followed by: Press Enter to go on, or type stop and press Enter. |
| Questions of steps 2, 3 and 6 | Did the keys get darker? / Are the keys bright again? / Is the logo back? (from the table of steps), with the Answers text on the next line |
| n or stop at the Start text | Stopped. Nothing was sent to the Stream Deck. |
| No Stream Deck XL connected | No Stream Deck XL found. Plug it in and start the test again. |
| Step 0 not answered | The Stream Deck did not answer. Nothing was changed. |
| Step 0 answered otherwise than documented | The Stream Deck is not as its documentation describes it. Nothing was changed. |
| A write failed | The Stream Deck did not take the command. The test ends here. |
| The running programs cannot be listed | Could not check whether the Stream Deck software is running. The test ends here. |
| After the report | The four texts of the device test: the question about the GitHub page, the folder that is open, Press Enter to close, and the report that could not be saved |

### The report

`writetest-<yyyy-mm-dd>-<hhmm>.txt` next to the program: the program
version, the Windows version, the date and the device with its release
number; the collection's report lengths and report ids as Windows lists
them; then each step under its own heading. A read has its raw answer and
its time; a set feature report all its 32 bytes and whether the device
took it; a picture its size, its format, that it was turned 180 degrees,
and of each output report the 8 bytes of its header; an input report its
header and the 32 key bytes. Under each step the question and the answer:
`y`, `n`, `o` with the tester's words (one line, at most 200 printable
characters), a row and a column, or `none`. Device paths are replaced as
in the device test. The issue's title is
`Write test: Elgato Stream Deck XL (0fd9:006c)` and its body
`Drag the report file here: <name>`.

### Not certain for this model

The documentation says its command set holds for every model of the 32-key
family, the original XL (`006c`) included, and the library agrees with it
on every byte above. Not seen on a device, and marked in the report where
it applies:

- that the original XL wants the picture turned 180 degrees (the report
  line of each picture says it was turned; steps 4 and 5 ask);
- that key 0 is the top-left key and key 31 the bottom-right one (the
  report gives the index and the expected row and column; step 1 and the
  key questions ask);
- that Windows lists output reports of 1024 bytes for it (step 0 stops
  the test when it does not);
- that its firmware takes a JPEG without a JFIF header;
- whether Show Logo is taken while a picture upload is unfinished, which
  only happens after a failed write.
