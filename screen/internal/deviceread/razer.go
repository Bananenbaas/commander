// SPDX-License-Identifier: GPL-2.0-or-later

package deviceread

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"
)

// Source: driver/razercommon.h, razercommon.c, razerchromacommon.c, razerkbd_driver.c and razermouse_driver.c,
// OpenRazer (github.com/openrazer/openrazer, GPL-2.0-or-later), at the commit in razer_products.go

const razerVendor = 0x1532

const (
	razerReportLen = 90
	razerBufLen    = razerReportLen + 1
	razerArgsLen   = 80
	razerCRCAt     = 88
)

const (
	razerStatusAt    = 0
	razerTxAt        = 1
	razerRemainingAt = 2
	razerSizeAt      = 5
	razerClassAt     = 6
	razerIDAt        = 7
	razerArgsAt      = 8
)

const (
	razerBusy         = 0x01
	razerSuccess      = 0x02
	razerFailure      = 0x03
	razerTimeout      = 0x04
	razerNotSupported = 0x05
)

const (
	razerTries     = 3
	razerRetryWait = 10 * time.Millisecond
)

type razerKind int

const (
	razerKeyboard razerKind = iota
	razerMouse
)

func (k razerKind) String() string {
	if k == razerKeyboard {
		return "keyboard"
	}
	return "mouse"
}

type razerProduct struct {
	Name      string
	Kind      razerKind
	Interface int
	WaitUS    int
	Reads     []razerRead
}

func (p razerProduct) wait() time.Duration { return time.Duration(p.WaitUS) * time.Microsecond }

type razerRead struct {
	Class, ID, Tx, Size, Arg0, Arg1 byte
}

type razerCmd struct{ Class, ID byte }

var razerSerial = razerCmd{0x00, 0x82}

var razerAllowlist = []razerCmd{
	{0x00, 0x81},
	{0x00, 0x84},
	{0x00, 0x86},
	{0x00, 0x85},
	{0x00, 0xc0},
	{0x04, 0x85},
	{0x04, 0x86},
	{0x07, 0x80},
	{0x07, 0x84},
	{0x07, 0x83},
	{0x07, 0x81},
	{0x03, 0x83},
	{0x0f, 0x84},
}

func razerReport(r razerRead) []byte {
	b := make([]byte, razerReportLen)
	b[razerTxAt] = r.Tx
	b[razerSizeAt] = r.Size
	b[razerClassAt] = r.Class
	b[razerIDAt] = r.ID
	b[razerArgsAt] = r.Arg0
	b[razerArgsAt+1] = r.Arg1
	b[razerCRCAt] = razerCRC(b)
	return b
}

func razerCRC(b []byte) byte {
	var crc byte
	for _, x := range b[2:razerCRCAt] {
		crc ^= x
	}
	return crc
}

type FeatureTransport interface {
	SetFeature(buf []byte) error
	GetFeature(buf []byte) error
	Close() error
}

var errNotSupported = errors.New("not supported")

var errNoValidAnswer = errors.New("no valid answer")

type razerSaid byte

func (s razerSaid) Error() string {
	if byte(s) == razerFailure {
		return "the device says: failed"
	}
	return "the device says: timed out"
}

type razerSession struct {
	t     FeatureTransport
	p     razerProduct
	w     io.Writer
	sleep func(time.Duration)
	clock func() time.Time
	sum   []string
}

func (s *razerSession) check(r razerRead) error {
	cmd := razerCmd{r.Class, r.ID}
	switch {
	case cmd == razerSerial:
		return errRefused
	case r.ID&0x80 == 0:
		return errRefused
	case !slices.Contains(razerAllowlist, cmd):
		return errRefused
	case int(r.Size) > razerArgsLen:
		return errRefused
	case !slices.Contains(s.p.Reads, r):
		return errRefused
	}
	return nil
}

