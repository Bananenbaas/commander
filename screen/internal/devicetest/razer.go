// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"
)

// The Razer part of the device test. Razer has published no USB protocol;
// what is sent here is the protocol as OpenRazer
// (github.com/openrazer/openrazer, GPL-2.0-or-later) describes it, its
// authors having taken it from USB captures of Razer's own software.
// razer_products.go names the files and the commit it was read from.
//
// A request is a 90-byte feature report with report id 0 (driver/
// razercommon.h, struct razer_report): status, transaction id, remaining
// packets (two bytes, big endian), protocol type, data size, command class,
// command id, 80 argument bytes, a CRC and a reserved byte. It is sent with
// HidD_SetFeature to the collection of the product's interface, and after
// the product's wait the answer, in the same layout, is read with
// HidD_GetFeature (razer_get_usb_response).

// razerVendor is Razer's USB vendor id (USB_VENDOR_ID_RAZER).
const razerVendor = 0x1532

// The report: 90 bytes, sent and read with report id 0 in front.
const (
	razerReportLen = 90
	razerBufLen    = razerReportLen + 1
	razerArgsLen   = 80
	razerCRCAt     = 88
)

// Offsets in the report.
const (
	razerStatusAt    = 0
	razerTxAt        = 1
	razerRemainingAt = 2 // two bytes
	razerSizeAt      = 5
	razerClassAt     = 6
	razerIDAt        = 7
	razerArgsAt      = 8
)

// Status bytes of an answer (razercommon.h, Report Responses).
const (
	razerBusy         = 0x01
	razerSuccess      = 0x02
	razerFailure      = 0x03
	razerTimeout      = 0x04
	razerNotSupported = 0x05
)

// Tries per read and the time between them. OpenRazer tries five times,
// 10 ms apart (razer_send_payload); three is enough for a test.
const (
	razerTries     = 3
	razerRetryWait = 10 * time.Millisecond
)

// razerKind is the OpenRazer driver that lists a product.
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

// razerProduct is one row of razerProducts.
type razerProduct struct {
	Name      string // OpenRazer's USB_DEVICE_ID_RAZER_ constant, without that
	Kind      razerKind
	Interface int // the USB interface the reports go to
	WaitUS    int // microseconds between the request and the answer
	Reads     []razerRead
}

// wait is the product's wait between the request and the answer.
func (p razerProduct) wait() time.Duration { return time.Duration(p.WaitUS) * time.Microsecond }

// razerRead is one read: command class and id, the transaction id OpenRazer
// uses for it on the product, the data size and the first two argument
// bytes (varstore and LED id where the read has them); the other argument
// bytes are 0.
type razerRead struct {
	Class, ID, Tx, Size, Arg0, Arg1 byte
}

// razerCmd is a command class and id.
type razerCmd struct{ Class, ID byte }

// razerSerial is the serial number read (razer_chroma_standard_get_serial):
// never sent.
var razerSerial = razerCmd{0x00, 0x82}

// razerAllowlist is every command the test may send to a Razer device, all
// of them reads (docs/design/device-test.md, Razer devices). check refuses
// anything else before it is sent, and a test pins the list. Every id has
// bit 7 set: in OpenRazer a command with bit 7 clear changes something.
var razerAllowlist = []razerCmd{
	{0x00, 0x81}, // firmware version
	{0x00, 0x84}, // device mode
	{0x00, 0x86}, // keyboard layout
	{0x00, 0x85}, // polling rate
	{0x00, 0xc0}, // polling rate, newer
	{0x04, 0x85}, // DPI
	{0x04, 0x86}, // DPI stages
	{0x07, 0x80}, // battery
	{0x07, 0x84}, // charging
	{0x07, 0x83}, // idle time
	{0x07, 0x81}, // low battery threshold
	{0x03, 0x83}, // LED brightness
	{0x0f, 0x84}, // matrix brightness
}

// razerReport builds the 90-byte report of a read, CRC included.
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

// razerCRC is the XOR of bytes 2 to 87 of a report (razer_calculate_crc).
func razerCRC(b []byte) byte {
	var crc byte
	for _, x := range b[2:razerCRCAt] {
		crc ^= x
	}
	return crc
}

// FeatureTransport is a HID collection opened for feature reports; on
// Windows a *device.Feature. buf[0] is the report id.
type FeatureTransport interface {
	SetFeature(buf []byte) error
	GetFeature(buf []byte) error
	Close() error
}

// errNotSupported is an answer with status 05.
var errNotSupported = errors.New("not supported")

// errNoValidAnswer is a read that got no answer it could accept.
var errNoValidAnswer = errors.New("no valid answer")

// razerSession reads one Razer product through its own list of reads and
// the allowlist, and writes one line per try to w.
type razerSession struct {
	t     FeatureTransport
	p     razerProduct
	w     io.Writer
	sleep func(time.Duration)
	clock func() time.Time
	sum   []string
}

// check reports whether a read may be sent; errRefused if not. The serial
// number is refused by name, a command with bit 7 of its id clear because
// it is one, anything outside the allowlist and anything outside the
// product's own list because they are.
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

// ask sends one read after check, up to razerTries times: the request,
// the product's wait, the answer. An answer is taken when its status is
// success, or busy (OpenRazer counts that as success), and its class, id
// and remaining packets are those of the request. Status 05 (not
// supported) ends the read without another try. A refused read is written
// as refused and never reaches the transport.
func (s *razerSession) ask(r razerRead) ([]byte, error) {
	line := fmt.Sprintf("class %02x id %02x args %02x %02x interface %d transaction %02x",
		r.Class, r.ID, r.Arg0, r.Arg1, s.p.Interface, r.Tx)
	if err := s.check(r); err != nil {
		fmt.Fprintf(s.w, "%s %v\n", line, err)
		return nil, err
	}
	req := razerReport(r)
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
		fmt.Fprintf(s.w, "%s try %d answer % x (%.1f ms)%s\n", line, try, ans, ms, verdict)
		if taken {
			return ans, nil
		}
		if match && status == razerNotSupported {
			return nil, errNotSupported
		}
	}
	return nil, errNoValidAnswer
}

// exchange sends the request and reads the answer after the product's
// wait.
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

// razerStatusName names a status byte that is not success.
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

// readRazer sends the product's reads in order and returns the summary
// lines, and whether the device answered at all: one read taken, or
// answered as not supported.
func readRazer(raw io.Writer, t FeatureTransport, p razerProduct, sleep func(time.Duration), clock func() time.Time) (sum []string, answered bool) {
	s := &razerSession{t: t, p: p, w: raw, sleep: sleep, clock: clock}
	for _, r := range p.Reads {
		ans, err := s.ask(r)
		switch {
		case errors.Is(err, errNotSupported):
			answered = true
			s.note("%s: not supported", razerReadName(r))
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

// razerReadName names a read for the summary.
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

// razerLEDName names an LED id as razercommon.h does.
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

// razerMeaning is the summary line of a taken answer, read as OpenRazer
// reads it (the razer_attr_read_* function of the attribute).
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

// razerPercent scales 0 to 255 to 0 to 100, rounded.
func razerPercent(v byte) int { return (int(v)*100 + 127) / 255 }

// razerStages reads the DPI stages answer as OpenRazer does
// (razer_attr_read_dpi_stages): the active stage, the number of stages,
// then per stage 7 bytes from argument 3: its number, DPI x, DPI y (two
// bytes each) and two reserved. A stage past the data size is not read.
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
