// SPDX-License-Identifier: GPL-2.0-or-later

package deviceread

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
)

// The Kraken part of the device test. NZXT has published no USB protocol;
// what is sent here is the protocol as the Linux nzxt-kraken3 driver
// (drivers/hwmon/nzxt-kraken3.c, GPL-2.0-or-later) and liquidctl's protocol
// notes (docs/developer/protocol/nzxt_x3-z3-2023.md and
// liquidctl/driver/kraken3.py, GPL-3.0-or-later) describe it. Of liquidctl
// only the facts are used: the bytes of three requests and the places of
// the values in their answers. None of its code is here.
//
// A request is an output report: the report id, the second byte of the
// request, then zeros up to the length Windows lists for the collection (64
// bytes, and 512 on the Elite V2). The answer is an input report whose id is
// one higher and whose second byte is the same. Both
// sources send two start messages before any read (70 02 01 b8 01, which
// sets the interval of the status reports, and 70 01); the first sets a
// value in the device, so the test sends neither, and a Kraken that does
// not answer without them is reported as such.

// textKrakenMasked is the line of the report that says what is shown of a
// Kraken's answers.
const textKrakenMasked = "Of each answer only the bytes the summary uses are shown; every other byte is written as .. so that no serial number can end up in this report."

// textNoAnswerKraken is the summary of a Kraken that answered none of the
// reads.
const textNoAnswerKraken = "The Kraken did not answer the reads. It may need a start message first, which this test does not send because it changes a setting."

// nzxtVendor is NZXT's USB vendor id.
const nzxtVendor = 0x1e71

// krakenProducts are the Krakens with a screen that are read; the Linux
// driver handles all three as one kind.
var krakenProducts = map[uint16]string{
	0x300e: "Kraken 2023",
	0x300c: "Kraken Elite 2023",
	0x3012: "Kraken Elite V2",
}

// krakenLen is the shortest output or input report: 64 bytes, report id
// included.
const krakenLen = 64

// krakenCmd is a request: its report id and its second byte.
type krakenCmd [2]byte

// answer is how the answer to a request starts.
func (c krakenCmd) answer() krakenCmd { return krakenCmd{c[0] + 1, c[1]} }

func (c krakenCmd) String() string { return fmt.Sprintf("%02x %02x", c[0], c[1]) }

var (
	krakenFirmware = krakenCmd{0x10, 0x01}
	krakenStatus   = krakenCmd{0x74, 0x01}
	krakenScreen   = krakenCmd{0x30, 0x01}
)

// krakenAllowlist is every request the test may send to a Kraken, in the
// order they are sent, all of them reads (docs/design/device-test.md,
// Stream Deck and Kraken reads). check refuses anything else before it is
// sent, and a test pins the list.
var krakenAllowlist = []krakenCmd{krakenFirmware, krakenStatus, krakenScreen}

// krakenNever is the report ids that are never sent, whatever follows:
// refused by name before the allowlist is looked at.
var krakenNever = map[byte]string{
	0x70: "start message, sets the status interval",
	0x72: "pump and fan duty",
	0x20: "lighting information, its answer holds serial bytes",
	0x22: "lighting",
	0x26: "lighting",
	0x28: "lighting",
	0x2a: "lighting",
	0x36: "screen write",
	0x38: "screen write",
}

// krakenKept is the bytes of each answer that the summary uses, and that
// the report shows; every other byte is written as "..". The first two
// are how the answer is recognized.
var krakenKept = map[krakenCmd][]int{
	krakenFirmware: {0, 1, 3, 4, 5, 17, 18, 19},
	krakenStatus:   {0, 1, 15, 16, 17, 18, 19, 23, 24, 25},
	krakenScreen:   {0, 1, 24, 26},
}

// How long an answer is waited for, and how many input reports are read
// for it; liquidctl reads up to 12 as well.
const (
	krakenWait  = 2 * time.Second
	krakenReads = 12
)

// ReportTransport is a HID collection opened for output and input
// reports; on Windows a *device.InOut. It has no feature reports.
type ReportTransport interface {
	// Flush drops the input reports that are queued.
	Flush() error
	// Write sends one output report; report[0] is its report id.
	Write(report []byte) error
	// Read returns the next input report, or device.ErrTimeout.
	Read(timeout time.Duration) ([]byte, error)
	Close() error
}

// krakenSession reads one Kraken through the allowlist and the report ids
// Windows lists for its collection, and writes one line per request to w.
type krakenSession struct {
	t       ReportTransport
	length  int    // an output report, as Windows lists it
	out, in []byte // the output and input report ids Windows lists
	w       io.Writer
	clock   func() time.Time
	sum     []string
}