func (s *razerSession) ask(r razerRead) ([]byte, error) {
	line := fmt.Sprintf("class %02x id %02x args %02x %02x interface %d transaction %02x",
		r.Class, r.ID, r.Arg0, r.Arg1, s.p.Interface, r.Tx)
	if err := s.check(r); err != nil {
		fmt.Fprintf(s.w, "%s %v\n", line, err)
		return nil, err
	}
	req := razerReport(r)
	said := errNoValidAnswer
	for try := 1; try <= razerTries; try++ {
		if try > 1 {
			s.sleep(razerRetryWait)
		}
		start := s.clock()
		ans, err := s.exchange(req)
		ms := float64(s.clock().Sub(start).Microseconds()) / 1000
		if err != nil {
			fmt.Fprintf(s.w, "%s try %d error %v (%.1f ms)\n", line, try, err, ms)
			continue
		}
		match := ans[razerRemainingAt] == req[razerRemainingAt] && ans[razerRemainingAt+1] == req[razerRemainingAt+1] &&
			ans[razerClassAt] == r.Class && ans[razerIDAt] == r.ID
		status := ans[razerStatusAt]
		taken := match && (status == razerSuccess || status == razerBusy)
		verdict := ""
		switch {
		case !match:
			verdict = ", does not match the request"
		case !taken:
			verdict = ", " + razerStatusName(status)
		}
		fmt.Fprintf(s.w, "%s try %d answer %s (%.1f ms)%s\n", line, try, razerAnswerText(ans, match), ms, verdict)
		if taken {
			return ans, nil
		}
		if match && status == razerNotSupported {
			return nil, errNotSupported
		}
		if match && (status == razerFailure || status == razerTimeout) {
			said = razerSaid(status)
		}
	}
	return nil, said
}

func (s *razerSession) exchange(req []byte) ([]byte, error) {
	out := make([]byte, razerBufLen)
	copy(out[1:], req)
	if err := s.t.SetFeature(out); err != nil {
		return nil, err
	}
	s.sleep(s.p.wait())
	in := make([]byte, razerBufLen)
	if err := s.t.GetFeature(in); err != nil {
		return nil, err
	}
	return in[1:], nil
}

func razerStatusName(b byte) string {
	switch b {
	case razerFailure:
		return "status 03, failed"
	case razerTimeout:
		return "status 04, timed out"
	case razerNotSupported:
		return "status 05, not supported"
	}
	return fmt.Sprintf("status %02x", b)
}

func readRazer(raw io.Writer, t FeatureTransport, p razerProduct, sleep func(time.Duration), clock func() time.Time) (sum []string, answered bool) {
	s := &razerSession{t: t, p: p, w: raw, sleep: sleep, clock: clock}
	for _, r := range p.Reads {
		ans, err := s.ask(r)
		var said razerSaid
		switch {
		case errors.Is(err, errNotSupported):
			answered = true
			s.note("%s: not supported", razerReadName(r))
		case errors.As(err, &said):
			answered = answered || byte(said) == razerFailure
			s.note("%s: %v", razerReadName(r), said)
		case err != nil:
			s.note("%s: no answer", razerReadName(r))
		default:
			answered = true
			s.note("%s", razerMeaning(r, ans))
		}
	}
	return s.sum, answered
}

func (s *razerSession) note(format string, a ...any) {
	s.sum = append(s.sum, "  "+fmt.Sprintf(format, a...))
}

func razerReadName(r razerRead) string {
	switch (razerCmd{r.Class, r.ID}) {
	case razerCmd{0x00, 0x81}:
		return "firmware (00 81)"
	case razerCmd{0x00, 0x84}:
		return "device mode (00 84)"
	case razerCmd{0x00, 0x86}:
		return "keyboard layout (00 86)"
	case razerCmd{0x00, 0x85}, razerCmd{0x00, 0xc0}:
		return fmt.Sprintf("polling rate (00 %02x)", r.ID)
	case razerCmd{0x04, 0x85}:
		return "DPI (04 85)"
	case razerCmd{0x04, 0x86}:
		return "DPI stages (04 86)"
	case razerCmd{0x07, 0x80}:
		return "battery (07 80)"
	case razerCmd{0x07, 0x84}:
		return "charging (07 84)"
	case razerCmd{0x07, 0x83}:
		return "idle time (07 83)"
	case razerCmd{0x07, 0x81}:
		return "low battery threshold (07 81)"
	case razerCmd{0x03, 0x83}, razerCmd{0x0f, 0x84}:
		return fmt.Sprintf("brightness of LED %02x, %s (%02x %02x)", r.Arg1, razerLEDName(r.Arg1), r.Class, r.ID)
	}
	return fmt.Sprintf("class %02x id %02x", r.Class, r.ID)
}

