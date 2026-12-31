# The device test

Status: approach, contents and texts approved on 2026-12-01, built on
2026-12-02. Since 2026-12-24 it is one program with the test that changes
colors and the former [write test](write-test.md): see
[One program](#one-program-2026-12-24), which goes before the parts below
where they differ. The reads are in `screen/internal/deviceread`, tested
against fakes only. `0x1004` function 0 is left out: neither libratbag nor
Solaar sends it, so that it only reads is not established.

## After the first reports (2026-12-31)

Based on reports of the device test, December 30, 2026. This part goes
before the parts below where they differ. The test sends the same packets as
before.

### What stays out of a report

A report never has a serial number, a device path, a folder, the name of the
user or the name of the PC.

One rule for every answer of a device, in `screen/internal/answer`:

1. An answer counts only after it is proven to be the answer to our own
   question: its report number, its length, its checksum, the transaction, the
   command, and the choices the device repeats, as far as that device has them.
2. Of an answer that counts, the report shows only the bytes whose meaning is
   known, and the test works out its lines from those bytes alone. Text counts
   as known only in the form it has to have, such as a version number.
3. All other bytes are counted: "5 bytes left out". An answer that doesn't
   count is left out whole, with its size and the reason.
4. Four or more letters and digits in a row where numbers belong are left out
   too. A line made from them says that it's left out, or isn't there. The answer
   of an ASRock board still counts, so its old setting goes back even if a color
   looks like text.

The top of the report says what "left out" means. A new device can't skip the
rule: a read that names no known bytes shows none. The tests give every reader
answers full of recognizable text and look for that text in the report, on the
screen, in the errors and in the address of the issue.

The table says what each part writes and hides.

| Part | In the report | Left out |
|---|---|---|
| Every device | The name Windows gives it, its USB numbers and release, and what Windows lists for it | The device path, Windows' own serial number, and a serial number in the name |
| The PC | Date, time, Windows version, motherboard model, the running programs from a fixed list, and how many devices weren't chosen | The names of the devices that weren't chosen, and any other program |
| The tester | The answers as typed | The names of the user and the PC in them, paths, and serial numbers |
| Logitech | The known bytes of the answers to the reads. Of a profile: the report rate, the DPI steps, the colors, the lighting and the kind of each button | The names of the profiles, the keys and media keys on the buttons, where a macro is stored, and the checksum |
| Razer | The DPI, the polling rate, the keyboard layout, the brightness and the other values the test reads | An answer to another program, and an answer of a device that says "failed" or "busy" |
| Stream Deck XL | The firmware versions, the layout, the sleep time, and the presses the test asks for | The serial number isn't read. The checksum of a version and the bytes after the keys are counted |
| Kraken | The version, the temperature, the pump and the fan, the brightness and the orientation | Bytes 2 to 13, the chip number, and every other byte |
| NZXT controllers | The version and what is connected | Bytes 2 to 13, the chip number |
| Gigabyte | The chip name, the version, the LED counts and the color order | Bytes 56 to 59, the chip number |
| ASRock | The LED counts, the parts the board has and the setting of each part | The other bytes |
| ASUS | The firmware name, and bytes 6, 31 and 33 of the table | The other bytes |
| MSI | The lighting settings of each zone with an effect up to 47 | The settings of a zone with a higher number, because those aren't known |
| Lian Li | Nothing is read | |

A Logitech mouse keeps the name of a profile at bytes 160 to 207. That was
seen for memory model 1 with profile formats 2, 3 and 4 and sectors of 255
bytes. For any other format, model or length the test doesn't read the profile
memory, because the place of the names isn't known. The test also stops after
the list of profiles when its checksum is wrong or when it names a sector the
mouse doesn't have. The report gets a sector only after its checksum was right.
The memory where macros are isn't read, because the directory doesn't list it.

A typed answer keeps its useful words. The names of the user and the PC go
first, then the paths, then the serial numbers, and only then is a long answer
cut.

- A path becomes "(path left out)". A path between quotes goes whole. One
  without quotes ends at a known kind of file, such as `.txt`. Without that,
  the rest of the line goes too, up to a character that can't be in a file
  name: too much gone is better than a name that stays.
- A number with "serial" or "S/N" in front of it, or one that looks like a
  serial number, becomes "(serial number left out)". The groups with a digit
  that follow it go too. "SN850X" stays, because it's a model.

The test doesn't ask again. The name of a device in the summary and the issue
has neither. The name Windows gives goes through the same filter. If nothing
is left of it, the test asks for the brand and model.

A Bluetooth device may have a name somebody chose. If Windows gives that
name, the report shows it. Nobody has checked this on a Bluetooth device.

### The list of devices

- These aren't gaming devices and stay off the list: Logitech's and Corsair's
  virtual keyboards, a Logitech device that only has a lamp collection, and
  a device called "USB Audio" from a motherboard maker. The report says how
  many there were.
- `known.go` has names for four devices with a name that says nothing. The
  report still shows the name Windows gives.
- A device without a useful name gets a question about its brand and model.
- Two devices with one name get a number.

### Pauses

- The report says what happened in each pause and which program was running
  when a device was skipped. The summary says so too.
- A device that is only read and can't be opened gets the same pause as one
  with colors. The test reads it again after Enter.
- A Kraken that is only read isn't worth closing the program that looks after
  its pump. If it can't be opened, the test skips it and the summary says why.
- The report names the running software of the maker for every brand it knows.

### Steps, connectors and answers

- The number of steps stays the same during the whole test. A part that is
  skipped keeps its numbers, so the count jumps.
- The question about headers lists only the headers the board says it has,
  addressable header 3 included. That part can also be the board's audio
  lighting, so it gets its colors even if nothing is connected.
- An NZXT controller that said what is connected gets no question about its
  channels.
- Somebody who answered `?` gets asked about each part that stays dark:
  "Is anything connected to channel 1?"
- After the answer "Other colors", the test shows the colors again and asks
  what the color is at each one. If that ends halfway, the summary has the
  colors seen until then and says that it wasn't finished.
- An NZXT controller counts as known only if its whole list came in. If not,
  the test asks which channels have something connected.
- The test looks for "stop" and Ctrl+C before each packet of a color and before
  each request of a read. The packets that put the old lighting back still go
  out after that. A device whose reads ended that way counts as started, but not
  finished.
- If the second try on an NZXT channel ends halfway, the report still says what
  the first try showed and that these colors come from the second.
- The summary and the results by step say the same about a device that was
  only read: read, not read, not finished, or only what Windows lists.

### The old lighting

- On a Basilisk V3, starting Razer Synapse brought the old lighting back.
  Nobody has tried unplugging it. The test now asks to unplug the device and
  plug it in again, and what the lights did. After no, or something else, it
  says to start Synapse.
- After an ASRock board, the test asks if the old lighting is back.
- Only a part that was sent a color gets its old setting back, or is named as
  one that keeps the last test color.
- Both answers are in the summary.

### Answers of a device

- An answer of a Razer device counts only with the right checksum,
  transaction, protocol, command, size and LED number. A device that says
  "failed" or "busy" did answer, but gave no value.
- Code 15 of an NZXT controller is an F120 RGB Duo fan. Source: OpenRGB,
  `Controllers/NZXTHue2Controller`, GPL-2.0-or-later.
- The ASUS counts are shown as they are in the table. Nobody knows yet if
  the count of addressable headers includes the board's own lights.

### Left for later

- The effects of a zone in feature `8070`. That takes a function that isn't
  on the list of reads.
- Reads of Gigabyte boards, the Stream Deck MK.2 and Arctis headsets, and
  reading an ASRock setting back after each color.

## ASUS and MSI motherboards (2026-12-30)

These boards appear as **read only**. The test says what it reads before
it starts. It keeps the lighting as it is. There are no color steps, no
questions about colors and no commands to restore settings. If another
device has color steps, those steps still belong to that device alone.
The report gives the names, numbers and report lengths from Windows even
when the board gets no request.

The motherboard reads use the gate in `screen/internal/devicetest`. Both
the list and the gate check the collection. The test checks again when
it opens the chosen path. It checks the running programs and Windows
Dynamic Lighting before opening and before each request. The usual
choices to try again, skip or stop apply. The test closes the collection
before asking to try again. A dry run uses made-up boards and answers.

### Sources and licenses

| Source | License | Used for |
|---|---|---|
| OpenRGB (github.com/CalcProgrammer1/OpenRGB), `Controllers/AsusAuraUSBController`, read on 2026-12-30 | GPL-2.0-or-later | Board numbers, the lighting collection and the two reads and their answers |
| OpenRGB (github.com/CalcProgrammer1/OpenRGB), `Controllers/MSIMotherboardController`, read on 2026-12-30 | GPL-2.0-or-later | The lighting collections, feature report sizes and the layout of the lighting settings |

### ASUS

Vendor `0b05`. The motherboard products are `18f3`, `1939`, `1aa6`, `1bed`
and `19af`. For `19af` the usage page must be `ff72` and the usage `00a1`.
Older boards with addressable headers use `1867`, `1872`, `18a3` or `18a5`.
Products `1b29` and `1889` are outside the list.

Windows must list input and output report `ec`, both 65 bytes. The gate
compares all 65 bytes. The only output reports are `ec 82` and `ec b0`,
each followed by 63 zero bytes. In particular, `ec 31`, `ec b1`, `ec 35`,
`ec 36`, `ec 3b`, `ec 3f`, `ec 40` and `ec 52` can never go out.
Other input reports are skipped within the usual time and report limits.

- The answer to `ec 82` starts with `ec 02`. The firmware name takes up to
  16 bytes at offset 2. It ends at the first zero or after byte 17.
- The answer to `ec b0` starts with `ec 30`. Byte 6 counts the addressable headers. On the five
  motherboard products, byte 31 counts LEDs including RGB headers. Byte
  33 counts RGB headers. Both are shown as they are.
  Only the addressable header count is known on older boards.

The test checks for Armoury Crate and ASUS Aura, including LightingService
and AuraService.

### MSI

Writes from another program damaged some MSI boards. This test only
gets feature report `52`. It sends no output report, sets no feature and
never requests the firmware version. It reads no serial number. For the
shared product, the report keeps the USB numbers and the name Windows gives.

Every product of vendor `1462` needs usage page `0001` and usage `0000`.
Product `0db0:0076` can also use page `ff00` and usage `0001`. The same
collection must list feature report `52` and a feature length of exactly
112, 162 or 185 bytes. Otherwise the test only describes what Windows
lists. The test checks for MSI Center, Mystic Light and Dragon Center.

The report number is byte 0. The report shows the known bytes once, then
the settings of each zone. Offsets below are decimal.

| Bytes | Zones and starting offsets | Save flag |
|---|---|---|
| 112 | JRGB1 1, JRAINBOW1 11, JCORSAIR 21, outer ring 31, onboard 41, onboard 1 to 6 at 51 to 101 | 111 |
| 162 | The same first five, onboard 1 to 10 at 51 to 141, JRGB2 151. Onboard 10 and JRAINBOW2 share byte 141. | 161 |
| 185 | JRGB1 1, JPIPE1 11, JPIPE2 21, JRAINBOW1 31, JRAINBOW2 42, JCORSAIR 53, outer ring 64, onboard 74, onboard 1 to 9 at 84 to 164, JRGB2 174 | 184 |

A zone has 10 bytes. Byte 0 is the effect (0 off, 1 one color, 2
breathing, otherwise the number). Bytes 1 to 3 and 5 to 7 give the two
colors in red, green, blue order. In byte 4, bits 0 and 1 give the speed,
bits 2 to 6 the brightness and bit 7 a flag. Byte 8 holds flags. Byte 9 is
unused. In the 185-byte answer the three zones at 31, 42 and 53 have
an extra byte for the count.

## What you see on each device

These changes take precedence over the earlier descriptions below. They
use the same devices, reads, and commands. The test can skip steps or
listen a second time. It keeps the same checks before every write and the
same way back after a stop.

- **Stream Deck.** Try the same key before any picture and after the
  first picture, even if it didn't show up. Both times the test clears
  old input first. It waits up to 20 seconds or 64 input reports. It
  stops listening as soon as it sees a press. If all the key bytes are
  zero, the test records a release and keeps listening. A release alone
  tells us what reached the test. The clock marks each try and each
  answer to the millisecond.
- **Input in the report.** This applies only to the key reports in those
  two steps. The Stream Deck XL is the only model with those steps so far.
  The reads that come before them still get only feature reports. The
  test keeps the keys of the input with the expected key header and key count.
  It counts the bytes after the keys and points out any nonzero value.
  The first copy of each distinct report gets a number. The same bytes get
  the same number on both tries. The file gives counts and times per try.
  The usual count of zeros at the end includes every last byte.
- **Gigabyte IT5711.** The first light test asks what lit up when the test
  tried all zones at once. For each of the 11 zones, answer while each
  color is on. The test tries red, green, and blue in that order. If
  nothing lit up at red, the test turns that zone off and moves on.
  Otherwise it keeps all 3 answers, even when a later color was missing.
  A swap describes the colors seen. The test never changes the stored
  order on the board.
- **Connections.** Choose the connected channels before the lights change.
  The Lian Li hub has 4. The NZXT controllers have 3 or 6. The ASRock
  board has up to 5 headers to choose from. Its built-in lights get their own
  steps. A blank answer or an out-of-range number repeats the question.
  `?` and `I don't know` try every channel that the existing device checks
  allow. The checks for empty channels and missing parts still apply.
  The choice lasts through a retry. Only a part the test touched can get
  its old setting back.
- **Razer.** The BlackWidow V4 (`1532:0287`) gets just the key lighting
  steps. Its list of allowed packets leaves out the two strips. The
  Basilisk V3 still gets its strip step. A missing entry for a model with
  strip steps gives one yes or no question before the first strip.
- **Report.** The test saves each line as it goes. After the last device
  or a stop, it puts a short summary of each device at the top and the
  results by step after the details. A part that stayed dark and an empty
  connector get different answers. Only the listed answers to the new
  choices go into the report. The descriptions of lights go through the
  same checks for names and device paths as the other answers.

### New and changed questions and messages

Type `stop` and press Enter at any question to end the test.
These are the words on the screen. The report uses the same questions.

**Stream Deck**

- Press the top-left key of the Stream Deck. Hold it for 2 seconds, then let go.
- Press the top-left key again. Hold it for 2 seconds, then let go.
- No key report came in within 20 seconds.
- Only a release came in.

**Gigabyte**

- What lit up when all zones were on at once? Type a few words or type none. Then press Enter.
- What color do you see on zone 4? Watch for 2 seconds before you answer.
- Type 1 for red, 2 for green, 3 for blue, 4 for another color, or 5 for nothing. Then press Enter.

The color question names the zone. The usual question about the location
follows blue for a zone that lit up.

**Lian Li, NZXT, and ASRock**

- Which channels have something connected? Choose from 1 to 4.
- Which channels have something connected? Choose from 1 to 3.
- Which channels have something connected? Choose from 1 to 6.
- Which headers have lights connected?
  1  RGB LED header 1
  2  RGB LED header 2
  3  Addressable header 1
  4  Addressable header 2
  5  Addressable header 3
- Type the numbers with spaces between them. You can also type all or none. If you don't know, type ? to try all of them. Then press Enter.

**Razer**

- Does your keyboard have light strips on the sides?
- Does your mouse have a light strip?
- Type y for yes or n for no, and press Enter.

The strip questions are for a model whose strips are unknown.
The test already knows the answer for both Razer models with color steps.

### Report wording

The report starts with **Summary**. Each device has its name and IDs.
**Results by step** is the heading for the longer list at the end.
The clock times below come from the fakes.

#### A run with five fake devices

```text
Summary
Razer BlackWidow V4 (1532:0287)
  the key lighting: the colors were right
Elgato Stream Deck XL (0fd9:006c)
  First try: only a release.
  Keys got darker: yes
  Keys got bright again: yes
  Red picture: row 1, column 1; upright: yes. After the first picture: key 1.
  Green picture: row 4, column 8; upright: yes.
  Logo came back: yes
NZXT RGB Controller (1e71:2012)
  channel 1: the colors were right
  channel 2: nothing connected
  channel 3: nothing connected
Lian Li UNI FAN SL controller (0cf2:a100)
  channel 1: the colors were right
  channel 2: the colors were right
  channel 3: nothing connected
  channel 4: nothing connected
Gigabyte lighting controller (048d:5711)
  All zones at once: one light near the memory
  zone 4: green, red, blue (red and green were swapped); place: near the memory
  Zones that stayed dark: 1, 2, 3, 5, 6, 7, 8, 9, 10, 11.

15:04:33.288 Input report 1, read input report 01 00 20 + 509 x 00
Input report 1 came in 4 times at 15:04:33.288, 15:04:33.438, 15:04:33.588, 15:04:33.738.
15:04:53.138 Only a release came in.
15:05:16.138 Input report 2, read input report 01 00 20 00 01 + 507 x 00
15:05:16.138 Seen: key 1 (row 1, column 1)
15:07:04.268 zone 4: takes its colors as green, red, blue; place: near the memory
```

#### Other possible lines

```text
Before the pictures: Press the top-left key of the Stream Deck. Hold it for 2 seconds, then let go.
After the first picture: Press the top-left key again. Hold it for 2 seconds, then let go.
One or more bytes after the keys were nonzero.
No key report came in within 20 seconds.
First try: no key report.
Red picture: no picture. After the first picture: only a release.
Input report 1
zone 4: blue, green, red (red and blue were swapped)
zone 4: red, blue, green (green and blue were swapped)
The test only read information about this device.
Lights skipped: the test only knows version 1.8 of this controller
All zones at once: nothing lit up
channel 1: nothing lit up. Second try: the colors were right
the left light strip: no light strips
Skipped because the test stopped to protect the cooler: channel 3.
Skipped because the device refused two commands in a row: zone 11.
Skipped because the answer was unexpected: the key lighting.
Skipped because RGB Fusion was running: zone 11.
Skipped because the test ended early: zone 11.
```

The test lists the colors in the order you saw them. It also names
each pair that changed places. A device with only reads says so.
An interrupted run keeps the answers already given.

## One program (2026-12-24)

`commander-devicetest.exe` replaces the device test that only read and the
write test. The file keeps its name, so existing links keep working. The
program is `screen/cmd/devicetest`, the test itself
`screen/internal/devicetest`.

- **One run, one report.** The tester chooses devices from the list. Every
  chosen device is read first, with the reads described below. Then the
  devices with steps of their own get them, and at the end there is one
  report and one page for a new issue.
- **Steps that change colors**, one part at a time, with a question after
  each part, for the devices of `devices.go`. What each may be sent, and what
  is never sent, is in the device's own file.
- **The Stream Deck XL** gets the six approved steps of the
  [write test](write-test.md#first-device-elgato-stream-deck-xl-0fd9006c)
  with the same commands and pictures. Different from the old program: a
  command the Stream Deck doesn't take gets one more try and then the next
  step, and only two of them in a row end the part.
- **Nothing that stays.** No command that saves colors on a device, and none
  that changes a fan or a pump. After each device the test says how the old
  lighting comes back. For the X570 AORUS MASTER (`048d:8297`) that is RGB
  Fusion or Commander: after its power was off, that board shows its own
  orange and has forgotten the colors (seen on 2026-12-24). For `048d:5711`
  the advice to switch off the power supply stays, not tested yet.
- **Not tried by us.** Only the steps of the X570 AORUS MASTER were seen
  working by us. The start of the test, the README and the site say that the
  other commands come from public source and weren't tried on those devices.
- **Names.** Windows calls every receiver of Logitech "USB Receiver". The
  list says "Logitech receiver", because nothing is sent before the tester
  chose. Once the reads gave the name of the one device behind it, the rest
  of the test, the summary and the issue use that name.
- **Texts**: `text.go`. They replace the tables of texts below.
- **`-dry`** shows every step and packet without opening a device.

## Intent

Commander supports what we can measure on our own devices. The aim is for
people with other devices to run a test that collects what is needed to add
their device, starting with Logitech mice: the G703 work showed that such a
mouse describes most of itself, and that writing to one that was never
measured is a gamble. Later the same program serves our own Mountain devices
and the automation of Commander's own hands-on tests.

## Goals

- One program, `commander-devicetest.exe`: no installation, nothing else
  touched, Windows only.
- It lists the connected devices, lets the tester pick one, reads it, shows
  the report, saves it as a file next to the program, and offers to open the
  page for a new issue on the project's GitHub repository, where the tester
  attaches the file.
- A Logitech HID++ device (a mouse on its receiver or on its cable) is read
  as far as it describes itself: protocol, features, name and type, onboard
  profiles with their memory, buttons, DPI, report rate, lighting, battery.
- Any other device: only what Windows already knows about its HID
  collections (usage pages, usages, report ids and sizes). Nothing is sent
  to it.

## Non-goals

- Writing anything to any device. Changing a mode (onboard or host) is a
  write and is not done either.
- USB captures, and anything else that could hold key presses.
- Vendor-specific reads that need a write first (the KB7's tables are read
  after a selector write): left out of this version.
- Sending the report automatically. Later idea, recorded: open the browser
  with the issue already filled in, so the tester only presses Submit.

## Anti-goals

- A report with anything personal in it: no serial numbers (not from
  Windows, not HID++ feature 0x0003), no device instance paths that carry
  them, no user or computer names, no key presses.
- A request to a device that is not on the list of reads below.

## Approaches

1. **A separate small program** (chosen): one file to
   double-click, a plain text window, nothing installed.
2. A page in Commander: nicer to look at, but the tester installs all of
   Commander, which also starts using a KB7 if there is one.
3. A command of the existing command-line tools (`g703 measure`): quickest
   to build, too technical for most users.

## Design

### What it sends to a Logitech device

Only these HID++ 2.0 requests, all of them reads (sources: libratbag and
Solaar, as named in docs/G703.md); the program refuses any other request,
and a test pins the list:

| Feature | Functions |
|---|---|
| `0x0000` root | 0 (feature index), 1 (protocol version, ping) |
| `0x0001` feature set | 0 (count), 1 (feature id by index) |
| `0x0005` device name and type | 0 (length), 1 (name part), 2 (type) |
| `0x1000` battery level, `0x1001` battery voltage | 0 |
| `0x1004` unified battery | 0 (capabilities), 1 (status) |
| `0x1b04` reprogrammable controls | 0 (count), 1 (control info) |
| `0x2201` adjustable DPI | 0 (sensor count), 1 (DPI list), 2 (current DPI) |
| `0x8060` report rate | 0 (rate list), 1 (current rate) |
| `0x8070` color LED effects | 0 (info) and the zone info function as libratbag names it; the implementation checks the number there |
| `0x8071` RGB effects | 0 (info of the device, each zone and each effect), as read on the G703 on 2026-12-01 |
| `0x8100` onboard profiles | 0 (description), 2 (mode), 4 (current profile), 5 (memory read: the directory sector, then every sector it lists) |

On a receiver, device indexes 1 to 6 are asked to answer the ping; each that
answers is read as above. A device on its cable is index `0xff`.

### What it reads of any other device

The HID collections Windows reports (vendor and product id, product name,
usage page and usage, the input, output and feature report ids with their
lengths), from data Windows keeps; nothing is sent to the device.

### The report

A text file `devicetest-<vendor>-<product>-<date>.txt` next to the program:
the program's version, Windows version, the device's ids and name, then
every request with its raw answer and how long it took, then a short
summary of what the answers mean where the program knows. The same text is
shown before anything else happens with it.

### The issue page

After the report, the program asks whether to open
`https://github.com/Bananenbaas/commander/issues/new` with a title filled in
("Device test: <name> (<vendor>:<product>)") and a short body that asks to
attach the file. Nothing else leaves the computer.

### Texts (approved)

| When | Text |
|---|---|
| Start | Commander device test |
| Start | This reads what a device says about itself and saves it in a file. It writes nothing to the device. |
| No device found | No devices found. Plug in the device and start the test again. |
| The list | Connected devices: |
| One line of the list | 3. G703 LIGHTSPEED (046d:c090) |
| Question | Which device do you want to test? Type its number and press Enter. |
| Not a number on the list | Type a number from 1 to 9. |
| While reading | Reading the G703 LIGHTSPEED. Do not unplug it. |
| Logitech device that does not answer | The device did not answer. Switch it on, and close Logitech G HUB if it is running. |
| Done | The report is below. It is saved as devicetest-046d-c090-2026-12-01.txt next to this program. |
| Question | Open the page to report it on GitHub? You attach the file there. Type y or n and press Enter. |
| End | Press Enter to close. |
| Could not save | Could not save the report. It is shown above; copy it from there. |

## Open for the implementation

Where the code lives (a new `screen/cmd/devicetest` using `internal/hidpp`
and `internal/device`), names, the tests (a fake transport that records
every request, and a test that nothing outside the table is sent), and how
the HID collections are listed on Windows.

## Razer devices (approved on 2026-12-02)

Built on 2026-12-02 (`razer.go`, `razer_products.go`, now in
`screen/internal/deviceread`), tested against fakes only; not yet run on a
real device.

Razer has published no USB protocol; its Chroma SDK talks to Razer's own
Windows service. OpenRazer (github.com/openrazer/openrazer, GPL-2.0-or-later)
describes the protocol of about 125 keyboards and 120 mice, taken by its
authors from USB captures of Razer's software, as this project does. It is
the source for this part and is named in the docs and the code.

- A device with vendor id `1532` whose product id OpenRazer lists is read
  through its 90-byte feature report (report id 0; status, transaction id,
  remaining packets, protocol type, data size, command class, command id,
  80 argument bytes, a CRC that is the XOR of bytes 2 to 87). The interface
  and the transaction id per product come from OpenRazer's tables; the wait
  between the request and the answer as OpenRazer has it (600 us for
  keyboards and mice, longer for receivers).
- Only these reads (class, id): firmware version (00, 81), device mode
  (00, 84), keyboard layout (00, 86), polling rate (00, 85) and the newer
  one (00, C0), DPI (04, 85), DPI stages (04, 86), battery (07, 80),
  charging (07, 84), idle time (07, 83), low battery threshold (07, 81), LED
  brightness (03, 83) and matrix brightness (0F, 84) for the LED ids
  OpenRazer names for that product. The program refuses anything else, and a
  test pins the list.
- Never: the serial number (00, 82), any command whose id has bit 7 clear
  (all of them change something), pairing commands.
- A Razer product id OpenRazer does not list gets only the Windows part,
  like any other device: nothing is sent to it.

One more text, approved:

| When | Text |
|---|---|
| A Razer device that does not answer | The device did not answer. Switch it on, and close Razer Synapse if it is running. |

## Several devices in one run (2026-12-03)

Decided on 2026-12-03, approved with the texts below. This section replaces
what the parts above say about picking one device, showing the report in
the window, the file name and the issue page.

### Why

The released test read one device per run and saved one file per device:
reading several devices meant starting it again for each, and left a row of
files. The page for a new issue already said "Device test report attached."
while nothing said how to attach the file, so issues arrived without it.

### Behavior

- The list stays as it is. The question takes one number, several numbers
  with spaces between them (`1 3 5`), or `all` (any case, spaces around it
  ignored). Commas count as spaces (`1, 3`), as many people write a list
  that way. A number given twice counts once, and the devices are read in
  the order of the list. Anything else gets the wrong-input text and the
  question again; the end of the input ends the program.
- Every device chosen is read, one after the other, into one report file.
  The header (the program's version, the Windows version and the date) is
  at the top once; then, per device, its part: exactly what one device's
  report held before, from the line `Device <label>` to its summary. A
  device that does not answer gets the no-answer note in its part, and the
  run goes on with the next device. What is sent to each device is
  unchanged.
- The report is no longer shown in the window. Per device there is the
  reading line, then one line with the device's label and either `read.`
  or the no-answer text for its kind.
- The file is `devicetest-<yyyy-mm-dd>-<hhmm>.txt` next to the program, for
  one device or more.
- One issue for the whole run. The title is `Device test: <label>` for one
  device, else the count and the device names (no ids):
  `Device test: 5 devices (G703 LIGHTSPEED, Stream Deck XL, ...)`. The body
  is `Drag the report file here: <file name>`, an empty line, `Devices:`
  and one line per device with its label. The whole address stays under
  2000 characters.
- After y, the issue page opens as before, and Windows Explorer opens on
  the program's folder with the report selected, so the file can be
  dragged onto the page.

### Texts (approved)

| Place | Text |
|---|---|
| Question | Which devices do you want to test? Type their numbers with spaces between them (for example 1 3 5), or all, and press Enter. |
| Wrong input | Type numbers from 1 to 9 with spaces between them, or all. |
| While reading | Reading device 2 of 5: the G703 LIGHTSPEED. Do not unplug it. |
| Done | The report of 5 devices is saved as devicetest-2026-12-03-2150.txt next to this program. |
| Issue question | Open the page to report it on GitHub? Type y or n and press Enter. |
| After y | The folder with the report is open. Drag the file into the box on the GitHub page, then press Submit. |
| Issue title | Device test: 5 devices (G703 LIGHTSPEED, Stream Deck XL, ...) |
| Issue body | Drag the report file here: devicetest-2026-12-03-2150.txt, then an empty line, then "Devices:" and the list |

The other texts above stay as they are.

### As built

Built on 2026-12-03 in `screen/cmd/devicetest`, tested against fakes only.
This window is gone since 2026-12-24.

- The line after each device is `<label>: read.` or `<label>: ` followed by
  the no-answer text, for example
  `G703 LIGHTSPEED (046d:c090): read.`. The reading lines and these lines
  follow each other without empty lines.
- With one device the texts read `Reading device 1 of 1: the ...` and
  `The report of 1 device is saved as ... next to this program.`
- In the file, an empty line separates the header and each device's part.
- Two runs in the same minute give the same file name; the second replaces
  the first.
- To keep the address under 2000 characters, the names in the title are cut
  first, from the end, with `, ...`, down to one name; only when that is not
  enough is the list in the body cut too, ending in a line `...`.
- Explorer is started as `explorer.exe /select,"<full path>"`. When the
  browser does not open, the address is shown to copy, as before; when the
  folder does not open, the full path of the report is shown instead of
  the after-y text.
- When the report cannot be saved, the whole report is shown in the window
  with the could-not-save text, as before.
- When Windows names every collection of a device with a generic word
  ("HID Device", "HID-apparaat"), the list, the report and the issue title
  use the name of `known.go` (vendor and product ids we measured or saw in
  device test issues), else for a Razer product OpenRazer's name from
  `razer_products.go`. A name from Windows wins, unless `SaysNothing` knows
  it as one that tells nobody what the device is.

## Stream Deck and Kraken reads (2026-12-03)

Approved on 2026-12-03 with the texts below. Built the same day
(`streamdeck.go`, `kraken.go`, now in `screen/internal/deviceread`), tested
against fakes only; not yet run on a real device.

### Why

Reports of an Elgato Stream Deck XL and of NZXT Krakens with a screen came
in through the device test, with only what Windows knows of them. Both have
a described protocol: Elgato documents its own, and the Kraken's is in the
Linux kernel and in liquidctl. A few reads on the real device show whether
those descriptions are right for it (the layout of the answers, and for the
Kraken which of two places holds the firmware version, and whether it
answers at all without its start messages), which is what adding the device
to Commander needs first.

### Sources and licenses

| Source | License | Used for |
|---|---|---|
| Elgato's HID documentation (docs.elgato.com/streamdeck/hid: General Reference and the Stream Deck XL page) | Vendor documentation, all rights reserved | Its facts: the report ids and the layout of the answers |
| python-elgato-streamdeck (github.com/abcminiuser/python-elgato-streamdeck), node-elgato-stream-deck (github.com/Julusian/node-elgato-stream-deck), muesli/streamdeck (github.com/muesli/streamdeck) | Permissive (MIT; the first one's license file is an HPND-style text) | Confirmation only: all three read report 05 with 32 bytes and take the version from byte 6 |
| Linux `drivers/hwmon/nzxt-kraken3.c` and its page docs.kernel.org/hwmon/nzxt-kraken3.html | GPL-2.0-or-later | The requests, the places of the values, the start messages and what they set |
| liquidctl (github.com/liquidctl/liquidctl): `docs/developer/protocol/nzxt_x3-z3-2023.md` and `liquidctl/driver/kraken3.py` | GPL-3.0-or-later | Its facts only (the bytes of the requests, the places of the values, the limit of 12 reports); none of its code is copied, as GPL-3.0-or-later code cannot go into this GPL-2.0-or-later project |

### Stream Deck XL (`0fd9:006c`)

A read is a get feature report (`HidD_GetFeature`) of 32 bytes: the report
id at byte 0, then zeros; the answer comes back in the same buffer. A get
feature report carries no command byte, so there is nothing in it that
could select an action.

| Report id | What | Answer, as Elgato's General Reference lays it out |
|---|---|---|
| `05` | Firmware AP2, the main firmware | 1: data length; 2 to 5: checksum; 6 to 13: the version, 8 ASCII bytes |
| `04` | Firmware LD | The same |
| `07` | Firmware AP1 | The same |
| `08` | Unit information | 1: key rows; 2: key columns; 3 and 4: key width; 5 and 6: key height (little endian) |
| `0a` | Sleep after | 2 to 5: idle seconds, a signed 32-bit number, little endian |

- The reads go to the first collection with a feature report of 32 bytes
  that lists one of these ids. A read is sent only if Windows lists its
  report id among the feature reports of that collection; one that is not
  listed is written as not offered, and not sent. Windows refuses a get
  feature report for an id the device does not declare anyway; this way the
  report says so.
- Never: report `06` (the unit serial number), refused by name; report `03`
  in any direction (every command that changes the device is a set feature
  report with id `03`, and what a get on it does is not documented); output
  report `02` (the key images); any set feature report; reading input
  reports (key presses). The session that reads a Stream Deck has only the
  get half of the collection, so it has no way to set or write anything.
- The answers are shown whole: by Elgato's documentation none of the five
  holds a serial number.
- Another Elgato product gets only the Windows part.

### Kraken with a screen (`1e71:3012` Elite V2, `1e71:300c` Elite 2023, `1e71:300e` Kraken 2023)

A request is an output report: the report id, the second byte of the
request, then zeros up to the length Windows lists for the collection.
Its answer is an input report whose id is one higher and whose second byte
is the same. The first version asked for 64 bytes on every Kraken; on
Windows the Elite V2 has output reports of 512 bytes (liquidctl issue 868,
OpenRGB issue 5950), so it got nothing sent until 2026-12-24. The Linux driver
handles all three products as one kind.

| Request | Answer | What | Places in the answer |
|---|---|---|---|
| `10 01` | `11 01` | Firmware version | 17, 18, 19 (Linux driver and liquidctl's driver); liquidctl's protocol note says 3, 4, 5. Both are shown as they are, so the first real report settles it |
| `74 01` | `75 01` | Status | 15 and 16: liquid temperature, whole degrees and tenths; 17 and 18: pump rpm, little endian; 19: pump duty; 23 and 24: fan rpm; 25: fan duty. `ff ff` at 15 and 16 is a reading the Linux driver does not take, and is named as not valid |
| `30 01` | `31 01` | Screen | 24: brightness; 26: orientation in quarter turns. liquidctl sends it as a read; `30 02` is the write and is refused |

- The requests go to the first collection with output and input reports of
  64 bytes or more that lists the output report of one of the requests and the input
  report of its answer. A request is sent only if Windows lists both for
  that collection, else it is written as not offered, and not sent.
- Before each request the input reports that are queued are dropped
  (`HidD_FlushQueue`, which sends nothing). Then up to 12 input reports are
  read, within two seconds in all, until the answer arrives; other reports
  are passed over and shown by their first two bytes only. A request is sent
  once. No answer is a normal outcome, written as such.
- Never: the start messages `70 02 01 b8 01` and `70 01`, which the Linux
  driver and liquidctl send before any read. The first sets the interval of
  the status reports, so it is a write; what the second does is not
  documented. Whether a Kraken answers the reads without them is not
  documented either: the test shows it, and says so when it does not.
  Never `72` (pump and fan duty: cooling), `20 03` (lighting information,
  whose answer holds serial bytes), any lighting report (`22`, `26`, `28`,
  `2a`), any screen write (`36`, `38`, `30 02`), and any feature report: the
  Kraken's collection is opened for output and input reports only. These
  report ids are refused by name; beyond that, anything that is not exactly
  one of the three requests followed by zeros is refused.
- Privacy: no source names a serial number in these answers, and none rules
  it out. Of each answer the report shows only the bytes the summary uses
  (the first two, by which the answer is recognized; for the firmware 3 to 5
  and 17 to 19; for the status 15 to 19 and 23 to 25; for the screen 24 and
  26). Every other byte is written as `..`, and a line of the report says
  so.
- Another NZXT product gets only the Windows part.

### Texts (approved)

| Where | Text |
|---|---|
| Stream Deck section heading | Stream Deck requests (the protocol as Elgato's HID documentation describes it), with the raw answer and the time each took |
| Stream Deck summary | firmware (05): 1.01.000 |
| Stream Deck summary | firmware LD (04): 0.01.007 |
| Stream Deck summary | firmware AP1 (07): 1.00.004 |
| Stream Deck summary | layout (08): 4 rows, 8 columns, keys 96 x 96 pixels |
| Stream Deck summary | sleep after (0a): 600 s |
| Kraken section heading | Kraken requests (the protocol as the Linux nzxt-kraken3 driver and liquidctl's protocol notes describe it), with the answer and the time each took |
| Kraken summary | firmware (10 01): bytes 17-19 read as 2.1.0, bytes 3-5 read as 0.0.0 |
| Kraken summary | status (74 01): liquid 31.2 °C, pump 2100 rpm at 60 %, fan 900 rpm at 40 % |
| Kraken without an answer | The Kraken did not answer the reads. It may need a start message first, which this test does not send because it changes a setting. |
| Both summaries | serial number: not read |

### As built

- New in `internal/device`: `OpenInOut`, one collection opened for writing
  output reports and reading input reports, with `Flush`
  (`HidD_FlushQueue`), a write bounded at one second and a read with a
  timeout. It keeps no read outstanding in the background. The Stream Deck
  uses the existing `OpenFeature` and only its get half.
- The lines of the two firmware versions that the approved texts left open
  are `firmware LD (04): ...` and `firmware AP1 (07): ...`.
- The screen read is built in, with the summary line
  `screen (30 01): brightness 80 %, orientation 90 degrees` (`orientation
  code 09` for a value past three quarter turns).
- Other summary lines: `<read>: not offered by the device, not sent`,
  `<read>: no answer`, `status (74 01): no valid reading (liquid temperature
  bytes ff ff)`, `<read>: an answer of 19 bytes, too short to read`, and for
  a version without printable text `no text in the answer`. A byte of a
  version text that is not a printable ASCII character is shown as `?`.
- The Kraken section starts with the line `Of each answer only the bytes
  the summary uses are shown; every other byte is written as .. so that no
  serial number can end up in this report.`
- The refusal of the Stream Deck's serial number is in the request lines
  too: `feature report 06 refused, not sent: not on the device test's list
  of reads`.
- In the window, a Kraken that answered none of the requests gets the
  approved sentence after its label. A Stream Deck that answered none of the
  reads that were sent, and a device of either kind whose collection could
  not be opened, gets `The device did not answer.` without advice: nothing
  is known yet about what keeps one from answering. A device with no fitting
  collection, or none of the report ids, got nothing sent and counts as
  read.
- Tests (`streamdeck_test.go`, `kraken_test.go`): the exact bytes of every
  read; every one of the 256 feature report ids and every one of the 65536
  two-byte requests tried against a collection that lists them all, of which
  only the five and the three reach the fake; the forbidden requests by
  name; the masked bytes; ids that Windows does not list; no answer; and the
  Kraken fake itself fails any test in which something other than the three
  requests is written.