// krakenReport builds the output report of a request.
func krakenReport(c krakenCmd, length int) []byte {
	b := make([]byte, length)
	b[0], b[1] = c[0], c[1]
	return b
}

// check reports whether an output report may be sent: errRefused for the
// report ids of krakenNever, by name, for anything that is not exactly a
// request of the allowlist followed by zeros, and for another length;
// errNotOffered when the collection does not list the request's output
// report or its answer's input report.
func (s *krakenSession) check(report []byte) error {
	if len(report) == 0 {
		return errRefused
	}
	if _, never := krakenNever[report[0]]; never {
		return errRefused
	}
	if len(report) != s.length || len(report) < krakenLen {
		return errRefused
	}
	cmd := krakenCmd{report[0], report[1]}
	if !slices.Contains(krakenAllowlist, cmd) {
		return errRefused
	}
	if slices.ContainsFunc(report[2:], func(x byte) bool { return x != 0 }) {
		return errRefused
	}
	if !slices.Contains(s.out, cmd[0]) || !slices.Contains(s.in, cmd.answer()[0]) {
		return errNotOffered
	}
	return nil
}

// send sends one output report after check: what is queued is dropped,
// the report is written, and input reports are read until the answer
// arrives, at most krakenReads of them within krakenWait. No answer is
// errNoValidAnswer. A report that is refused or not offered is written as
// such and never reaches the device.
func (s *krakenSession) send(report []byte) ([]byte, error) {
	line := "output report"
	if len(report) >= 2 {
		line += fmt.Sprintf(" %02x %02x", report[0], report[1])
	}
	if err := s.check(report); err != nil {
		fmt.Fprintf(s.w, "%s %v\n", line, err)
		return nil, err
	}
	cmd := krakenCmd{report[0], report[1]}
	want := cmd.answer()
	if err := s.t.Flush(); err != nil {
		fmt.Fprintf(s.w, "%s: the queued input reports could not be dropped: %v\n", line, err)
	}
	start := s.clock()
	passed := func() time.Duration { return s.clock().Sub(start) }
	ms := func() float64 { return float64(passed().Microseconds()) / 1000 }
	if err := s.t.Write(report); err != nil {
		fmt.Fprintf(s.w, "%s error %v (%.1f ms)\n", line, err, ms())
		return nil, err
	}
	for range krakenReads {
		left := krakenWait - passed()
		if left <= 0 {
			break
		}
		r, err := s.t.Read(left)
		if errors.Is(err, device.ErrTimeout) {
			break
		}
		if err != nil {
			fmt.Fprintf(s.w, "%s error %v (%.1f ms)\n", line, err, ms())
			return nil, err
		}
		if len(r) >= 2 && r[0] == want[0] && r[1] == want[1] {
			fmt.Fprintf(s.w, "%s answer %s (%.1f ms)\n", line, krakenMasked(cmd, r), ms())
			return r, nil
		}
		// Another report: only how it starts is shown.
		fmt.Fprintf(s.w, "%s: passed over an input report that starts %s\n", line, krakenStart(r))
	}
	fmt.Fprintf(s.w, "%s no answer (%.1f ms)\n", line, ms())
	return nil, errNoValidAnswer
}

// krakenStart is the first two bytes of an input report.
func krakenStart(r []byte) string {
	return fmt.Sprintf("% x", r[:min(len(r), 2)])
}

// krakenMasked writes an answer with only the bytes of krakenKept; every
// other byte is "..", and past krakenLen only how many there are.
func krakenMasked(cmd krakenCmd, r []byte) string {
	kept := krakenKept[cmd]
	rest := len(r) - krakenLen
	r = r[:min(len(r), krakenLen)]
	parts := make([]string, len(r))
	for i, x := range r {
		if slices.Contains(kept, i) {
			parts[i] = fmt.Sprintf("%02x", x)
		} else {
			parts[i] = ".."
		}
	}
	if rest > 0 {
		parts = append(parts, fmt.Sprintf("+ %d x ..", rest))
	}
	return strings.Join(parts, " ")
}

func (s *krakenSession) note(format string, a ...any) {
	s.sum = append(s.sum, "  "+fmt.Sprintf(format, a...))
}

// readKraken sends the requests of the allowlist in order and returns the
// summary lines, how many requests were sent, and whether the Kraken
// answered one of them.
func readKraken(raw io.Writer, t ReportTransport, length int, out, in []byte, clock func() time.Time) (sum []string, sent int, answered bool) {
	s := &krakenSession{t: t, length: length, out: out, in: in, w: raw, clock: clock}
	for _, cmd := range krakenAllowlist {
		ans, err := s.send(krakenReport(cmd, length))
		switch {
		case errors.Is(err, errNotOffered):
			s.note("%s: not offered by the device, not sent", krakenReadName(cmd))
		case err != nil:
			sent++
			s.note("%s: no answer", krakenReadName(cmd))
		default:
			sent++
			answered = true
			s.note("%s", krakenMeaning(cmd, ans))
		}
	}
	s.note("serial number: not read")
	return s.sum, sent, answered
}

