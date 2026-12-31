# Logitech

Only the lock is here: `crates/hid/src/makers/logitech.rs`, the rule of Logitech. No program uses
it. There is no model of a Logitech device and no crate that makes packets for one, so
`commander-devices` and the tester open and send nothing.

The G703 LIGHTSPEED stays with the Go code. A test in `standards` fails when a model file or a file
about Logitech names its number or that of its receiver.

## Why a rule with a memory

Logitech's devices speak HID++. A packet names a function by the place of its feature in a list,
and each device has its own list. So the same bytes can ask for the battery on one device and
change a setting on another. A table of bytes can't tell the two apart.

So the brand names the feature with `Packet::named`, and leaves three things zero:

| Byte | What | Who fills it in |
|---|---|---|
| 1 | the address: `ff` on a cable, `01` behind a receiver | the rule |
| 2 | the place of the feature | the rule, after two answers agreed |
| 3, low half | the number of the program | the rule, see below |

The number of the program is ours to choose, and the device only repeats it. A question to the root
has another one for each feature: `5` for `0001`, `4` for `0003` and `3` for `1004`. The answer
doesn't say which feature it is about, so without that a late answer about one feature could count
for another. The list gets `6`, and the firmware and the battery get `5`.

A packet that has one of these itself is refused, and so is one without a name. Behind a receiver
only slot 1 is open, as nobody saw a device in another one.

## What is open

All are long reports of 20 bytes, and all only ask.

| Feature | Function | Parameters |
|---|---|---|
| `0000` root | 0, where is a feature | `0001`, `0003` or `1004`, then zeros |
| `0001` list of features | 1, what is at a place | zeros. The rule fills in the place that the root just gave |
| `0003` firmware | 1, one part | `00`, `01` or `02`, then zeros |
| `1004` battery | 1, how full it is | zeros |

## When a place counts

1. The root says that the list, `0001`, is at place 1. Anything else ends it.
2. The root says at which place the wanted feature is, with its type and version.
3. The list says that this feature is at that place, with the same type and version.
4. No other answer with a number from 3 to 6 came in between.
5. The last answer to a question of ours is less than 2 seconds old.

An answer has to repeat the first four bytes of the question, and counts once. After an answer with
a number from 3 to 6 that isn't ours, an error report with one of those numbers, two answers that
don't agree, an error of the port, a `look`, or an opening, every place is forgotten. Then only the
root is open.

The 2 seconds are there because nothing says that the device in a slot is still the same one, or
that G HUB came and went between two questions. They start at the answer, so a slow device doesn't
lose its places. A battery that is asked for every few minutes starts at the root each time.

A device that says it is busy does that with an error report too. So after "busy" the questions
start over at the root.

## What is left

In these cases our function 1 can still reach another feature:

- Another program uses 6 and also our number for that feature, asks both ways in the same moment,
  and asks about features with the same type and version.
- Another program uses our number for that feature, and the device answers our own questions in
  another order than we asked them. Then a late answer of the list can fit the wrong place.
- Another device takes the slot less than 2 seconds after an answer of the first one.

The worst feature known is `8100`, where function 1 sets the mode of a mouse. That isn't stored.
All three are unlikely, and it isn't proven that they can't happen. While G HUB runs nothing is
asked at all.

That a function only reads can't be seen from its bytes. It comes from the sources below.

## Sources

| What | Source |
|---|---|
| The form of a report, errors, `0000` and `0001` | [`docs/G703.md`](../../G703.md), which has them from libratbag, https://github.com/libratbag/libratbag, MIT |
| `0003` function 1 | Solaar, `get_firmware` in `lib/logitech_receiver/hidpp20.py` |
| `1004` function 1 | Solaar, `get_battery_unified` and `decipher_battery_unified` in the same file |
| The states of `1004` | Solaar, `BatteryStatus` and `Battery.charging` in `lib/logitech_receiver/common.py` |
| The answers | the two recordings of Logitech in [`recordings/`](../../../recordings/README.md) |

Solaar is at https://github.com/pwr-Solaar/Solaar, GPL-2.0-or-later. It was read at commit
`74181125fe9ff925223bf8ff3fde45c497dd9118`. Facts were taken from it, and no code.

**Both functions only read, as far as Solaar shows.** `get_firmware` asks `0003` function 0 for the
number of parts, and then function 1 with the number of each part. It calls that "Reads a device's
firmware info". `get_battery_unified` asks `1004` function 1 without parameters. Both give the
answer back to be shown, and send nothing after it. Solaar uses neither function to change
something. This is how a program uses them, and not a promise of Logitech.

**An answer of `0003` function 1**: the type of the part is the low half of the first byte. 0 is the
main firmware and 1 the bootloader. Then come three letters, the version in two bytes, and a build
number in two bytes, each written in hexadecimal.

**An answer of `1004` function 1**: the charge in percent, the level, and the state. The level is 8
for full, 4 for good, 2 for low and 1 for critical.

| State | Solaar's name | Solaar counts it as charging |
|---|---|---|
| 0 | discharging | no |
| 1 | recharging | yes |
| 2 | almost full | yes |
| 3 | full | yes |
| 4 | slow recharge | yes |
| 5 | invalid battery | no |
| 6 | thermal error | no |

Only 0 was seen in the recordings here. At 0 percent Solaar shows the level in place of the charge.

## What nobody knows

- What a receiver answers for a device that is off or asleep. An error of HID++ 1.0 is a short
  report, which comes in on another collection than the one that is opened.
- Whether a device or a receiver ever answers in another order than it was asked.
- Which numbers G HUB uses for itself. The answers to another program in the recordings have 1.
- Nothing here has touched a real device.
