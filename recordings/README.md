# Recordings

Each file here is a talk with a real device: what a program asked it, and what it
answered. Our tests read these files to check that Commander's code in Rust
understands the answers. Nothing here is part of the program, and no test sends
anything to a device.

## Where they come from

The recordings come from [PeriHub](https://github.com/hex-dump/perihub), a
program by lamasniper7654 for the devices of many makers. People who own those devices
sent them to PeriHub. PeriHub gives them out under the MIT license, and the whole license is
in [`LICENSE-PERIHUB.txt`](LICENSE-PERIHUB.txt). It covers the recordings in this
folder. The rest of this repository has [its own license](../LICENSE).

We wrote the recordings down in a shorter form. The bytes are the same.

## What a file looks like

```text
# SPDX-License-Identifier: MIT
license text: recordings/LICENSE-PERIHUB.txt
from: PeriHub, crates/perihub-core/tests/fixtures/transcripts/razer-basilisk-v3.json
commit: 4192f45c9176605cca5aaced5d58c121f72c9d2f
issue: 505
changed: written in this form; notes and expected values left out
usb: 1532:0099
model: Razer Basilisk V3
events: 10

ask feature: 00 00 1f 00 00 00 02 00 81 00*80 83 00
got feature: 00 02 1f 00 00 00 02 00 81 01 02 00*78 80 00
means: firmware 1.2
```

| Line | What it says |
|---|---|
| `from`, `commit`, `issue` | The file at PeriHub, the version of PeriHub it was taken from, and the issue in which somebody sent it |
| `changed` | What we changed. It's the same in every file |
| `usb`, `model` | The USB number of the device and its name |
| `events` | How many events the source has. This way a test sees it when one is missing |
| `left out` | How many of those events we left out, as they show what somebody saved in the device. Most files have no such line |
| `descriptor` | How the device describes itself. Not every recording has one |
| `ask feature`, `got feature` | A question and its answer, in hexadecimal. `00*80` is 80 times `00` |
| `ask output`, `got output` | The same for a device that takes its questions in output reports and answers in input reports |
| `heard output` | An input report that came between a question and its answer, such as the answer to another program |
| `means` | What our code should make of the answer |

`means: not asked by us` is for a question that our code doesn't know. What follows
says whether the device did it: `done` or `not supported`, for example.

`xx` in an answer is a byte that PeriHub hid, such as the number of one single device. It stays
hidden here.

No program of ours talks to a Logitech device in Rust yet. So for Logitech the test itself says
what an answer means, in `crates/standards/src/recordings/logitech.rs`.

## How to add one

For a maker that already has a file here, you add one file and no code.

1. Take a recording of a real device. PeriHub also has recordings that were made
   up or put together later. Its notes say so, and we don't use those.
2. Name the file after the maker, the USB number, and the issue:
   `razer-1532-0099-505.txt`.
3. Copy the first nine lines of another file, and change what is different.
4. Copy each `descriptor`, each question (`feature_set` or `write`), and each answer
   (`feature_get` or `read`), in the same order. A report that is shorter than its `len` ends in
   zeros: write those down too. Leave out each `mark`, and don't count it in `events`.
5. Write under each answer what it means. If you don't know, write `means: ?`.
6. In the root of the repository, run `cargo test --locked -p standards recordings`. It names
   each line that is wrong and says what our code makes of that answer. Compare that with what
   the recording should say before you copy it. If our code is wrong, repair the code and
   not the file.

Leave out all notes and expected values, as they can say something about the person
who sent the recording. Also leave out serial numbers and settings that somebody
saved in the device, such as what is in its memory for profiles. Say in `left out` how many
events that were. Keep the issue number, but never put a name next to it.

The first recording of another maker also needs a test for that maker. The ones for
Razer and Logitech are in `crates/standards/src/recordings/`.
