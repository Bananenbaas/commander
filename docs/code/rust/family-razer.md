# family-razer

What is known of the packets, with the sources, is in
[`../../design/device-test.md`](../../design/device-test.md) under Razer.

## Packets

- A packet is 91 bytes: the report number `00`, which neither device lists, and
  the 90 bytes of the report. Byte 89 is the XOR of bytes 3 to 88.
- `WAIT` is the time between a packet and the next step. The Go code waits as
  long, and a shorter wait was never tried.
- `Asks` names a list of questions per device, not one transaction number. The
  BlackWidow V4 takes `ff` for three of its questions and `1f` for two.
- `paint` always gives every row, and black for what has no color. A row that is
  left out may keep its old color.
- The size byte of a color row counts the colors that follow: `26` for 11 and
  `4a` for 23. OpenRGB counts it so. OpenRazer sends `47` for both, and that form
  isn't in the code.

## The packets of the Go code

`fixtures/packets.txt` was printed by the Go code of commit 9846facf, from
`screen/internal/devicetest/razer.go`. To print it again:

1. Copy `fixtures/print_packets_test.go` to `screen/internal/devicetest/`. It
   needs that folder, as it uses what the package doesn't export.
2. Set `RAZER_PACKETS` to the full path of `fixtures/packets.txt`.
3. In `screen/`, run
   `go test -count=1 -run TestPrintRazerPackets ./internal/devicetest`.
4. Remove the copy.

The lines with `strip` are colors for light strips on the sides, which the
BlackWidow V4 doesn't have. They are there to be refused.

## Sources

The packets come from the Go code of this repository. It took them from
OpenRazer (github.com/openrazer/openrazer, GPL-2.0-or-later) and OpenRGB
(github.com/CalcProgrammer1/OpenRGB, GPL-2.0-or-later). Nothing was taken from
either of them for the Rust code directly.