// krakenPart writes the Kraken section of a device's part of the report.
func krakenPart(w io.Writer, dev Device, a Access) Result {
	fmt.Fprint(w, "\nKraken requests (the protocol as the Linux nzxt-kraken3 driver and liquidctl's protocol notes describe it), with the answer and the time each took\n")
	fmt.Fprintln(w, textKrakenMasked)
	c, out, in, ok := krakenCollection(dev)
	if !ok {
		fmt.Fprintf(w, "no collection with output and input reports of at least %d bytes that lists one of the requests and its answer: nothing sent\n", krakenLen)
		return Result{Summary: []string{"  serial number: not read"}}
	}
	t, err := a.OpenReports(c)
	if err != nil {
		fmt.Fprintf(w, "the collection could not be opened: %v\n", err)
		return Result{Summary: []string{"  serial number: not read", "the Kraken could not be opened"}, Silence: SilentPlain}
	}
	sum, sent, answered := readKraken(w, t, c.OutputLen, out, in, a.Clock)
	t.Close()
	if sent > 0 && !answered {
		return Result{Summary: append(sum, textNoAnswerKraken), Asked: true, Silence: SilentKraken}
	}
	return Result{Summary: sum, Asked: sent > 0}
}

// krakenReadName names a request for the summary.
func krakenReadName(cmd krakenCmd) string {
	switch cmd {
	case krakenFirmware:
		return "firmware (10 01)"
	case krakenStatus:
		return "status (74 01)"
	case krakenScreen:
		return "screen (30 01)"
	}
	return "request (" + cmd.String() + ")"
}

// krakenMeaning is the summary line of an answer. The places of the
// values are those the Linux driver and liquidctl's driver agree on; for
// the firmware version liquidctl's protocol note names bytes 3 to 5
// instead of 17 to 19, so both are shown as they are.
func krakenMeaning(cmd krakenCmd, b []byte) string {
	name := krakenReadName(cmd)
	kept := krakenKept[cmd]
	if need := kept[len(kept)-1] + 1; len(b) < need {
		return fmt.Sprintf("%s: an answer of %d bytes, too short to read", name, len(b))
	}
	u16 := func(o int) int { return int(b[o]) | int(b[o+1])<<8 }
	switch cmd {
	case krakenFirmware:
		return fmt.Sprintf("%s: bytes 17-19 read as %d.%d.%d, bytes 3-5 read as %d.%d.%d",
			name, b[17], b[18], b[19], b[3], b[4], b[5])
	case krakenStatus:
		// 15: liquid temperature in whole degrees, 16: tenths; ff ff is a
		// reading the Linux driver does not take.
		if b[15] == 0xff && b[16] == 0xff {
			return fmt.Sprintf("%s: no valid reading (liquid temperature bytes ff ff)", name)
		}
		return fmt.Sprintf("%s: liquid %d.%d °C, pump %d rpm at %d %%, fan %d rpm at %d %%",
			name, b[15], b[16], u16(17), b[19], u16(23), b[25])
	case krakenScreen:
		// 24: brightness, 26: orientation, in quarter turns.
		turn := fmt.Sprintf("code %02x", b[26])
		if b[26] < 4 {
			turn = fmt.Sprintf("%d degrees", int(b[26])*90)
		}
		return fmt.Sprintf("%s: brightness %d %%, orientation %s", name, b[24], turn)
	}
	return name + ": " + krakenMasked(cmd, b)
}

// krakenCollection is the collection a Kraken's requests go to: the first
// with output and input reports of 64 bytes or more that lists the output report
// of one of the requests and the input report of its answer. It returns
// the output and input report ids Windows lists for it.
func krakenCollection(dev Device) (c device.HIDCollection, out, in []byte, ok bool) {
	for _, c := range dev.Collections {
		if c.OutputLen < krakenLen || c.InputLen < krakenLen {
			continue
		}
		out, in := reportIDs(c, device.OutputReport), reportIDs(c, device.InputReport)
		if slices.ContainsFunc(krakenAllowlist, func(cmd krakenCmd) bool {
			return slices.Contains(out, cmd[0]) && slices.Contains(in, cmd.answer()[0])
		}) {
			return c, out, in, true
		}
	}
	return device.HIDCollection{}, nil, nil, false
}
