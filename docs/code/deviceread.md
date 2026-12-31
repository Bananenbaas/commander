# deviceread

What each kind of device is sent, and what is never sent, is in
[`../design/device-test.md`](../design/device-test.md).

## Logitech

- `hidppReplies` says per function how many bytes of its answer are known and
  which parameters the device repeats.
- The profile memory comes in per 16 bytes, but goes into the report per sector,
  after its checksum was right (`sectorRule`). `knownProfiles` has the formats of
  which the test knows where the names and keys are. It doesn't read the memory
  of any other. A new format needs a look at those places before it goes in there.
- `allowlist` has no function 0 of feature `1004` (the capabilities): neither
  libratbag nor Solaar sends it, so nothing shows that it only reads.

## Answers

- Every answer goes through a rule of `internal/answer`: see
  [`answer.md`](answer.md). Nothing else may read a device; a test of that
  package looks for it.
- `Access.Stop` is asked before each request. A new reader has to ask it too; a
  test tries it on every example. After it said yes once, `Requests` gives only
  `Stopped`, because lines made from half of the answers could be wrong.
- `readers` has every kind of device this package reads, each with examples. The
  device test gives those examples answers full of text and looks for the text.
- `RazerRule` is also the rule of the color test. `razerMeans` says per command
  where its value is. A device that is busy gets no second request, because the
  number of requests was agreed.

## Razer

- `razerProducts` lists a read only when OpenRazer makes the attribute that
  sends it for that product, with the same transaction id. `Name` is OpenRazer's
  `USB_DEVICE_ID_RAZER_` constant without that part. `Interface` is OpenRazer's
  `report_index`.
- Left out of `razerProducts`, because OpenRazer uses a command for it that is
  not in `razerAllowlist`: the brightness of laptops (`0e 84`), the DPI of mice
  that use `04 81`, and the brightness of a dock (`07 82`).
- Also left out: charging for mice on AA batteries, where OpenRazer answers
  without asking the device, and the Orochi 2011 and both DeathAdder 3.5G, from
  which OpenRazer reads nothing that is in the list.
- The Huntsman V3 Pro TKL has varstore `01` for its brightness. OpenRazer uses
  the active profile and asks for it with `05 84`, which is not in the list. `01`
  is what it uses when it doesn't know the profile.

## Names

- `SaysNothing` tells which names of Windows get a name of `knownNames`, or a
  question. `NoGamingDevice` tells what stays off the list.

- `knownNames`: the ids of the KB7, the DisplayPad, the receiver and the G703
  were read from our own devices. The others come from reports of the device
  test.
