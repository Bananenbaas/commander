// SPDX-License-Identifier: GPL-2.0-or-later

package deviceread

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/answer"
	"github.com/Bananenbaas/commander/screen/internal/device"
)

// Source: drivers/hwmon/nzxt-kraken3.c, Linux (GPL-2.0-or-later)
// Source: docs/developer/protocol/nzxt_x3-z3-2023.md and liquidctl/driver/kraken3.py, liquidctl (GPL-3.0-or-later), facts only

const textNoAnswerKraken = "The Kraken did not answer the reads. It may need a start message first, which this test does not send because it changes a setting."

const nzxtVendor = 0x1e71

var krakenProducts = map[uint16]string{
	0x300e: "Kraken 2023",
	0x300c: "Kraken Elite 2023",
	0x3012: "Kraken Elite V2",
}

const krakenLen = 64

type krakenCmd [2]byte

func (c krakenCmd) answer() krakenCmd { return krakenCmd{c[0] + 1, c[1]} }

func (c krakenCmd) String() string { return fmt.Sprintf("%02x %02x", c[0], c[1]) }

var (
	krakenFirmware = krakenCmd{0x10, 0x01}
	krakenStatus   = krakenCmd{0x74, 0x01}
	krakenScreen   = krakenCmd{0x30, 0x01}
)

var krakenAllowlist = []krakenCmd{krakenFirmware, krakenStatus, krakenScreen}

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

var krakenKnown = map[krakenCmd][]answer.Span{
	krakenFirmware: {{From: 0, To: 2}, {From: 17, To: 20}},
	krakenStatus:   {{From: 0, To: 2}, {From: 15, To: 20}, {From: 23, To: 26}},
	krakenScreen:   {{From: 0, To: 2}, {From: 24, To: 25}, {From: 26, To: 27}},
}

func krakenRule(cmd krakenCmd) answer.Rule {
	known, want := krakenKnown[cmd], cmd.answer()
	return answer.Rule{Starts: want[:], Need: known[len(known)-1].To, Known: answer.Spans(known...)}
}

const (
	krakenWait  = 2 * time.Second
	krakenReads = 12
)

type ReportTransport interface {
	Flush() error
	Write(report []byte) error
	Read(timeout time.Duration) ([]byte, error)
	Close() error
}

type krakenSession struct {
	t       ReportTransport
	length  int
	out, in []byte
	w       io.Writer
	clock   func() time.Time
	stop    func() bool
	sum     []string
}

func krakenReport(c krakenCmd, length int) []byte {
	b := make([]byte, length)
	b[0], b[1] = c[0], c[1]
	return b
}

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

func (s *krakenSession) send(report []byte) ([]byte, error) {
	line := "output report"
	if len(report) >= 2 {
		line += fmt.Sprintf(" %02x %02x", report[0], report[1])
	}
	if err := s.check(report); err != nil {
		fmt.Fprintf(s.w, "%s %v\n", line, err)
		return nil, err
	}
	if s.stop() {
		return nil, errStopped
	}
	cmd := krakenCmd{report[0], report[1]}
	if err := s.t.Flush(); err != nil {
		fmt.Fprintf(s.w, "%s: the queued input reports could not be dropped: %v\n", line, err)
	}
	start := s.clock()
	if err := s.t.Write(report); err != nil {
		fmt.Fprintf(s.w, "%s error %v (%.1f ms)\n", line, err, since(s.clock, start))
		return nil, err
	}
	a, _, err := krakenRule(cmd).Input(answer.Input{
		Read: s.t.Read, Now: s.clock, Wait: krakenWait, Most: krakenReads,
		Over: func(size int) {
			fmt.Fprintf(s.w, "%s: passed over another input report, %s\n", line, answer.Count(size))
		},
	})
	if errors.Is(err, device.ErrTimeout) {
		fmt.Fprintf(s.w, "%s no answer (%.1f ms)\n", line, since(s.clock, start))
		return nil, errNoValidAnswer
	}
	fmt.Fprintf(s.w, "%s %s (%.1f ms)\n", line, outcome(a, err), since(s.clock, start))
	return a.Bytes(), err
}

func (s *krakenSession) note(format string, a ...any) {
	s.sum = append(s.sum, "  "+fmt.Sprintf(format, a...))
}

func readKraken(raw io.Writer, t ReportTransport, length int, out, in []byte, a Access) (sum []string, sent int, answered bool) {
	s := &krakenSession{t: t, length: length, out: out, in: in, w: raw, clock: a.Clock, stop: a.stop}
	for _, cmd := range krakenAllowlist {
		ans, err := s.send(krakenReport(cmd, length))
		var refused *answer.Refused
		switch {
		case errors.Is(err, errNotOffered):
			s.note("%s: not offered by the device, not sent", krakenReadName(cmd))
		case errors.As(err, &refused):
			sent++
			answered = true
			s.note("%s: %s", krakenReadName(cmd), refused.Line())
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

func krakenPart(w io.Writer, dev Device, a Access) Result {
	fmt.Fprint(w, "\nKraken requests (the protocol as the Linux nzxt-kraken3 driver and liquidctl's protocol notes describe it), with the answer and the time each took\n")
	c, out, in, ok := krakenCollection(dev)
	if !ok {
		fmt.Fprintf(w, "no collection with output and input reports of at least %d bytes that lists one of the requests and its answer: nothing sent\n", krakenLen)
		return Result{Summary: []string{"  serial number: not read"}}
	}
	t, err := a.OpenReports(c)
	if err != nil {
		fmt.Fprintf(w, "the collection could not be opened: %v\n", err)
		return Result{Summary: []string{"  serial number: not read", "the Kraken could not be opened"}, Silence: SilentPlain, Unopened: true}
	}
	sum, sent, answered := readKraken(w, t, c.OutputLen, out, in, a)
	t.Close()
	if sent > 0 && !answered {
		return Result{Summary: append(sum, textNoAnswerKraken), Asked: true, Silence: SilentKraken}
	}
	return Result{Summary: sum, Asked: sent > 0}
}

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

func krakenMeaning(cmd krakenCmd, b []byte) string {
	name := krakenReadName(cmd)
	u16 := func(o int) int { return int(b[o]) | int(b[o+1])<<8 }
	switch cmd {
	case krakenFirmware:
		return fmt.Sprintf("%s: bytes 17-19 read as %d.%d.%d", name, b[17], b[18], b[19])
	case krakenStatus:
		if b[15] == 0xff && b[16] == 0xff {
			return fmt.Sprintf("%s: no valid reading (liquid temperature bytes ff ff)", name)
		}
		return fmt.Sprintf("%s: liquid %d.%d °C, pump %d rpm at %d %%, fan %d rpm at %d %%",
			name, b[15], b[16], u16(17), b[19], u16(23), b[25])
	case krakenScreen:
		turn := fmt.Sprintf("code %02x", b[26])
		if b[26] < 4 {
			turn = fmt.Sprintf("%d degrees", int(b[26])*90)
		}
		return fmt.Sprintf("%s: brightness %d %%, orientation %s", name, b[24], turn)
	}
	return name
}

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
