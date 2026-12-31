# Adding a model

You can add a mouse, keyboard, or lighting controller by writing one small text file. You don't have to
be a programmer, and you don't need Rust on your computer.

Only the tester and `commander-devices` use these files. Commander itself still runs on
its Go code.

## What can be added this way

A new model must take the same packets as a model that is already here. For Razer
that means two things:

- It answers the same questions as the Basilisk V3 or the BlackWidow V4. Those are
  the lists `basilisk-v3` and `blackwidow-v4`.
- Its lights have the form that goes with that list: `1-row-of-11` with
  `basilisk-v3`, or `8-rows-of-23` with `blackwidow-v4`.

For NZXT it means that the controller takes the packets in [`family-nzxt.md`](family-nzxt.md). See
"A controller of NZXT" below. The rest of this page takes Razer as the example.

If you don't know this, or your model differs, open an issue with the report of
the device test. A new list or form is code, and it needs a check of its own.

## Steps

1. Run `commander-devicetest.exe` on your device and keep the report.
2. Write down what is known in `docs/devices/razer/1532-ABCD.md`, with your own
   number for `ABCD`. Say where each fact comes from: your report, or another
   project with its address and license. The pages that are there show the form.
3. Copy the model in `crates/family-razer/models/` that is most like yours. Name
   the copy after the USB number of your device, with a hyphen and in lower case:
   `1532:0287` becomes `1532-0287.toml`.
4. Fill in the file with the table below.
5. In `crates/family-razer/src/models.rs`, add the name without `.toml` to the
   list `FILES`:

   ```rust
   const FILES: &[(&str, &str)] = files!["1532-0099", "1532-0287", "1532-ABCD"];
   ```

6. If your device may get colors, add a line for it to the list
   `MAY_BE_SENT_COLORS` in `crates/family-razer/src/may_change.rs`: its USB number
   and the firmware versions. A `listed` model needs one too, with
   `"any, with the tester"`, as the tester program may try colors on it. The list
   is there so that a slip in a model file can't send colors to a device where
   nobody saw them work. Without that line no program built from this source uses
   any model of Razer. The check prints the list as it should be.
7. Check it. If you have Rust, run `cargo test --locked` in the root of the
   repository. The first time, it downloads the outside crates. Without Rust, say
   so in your pull request, and the maintainer runs the check.

## An example

This model doesn't exist. A test reads the example, so its form is right.

```toml
# SPDX-License-Identifier: GPL-2.0-or-later

id = "razer-example"
maker = "Razer"
name = "Example"
kind = "keyboard"
software = "razer-synapse"
support = "listed"
usb = ["1532:ffff"]
firmware = []
evidence = "docs/devices/razer/1532-ffff.md"
groups = ["information"]

[variant]
questions = "blackwidow-v4"
frame = "8-rows-of-23"
answer_after_color = false

[[collection]]
interface = 3
usages = ["0001:0000"]
feature = 91
numbered = false

[[zone]]
id = "keys"
label = "Keys"
rows = [0, 5]
columns = [0, 22]
```

## What goes in the file

Every key is needed. Keep the order of the example: what stands below `[variant]`
or `[[zone]]` belongs to that part.

| Key | What it is |
|---|---|
| `id` | A name for the computer: the maker and the model in lower case, with a hyphen between them and at most 64 characters. It never changes later |
| `maker`, `name` | What people read, at most 64 characters each, without tabs or line breaks |
| `kind` | `keyboard`, `mouse`, or `lighting-controller` |
| `software` | The maker's own program: `razer-synapse` or `nzxt-cam` |
| `support` | `listed` if nobody has tried it, `reported` if a report shows that it works, `tested` if the maintainer has seen it on a device |
| `usb` | The USB numbers, as in the report: `1532:0287`. More than one if the maker sells the same device under several numbers. The first one is the name of the file |
| `firmware` | The versions on which it was tried. For `listed` this can stay empty: `[]` |
| `evidence` | The page from step 2 |
| `groups` | What may be sent: `information` asks something, `color-frame` sets colors |
| `questions`, `frame` | The list of questions and the form of the lights, see above |
| `answer_after_color` | `true` if the device answers after a color. If you don't know, keep the value of the model you copied |

Each `[[collection]]` is one entry that Windows lists for the device. The report
shows it as a line such as this one:

```text
interface 3, usage page 0001 usage 0000, input 0, output 0, feature 91 bytes
```

Take the line with `feature 91 bytes`. Write its interface under `interface`, or `"none"` if the
line doesn't name one, the
usage page and the usage as `"0001:0000"` under `usages`, and 91 under `feature`.
`numbered` is `true` if lines with a `feature report` number follow it, and
`false` if there are none.

Each `[[zone]]` is a part of the device that lights up:

- `id` is `keys`, `logo`, `strip`, or `wheel`. `label` is the name that people
  read, at most 64 characters, without tabs or line breaks.
- `rows` and `columns` have the first and the last one. Counting starts at 0, so
  `[0, 5]` is six rows.
- A light belongs to one zone only.

## A controller of NZXT

Copy `crates/family-nzxt/models/1e71-201f.toml`. Steps 5 and 6 are in `crates/family-nzxt/src/`, and
the page of step 2 is in `docs/devices/nzxt/`.

- `channels` under `[variant]` is the number of channels of the controller, from 1 to 6. It has to be
  the number that the controller gives in its answer.
- Each channel has a `[[zone]]` with the `id` `channel-1` to `channel-6`. Its `rows` are the number
  of the channel less one, twice, and its `columns` are always `[0, 39]`. Anything else is refused.
- A channel on which nobody saw the colors has no zone. Give it an `[[untried]]` in place of that, with
  only its `id` and its `label`. Then people see that the channel is there, and it gets no packet:

  ```toml
  [[untried]]
  id = "channel-4"
  label = "RGB 4"
  ```

  Once somebody saw the right colors on it, change it to a `[[zone]]` and add its `rows` and
  `columns`.

## Colors come later

Start with `support = "listed"` and `groups = ["information"]`. Commander can then
ask your device questions and can't change anything on it.

After a report shows the right colors on your device, change three things: `support`
to `"reported"`, `firmware` to the version in that report, and `groups` to
`["information", "color-frame"]`. Colors work only on the versions you name. Change
the line from step 6 in the same way.

## If the check says no

The message has the file, the line, that line itself, and what is expected there:

```text
crates/family-razer/models/1532-0287.toml, line 12:
    groups = ["information", "colour-frame"]
unknown name `colour-frame`, expected `information` or `color-frame`
```

Repair that line and run the check again. It names one mistake at a time. Other
tests can fail along with it, because one wrong file stops all models of that
maker. Look for the message in this form first.

If it says that a file "isn't used yet", step 5 was left out.
