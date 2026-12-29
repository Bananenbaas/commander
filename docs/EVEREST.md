# Mountain Everest Max

Commander uses the state query, temporary lighting, and the media dock's
settings, clock, and PC values. These notes describe our USB captures
of firmware 57. All numbers in the reports below are hexadecimal. Offsets
start at zero in the 64 bytes after report ID `00`.

## Connection

USB `3282:0001`, interface 3 (`mi_03`), usage page `ff00`, usage `0001`.
Input, output and feature lengths are each 65 bytes with the ID. Commander
uses output and input only. It never sends a feature report.

## Parts

Send `11 14` with zeros to the end. The answer starts with `11 14` and
byte 3 is zero. Byte 4 gives the media dock and byte 20 the number pad.
For each, `00` means not attached, `01` right and `02` left. Other values
mean the side is unknown.

An answer usually comes in a few milliseconds. Skip other reports, which
start with `01` through `0a`. We saw up to nine of them every 65 ms.
On attachment or removal an unsolicited `01` report has bit `80` set in
byte 40. It clears about 1 ms later. Commander checks the parts shortly
after the signal and every five seconds, or every second while the media dock
is attached and has saved settings.

## Temporary lighting

The header is `14 2c EE 00 SS BB TT`. Brightness BB is a percentage from
0 to 100. SS is the speed. All unused bytes are zero. The answer starts
with the same bytes and came within 10 ms. Allow 500 ms for each answer,
including the parts query. Repeat lighting once after a timeout. Two missed
answers mean the keyboard is not responding. Lighting writes are at least
100 ms apart.

| Effect | EE | SS |
| --- | --- | --- |
| One color | 00 | ff |
| Breathing | 01 | 00 to 04 |
| Reactive | 03 | 00 to 05 |
| Wave | 04 | 06 to 0a |
| Yeti | 06 | 00 to 0a |
| Tornado | 07 | 06 to 0a |
| Matrix | 09 | 00 to 14 |
| Off | 0c | ff |

- One color uses `14 2c 00 00 ff BB 00 ff ff R G B`.
- Breathing uses `14 2c 01 00 SS BB TT ff ff R G B R2 G2 B2`. TT is
  `00` for one color with the second color zero, `10` for two colors,
  or `02` for rainbow with both colors zero.
- Reactive, Matrix and Yeti use
  `14 2c EE 00 SS BB 00 ff ff R G B 00 00 00 00 00 00 R2 G2 B2`.
  The second color starts at byte 18.
- Off uses `14 2c 0c 00 ff 4b ff ff ff`.

Wave and Tornado start with `14 2c EE 00 SS BB TT DD CC NN`.
DD takes `00 02 04 06` for Wave and `09 0a` for Tornado.
A point is a position in percent followed by red, green and blue.
A and B below each stand for three color bytes.

| Colors | TT CC NN | Bytes after NN |
| --- | --- | --- |
| Rainbow | 02 02 00 | ff 00 00 00 ff |
| One | 00 00 01 | 64 A ff |
| Two | 00 02 04 | 19 A 32 B 4b A 64 B |

The last `ff` was seen after one point and was absent after four.
Two colors are for Wave only.

Wave moves to the right with DD `00`, down with `02`, to the left with
`04` and up with `06`. Tornado turns clockwise with `09`.

A low speed value is fast. The keyboard's own color reports gave the time
for one turn: Wave 0.54 s at `06`, 0.89 s at `08`, 1.35 s at `09` and
2.7 s at `0a`; Tornado 0.54 s at `06` and 0.94 s at `08`. Base Camp sent
Tornado only `06` and `08`; OpenRGB uses the same five values as for Wave.
The steps are in `screen/internal/everest/proto.go`.

The lighting command works by itself: without `14 00` before it and
without `13 55` after it. After a replug the keyboard shows the lighting
stored in it.

## The media dock's settings

The state answer also holds the settings of the media dock. Tags: *seen* is
in a capture of Base Camp, *not checked* still has to be seen on the dock with
Commander's own packets.

| Byte | Meaning |
| --- | --- |
| 5 | Menus that are on, one bit each: 01 Clock, 02 Profile, 04 Lighting mode, 08 Volume, 10 Brightness, 20 PC Info, 40 APM counter, 80 Custom mode (seen) |
| 6 | What the dial has open. High half: the menu, 1 to 7 in the order of byte 5. Low half: the line in that menu (seen) |
| 7 to 9 | Menu color, red, green, blue (seen) |
| 10 | Bit 01 screensaver on, bit 02 turn the screen off. High half, what the screensaver shows: 0 picture, 1 clock, 3 stopwatch, 4 timer, 7 volume, 8 brightness, 9 CPU, a GPU, b disk, c internet, d memory, e APM counter (seen) |
| 11 and 12 | Seconds to the screensaver, low byte first (seen up to 60, the second byte always 00) |
| 13 and 14 | Seconds to turning the screen off, low byte first (as above) |

When Base Camp chose another screensaver, the dial opened it and byte 6 followed:
clock `14`, stopwatch `16`, timer `17`, volume `41`, brightness `51`, CPU `61`,
GPU `62`, disk `63`, internet `64`, memory `65`, APM counter `71`. What byte 6 holds
once the screensaver starts by itself is not checked. `71` came while the APM
counter was off. All other menus were on, so it is not checked whether a menu
that is off still counts in the high half.

To write, send the answer just read with byte 3 = `01` and only bytes 5 and 7 to 14
changed. The keyboard repeats the report with byte 3 = `01`, in up to about 800 ms.
Base Camp sent byte 20 as `00` in some writes and as `02` in others, both with the
number pad detached, and always sent byte 6 as `00`, also while a menu was open.
Commander sends both back as read. On the dock this worked, also with a menu open:
a new menu color was there at once, everything else stayed, and the color was
still there after a replug. So the dock stores the settings. Commander writes
them once for a save, and once for a connection or when the dock is attached,
only when the dock differs.

The screensaver doesn't start while a value of PC Info is open. From the main
menu it does.

## The media dock's clock and values

- Clock: `11 84 00 01 00 00 MM DD hh mm ss AA BB`, each a plain number. AA BB went
  from `00 00` to `01 00`, `01 01`, and `00 01` while the clock was changed in
  Base Camp, and `00 01` was analog. So AA and BB can be two settings of their own.
  Commander sends `01 00` for digital, which shows the time and the date, and
  `00 01` for analog. The dock shows a new form the next time its clock opens.
- PC values: `11 81 KK 00 VV`, once a second while the dock shows them. KK is 00 CPU,
  01 GPU, 02 disk, 03 internet, 04 memory. VV is a percentage. Base Camp sent only 00
  and 01 for disk and 00 for internet, so their unit is not checked. Commander sends
  how busy the disks are, and the share of the fastest connection's speed in use.
- Volume: `11 83 00 00 VV` in percent. Base Camp sent it once, when the dock opened
  its volume. Commander sends it then and when it changes.
- The keyboard repeats a clock report after 64 to 85 ms and a PC value after 2 ms.
  Commander doesn't wait for it. A CPU value of 50 percent showed at once. Base Camp
  sent `11 80 00 00 01` and an empty `11 84` before a clock, and an empty `11 81`
  around the first values. Commander sends neither.

## Commands Commander refuses

- `13` stores in keyboard memory. `14 00` switches or changes a stored profile.
- `11 80`, `11 14` with byte 3 = `01` that changes any other byte than 5 and 7 to 14
  of the answer just read, and anything starting with `aa 55` are refused.
- The transport checks the full report before each write. Lighting goes out
  again after connection, wake and a change of parts. It is never stored
  in the keyboard.