func razerLEDName(id byte) string {
	names := map[byte]string{
		0x00: "matrix", 0x01: "scroll wheel", 0x04: "logo", 0x05: "backlight",
		0x10: "left side", 0x11: "right side",
	}
	if n, ok := names[id]; ok {
		return n
	}
	return "LED"
}

func razerMeaning(r razerRead, ans []byte) string {
	a := ans[razerArgsAt : razerArgsAt+razerArgsLen]
	name := razerReadName(r)
	switch (razerCmd{r.Class, r.ID}) {
	case razerCmd{0x00, 0x81}:
		return fmt.Sprintf("%s: v%d.%d", name, a[0], a[1])
	case razerCmd{0x00, 0x84}:
		mode := map[byte]string{0x00: ", normal", 0x03: ", driver mode"}[a[0]]
		return fmt.Sprintf("%s: %02x %02x%s", name, a[0], a[1], mode)
	case razerCmd{0x00, 0x86}:
		return fmt.Sprintf("%s: %02x", name, a[0])
	case razerCmd{0x00, 0x85}:
		return name + ": " + razerRate(a[0], map[byte]int{0x01: 1000, 0x02: 500, 0x08: 125})
	case razerCmd{0x00, 0xc0}:
		return name + ": " + razerRate(a[1], map[byte]int{0x01: 8000, 0x02: 4000, 0x04: 2000, 0x08: 1000, 0x10: 500, 0x20: 250, 0x40: 125})
	case razerCmd{0x04, 0x85}:
		return fmt.Sprintf("%s: x %d, y %d", name, int(a[1])<<8|int(a[2]), int(a[3])<<8|int(a[4]))
	case razerCmd{0x04, 0x86}:
		return razerStages(name, a, int(ans[razerSizeAt]))
	case razerCmd{0x07, 0x80}:
		return fmt.Sprintf("%s: %d%% (%d of 255)", name, razerPercent(a[1]), a[1])
	case razerCmd{0x07, 0x84}:
		charging := map[byte]string{0: "no", 1: "yes"}[a[1]]
		if charging == "" {
			charging = fmt.Sprintf("%02x", a[1])
		}
		return fmt.Sprintf("%s: %s", name, charging)
	case razerCmd{0x07, 0x83}:
		return fmt.Sprintf("%s: %d s", name, int(a[0])<<8|int(a[1]))
	case razerCmd{0x07, 0x81}:
		return fmt.Sprintf("%s: %d%% (%d of 255)", name, razerPercent(a[0]), a[0])
	case razerCmd{0x03, 0x83}, razerCmd{0x0f, 0x84}:
		return fmt.Sprintf("%s: %d of 255", name, a[2])
	}
	return fmt.Sprintf("%s: % x", name, a)
}

func razerRate(code byte, hz map[byte]int) string {
	if v, ok := hz[code]; ok {
		return fmt.Sprintf("%d Hz", v)
	}
	return fmt.Sprintf("code %02x", code)
}

func razerPercent(v byte) int { return (int(v)*100 + 127) / 255 }

func razerStages(name string, a []byte, size int) string {
	size = min(size, razerArgsLen)
	var st []string
	for i, off := 0, 4; i < int(a[2]) && off+4 <= size; i, off = i+1, off+7 {
		st = append(st, fmt.Sprintf("%dx%d", int(a[off])<<8|int(a[off+1]), int(a[off+2])<<8|int(a[off+3])))
	}
	line := fmt.Sprintf("%s: %d, active %d", name, a[2], a[1])
	if len(st) > 0 {
		line += ": " + strings.Join(st, ", ")
	}
	return line
}
