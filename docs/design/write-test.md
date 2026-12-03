# The guided write test

Status: approved on 2026-12-03, texts included. Not built yet.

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
