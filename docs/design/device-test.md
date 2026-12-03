# The device test

Status: approach, contents and texts approved on 2026-12-01.
Built on 2026-12-02 (`screen/cmd/devicetest`), tested against fakes only;
not yet run on a real device. `0x1004` function 0 is left out: neither
libratbag nor Solaar sends it, so that it only reads is not established.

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
   to build, too technical for most players.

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
| `0x8070` colour LED effects | 0 (info) and the zone info function as libratbag names it; the implementation checks the number there |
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

Built on 2026-12-02 (`razer.go`, `razer_products.go` in
`screen/cmd/devicetest`), tested against fakes only; not yet run on a real
device.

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

### Behaviour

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
  `razer_products.go`; a name from Windows always wins.
