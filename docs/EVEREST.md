# Mountain Everest Max

Commander uses two temporary commands. These notes describe our USB capture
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
after the signal and every five seconds.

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
| Tornado | 07 | 06 to 08 |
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
The order of directions and which speed is slow are still to be checked
on the keyboard. The provisional mapping is in `screen/internal/everest/proto.go`.

## Commands Commander refuses

- `13` stores in keyboard memory. `14 00` switches or changes a stored profile.
- `11 80`, `11 14` with a nonzero byte 3, and anything starting with `aa 55`
  are outside the two measured requests.
- The transport checks the full report before each write. Lighting goes out
  again after connection, wake and a change of parts. It is never stored
  in the keyboard.
