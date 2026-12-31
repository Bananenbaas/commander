# tester

`commander-tester` tries one connected model for somebody who has it. It is built
from the same crates as the rest and sends through the same three checks. It is
the only program that may try a model nobody tried.

Nobody has run it on a real device yet. The maintainer reads its texts, all in
`text.rs`, before anybody gets it.

## What it does

1. It waits until Commander, the device test and other programs for lights are
   closed. Then it takes the name `Local\Commander-Devices`, so a second copy
   waits too.
2. It lists the connected devices that have a model here. The tester picks one.
3. It says what it will read and which colors it will show, and waits for Enter.
4. It reads the information.
5. It shows red, green, blue and off on each part. It waits for Enter before each
   of them and asks afterward what lit up.
6. It writes how to get the old lighting back and where the report is. The first
   is told as soon as one packet of a color was handed to the device, also when
   that failed or was stopped. It names starting Razer Synapse as the way, as that was
   seen to work. It says only that unplugging may work, as nobody has tried that.

Typing `stop` works at every question. While something is being sent it works
too: then the next packet stays out. An input that ends or fails is a stop as
well, and so is a screen that takes no text. An Enter counts only when it came
after its question was on the screen, also the one that closes the window. When that
last question can't be shown, the program ends without it. Ctrl+C ends the program
at once, and the report has no summary then.

## The brands

Each brand has a file in `src/brands/` with its words: what a question is called, what an answer
means, and how the old lighting comes back. The rest is the same for all of them.

- A channel of an NZXT controller with nothing connected is skipped, without a question.
- A test of an NZXT controller always ends with the request to start NZXT CAM again, as it may
  also control the pump and the fans. This test doesn't watch a pump while NZXT CAM is closed. The
  device test of the Go code does.
- The number of a chip is `xx` in the report.

## What a model gets

| Model | Gets |
|---|---|
| `listed` | its reads, and colors through `try_out` |
| `reported` or `tested`, with `color-frame` | its reads, and colors if the firmware is the one of the model |
| any other | its reads |

A group that the device stores can't be tried at all.

## When something goes wrong

- **Another program or Dynamic Lighting has the device:** it looks before each
  packet, also halfway a color, with its own list of programs for lights beside
  that of the maker. It lets the device go,
  says what to close, and waits. After Enter it connects again and starts the
  part over. It asks only for the firmware again.
- **Unplugged:** the same, with the request to plug it in.
- **The device refuses a color:** it connects once more and starts the part over.
  The second time it skips the part, and after two parts in a row the device.
- **A color can't be sent for another reason**, such as no answer or no access: it
  skips the part at once and says why. Nobody knows what the device did with it.
- **A wrong answer**, or one that says "timed out": nothing more is sent to the
  device.
- **No answer at all:** a transfer can't be taken back. After 10 seconds it asks to
  unplug the device, and nothing more is sent to it, also when an answer comes
  after all. The time is looked at before a packet's answer is taken, so a late one
  can't start it again. If unplugging doesn't end the transfer either, the program
  can't end by itself. So the text says at once that the window can be closed,
  whether the report is saved, and after a color how to get the old lighting back.
  The report has everything up to the packet that got no answer.
- **The report can't be saved:** nothing more is sent.

## The report

`commander-tester-<date>-<time>.txt`, beside the program, saved after every line.
The program only adds to it, so what is saved stays. The summary comes at the
end, not on top as in the device test. The lines have the form of the device test,
with times in UTC. The time of a packet is that of its transfer.

A packet goes out only after the lines about the one before it are saved. So a
full or slow disk holds the test, and the report misses one packet at most.

- It has no serial number, device path, user name or computer name. The program
  never asks for a serial number. Of an answer that isn't good only the first nine
  bytes are written, also when the device was busy or said "failed". In what the
  tester types, the names of the user and the computer and every path are left out,
  also `C:/` with forward slashes and a path with spaces in quotation marks. A path
  with spaces and without those marks is left out in part only.
- How to send the report is told only when all of it was saved. A device that
  answered some of its questions is "partly read".
- A packet that Windows refused at once is written as "tried to send", not "sent".
- A part is "started, but not finished" from its first packet of a color that went
  out.
- It doesn't have the version of Windows, which the device test does write down.

## A dry run

`commander-tester --dry-run` prints every packet that a test would send, after
the same checks. It opens nothing. `start` makes the parts that reach the real
computer only for a real test, and a test of the dry run has parts that fail when
somebody asks for them.

`COMMANDER_VERSION`, set during the build, is the version in the report.
