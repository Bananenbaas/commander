// SPDX-License-Identifier: GPL-2.0-or-later

package device

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

const (
	traceSize = 512
	keptMarks = 8
	dumpEvery = 5 * time.Minute
	maxText   = 100

	recentSize = 40
)

const (
	collapseBack = 32
	collapseSpan = 5 * time.Second
	slowFactor   = 4
	slowMin      = 20 * time.Millisecond
)

type traceKind uint8

const (
	kindSet traceKind = iota
	kindGet
	kindWrite
	kindRead
	kindInput
	kindMark
	numKinds
)

var kindNames = [numKinds]string{"set", "get", "stream", "stream-in", "input", "mark"}

func (k traceKind) String() string {
	if k < numKinds {
		return kindNames[k]
	}
	return fmt.Sprintf("kind(%d)", uint8(k))
}

type traceResult uint8

const (
	resultOK traceResult = iota
	resultTimeout
	resultFailed
)

func (r traceResult) String() string {
	switch r {
	case resultOK:
		return "ok"
	case resultTimeout:
		return "timeout"
	}
	return "failed"
}

type traceEntry struct {
	kind   traceKind
	result traceResult
	nhead  uint8
	head   [3]byte
	n      int
	count  int
	seq    uint64
	first  time.Time
	last   time.Time
	slowAt time.Time
	dmin   time.Duration
	dmax   time.Duration
	text   string
}

func (e *traceEntry) collapsible() bool {
	return (e.kind == kindWrite || e.kind == kindRead || e.kind == kindInput) && e.result != resultFailed
}

type keptMark struct {
	first, last time.Time
	text        string
	count       int
}

type Trace struct {
	logf func(string, ...any)
	now  func() time.Time

	mu      sync.Mutex
	ring    [traceSize]traceEntry
	head    int
	size    int
	seq     uint64
	marks   [keptMarks]keptMark
	nmarks  int
	opened  time.Time
	lastSet time.Time
	lastGet time.Time
	moved   time.Time
	ctlOK   bool

	written   uint64
	wroteAt   time.Time
	fullAt    time.Time
	fullDone  bool
	sinceDone bool

	history history
}

func NewTrace(logf func(string, ...any)) *Trace {
	if logf == nil {
		logf = func(string, ...any) {}
	}
	return &Trace{logf: logf, now: time.Now}
}

func (t *Trace) Wrap(d Device, label string) Device {
	if t == nil {
		return d
	}
	now := t.now()
	t.mu.Lock()
	t.history.bank, t.history.drain = 0, false
	t.opened = now
	t.mark(now, "opened ("+label+")")
	t.mu.Unlock()
	return &traced{d: d, t: t, label: label}
}

func (t *Trace) Open(label string, open func() (Device, error)) (Device, error) {
	d, err := open()
	if err != nil {
		t.Mark(fmt.Sprintf("open failed (%s): %v", label, err))
		return nil, err
	}
	return t.Wrap(d, label), nil
}

func (t *Trace) Moved() time.Time {
	if t == nil {
		return time.Time{}
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.moved
}

func (t *Trace) Mark(text string) {
	if t == nil {
		return
	}
	now := t.now()
	text = oneLine(text)
	t.mu.Lock()
	t.mark(now, text)
	t.mu.Unlock()
}

func (t *Trace) mark(now time.Time, text string) {
	if t.size > 0 {
		if e := t.newest(); e.kind == kindMark && e.text == text && e.seq > t.written {
			e.count++
			e.last = now
			t.keepMark(now, text)
			return
		}
	}
	e := t.add()
	*e = traceEntry{kind: kindMark, count: 1, seq: e.seq, first: now, last: now, slowAt: now, text: text}
	t.keepMark(now, text)
}

func (t *Trace) keepMark(now time.Time, text string) {
	if t.nmarks > 0 {
		if m := &t.marks[t.nmarks-1]; m.text == text {
			m.count++
			m.last = now
			return
		}
	}
	if t.nmarks == len(t.marks) {
		copy(t.marks[:], t.marks[1:])
		t.nmarks--
	}
	t.marks[t.nmarks] = keptMark{first: now, last: now, text: text, count: 1}
	t.nmarks++
}

func (t *Trace) Answered() {
	if t == nil {
		return
	}
	t.mu.Lock()
	t.fullDone, t.sinceDone = false, false
	t.mu.Unlock()
}

func (t *Trace) Dump(reason string) {
	if t == nil {
		return
	}
	now := t.now()
	t.mu.Lock()
	var lines []string
	switch {
	case t.fullAllowed(now):
		lines = t.writeFull(reason, now)
	case !t.sinceDone:
		lines = t.writeSince(reason, now)
	}
	t.mu.Unlock()
	t.log(lines)
}

func (t *Trace) Recent(reason string) {
	if t == nil {
		return
	}
	now := t.now()
	t.mu.Lock()
	lines := t.lines(reason, now, min(t.size, recentSize), false)
	t.mu.Unlock()
	t.log(lines)
}

func (t *Trace) log(lines []string) {
	for _, l := range lines {
		t.logf("%s", l)
	}
}

func (t *Trace) fullAllowed(now time.Time) bool {
	return !t.fullDone && (t.fullAt.IsZero() || now.Sub(t.fullAt) >= dumpEvery)
}

func (t *Trace) writeFull(reason string, now time.Time) []string {
	lines := t.lines(reason, now, t.size, false)
	t.fullDone, t.fullAt = true, now
	t.wrote(now)
	return lines
}

func (t *Trace) writeSince(reason string, now time.Time) []string {
	n := int(min(t.seq-t.written, uint64(t.size)))
	lines := t.lines(reason, now, n, true)
	t.sinceDone = true
	t.wrote(now)
	return lines
}

func (t *Trace) wrote(now time.Time) {
	t.written, t.wroteAt = t.seq, now
}

func (t *Trace) newest() *traceEntry {
	return &t.ring[(t.head+t.size-1)%len(t.ring)]
}

func (t *Trace) add() *traceEntry {
	if t.size < len(t.ring) {
		t.size++
	} else {
		t.head = (t.head + 1) % len(t.ring)
	}
	t.seq++
	e := t.newest()
	e.seq = t.seq
	return e
}

func (t *Trace) record(kind traceKind, head [3]byte, nhead uint8, n int, start time.Time, err error) {
	now := t.now()
	d := now.Sub(start)
	result := resultOK
	switch {
	case err == nil:
	case (kind == kindRead || kind == kindInput) && errors.Is(err, ErrTimeout):
		result = resultTimeout
	default:
		result = resultFailed
	}
	var failure string
	if result == resultFailed {
		failure = oneLine(err.Error())
	}
	t.mu.Lock()
	if result == resultOK && kind != kindInput {
		t.moved = now
	}
	if kind != kindGet {
		t.history.record(kind, head, start, d, result, failure)
	}
	if result != resultFailed && (kind == kindWrite || kind == kindRead || kind == kindInput) {
		if e := t.alike(kind, head, nhead, n, result, start); e != nil && (d <= slowFactor*e.dmax || d <= slowMin) {
			e.count++
			e.last = start
			if d > e.dmax {
				e.dmax, e.slowAt = d, start
			}
			e.dmin = min(e.dmin, d)
			t.mu.Unlock()
			return
		}
	}
	e := t.add()
	*e = traceEntry{kind: kind, result: result, nhead: nhead, head: head, n: n, count: 1, seq: e.seq,
		first: start, last: start, slowAt: start, dmin: d, dmax: d}
	e.text = failure
	var lines []string
	if kind == kindSet || kind == kindGet {
		switch {
		case err == nil:
			if kind == kindSet {
				t.lastSet = now
			} else {
				t.lastGet = now
			}
			t.ctlOK = true
		default:
			if t.ctlOK && t.fullAllowed(now) {
				lines = t.writeFull(fmt.Sprintf("%s feature 0x%02x failed", kind, head[0]), now)
			}
			t.ctlOK = false
		}
	}
	t.mu.Unlock()
	t.log(lines)
}

func (t *Trace) alike(kind traceKind, head [3]byte, nhead uint8, n int, result traceResult, start time.Time) *traceEntry {
	for i := 0; i < t.size && i < collapseBack; i++ {
		e := &t.ring[(t.head+t.size-1-i)%len(t.ring)]
		if !e.collapsible() || e.seq <= t.written {
			return nil
		}
		if e.kind == kind && e.head == head && e.nhead == nhead && e.n == n && e.result == result && start.Sub(e.first) < collapseSpan {
			return e
		}
	}
	return nil
}

func oneLine(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > maxText {
		s = s[:maxText] + "..."
	}
	return s
}

func ago(now, at time.Time) string {
	if at.IsZero() {
		return "never"
	}
	return fmt.Sprintf("-%dms", now.Sub(at).Milliseconds())
}

func span(now, first, last time.Time, count int) string {
	if count > 1 {
		return fmt.Sprintf("-%d..-%dms", now.Sub(first).Milliseconds(), now.Sub(last).Milliseconds())
	}
	return ago(now, first)
}

func (t *Trace) lines(reason string, now time.Time, n int, since bool) []string {
	from := t.size - n
	var fails [numKinds]int
	for i := from; i < t.size; i++ {
		e := &t.ring[(t.head+i)%len(t.ring)]
		if e.result == resultFailed {
			fails[e.kind] += e.count
		}
	}
	failures := fmt.Sprintf("failures: set %d, get %d, stream %d, stream-in %d, input %d",
		fails[kindSet], fails[kindGet], fails[kindWrite], fails[kindRead], fails[kindInput])
	out := make([]string, 0, n+3)
	if since {
		out = append(out, fmt.Sprintf("trace: %s; entries since the trace written %s; %s; %d entries",
			reason, ago(now, t.wroteAt), failures, n))
	} else {
		out = append(out, fmt.Sprintf("trace: %s; %s; last set ok %s, last get ok %s, opened %s; %d entries",
			reason, failures, ago(now, t.lastSet), ago(now, t.lastGet), ago(now, t.opened), n))
	}
	if t.nmarks > 0 {
		ms := make([]string, t.nmarks)
		for i, m := range t.marks[:t.nmarks] {
			ms[i] = span(now, m.first, m.last, m.count) + " " + m.text
			if m.count > 1 {
				ms[i] += fmt.Sprintf(" x%d", m.count)
			}
		}
		out = append(out, "trace marks: "+strings.Join(ms, "; "))
	}
	for i := from; i < t.size; i++ {
		out = append(out, t.ring[(t.head+i)%len(t.ring)].format(now))
	}
	return append(out, "trace: end")
}

func (e *traceEntry) format(now time.Time) string {
	var b strings.Builder
	b.WriteString("trace ")
	b.WriteString(span(now, e.first, e.last, e.count))
	b.WriteString(" " + e.kind.String())
	if e.kind == kindMark {
		b.WriteString(" " + e.text)
		if e.count > 1 {
			fmt.Fprintf(&b, " x%d", e.count)
		}
		return b.String()
	}
	switch {
	case e.kind == kindSet || e.kind == kindGet:
		fmt.Fprintf(&b, " 0x%02x", e.head[0])
	default:
		for _, h := range e.head[:e.nhead] {
			fmt.Fprintf(&b, " %02x", h)
		}
	}
	fmt.Fprintf(&b, " %dB", e.n)
	if e.count > 1 {
		fmt.Fprintf(&b, " x%d", e.count)
	}
	lo, hi := e.dmin.Milliseconds(), e.dmax.Milliseconds()
	if lo == hi {
		fmt.Fprintf(&b, " %dms", lo)
	} else {
		fmt.Fprintf(&b, " %d..%dms slowest %s", lo, hi, ago(now, e.slowAt))
	}
	if e.result == resultFailed {
		b.WriteString(" " + e.text)
	} else {
		b.WriteString(" " + e.result.String())
	}
	return b.String()
}

func (x *traced) USBRelease() uint16 { return USBRelease(x.d) }

type traced struct {
	d     Device
	t     *Trace
	label string
}

func (x *traced) SetFeature(b []byte) error {
	start := x.t.now()
	err := x.d.SetFeature(b)
	var h [3]byte
	var nh uint8
	if len(b) > 0 {
		h[0], nh = b[0], 1
	}
	x.t.record(kindSet, h, nh, len(b), start, err)
	return err
}

func (x *traced) GetFeature(id byte, n int) ([]byte, error) {
	start := x.t.now()
	var r []byte
	var err error
	if d, ok := x.d.(interface {
		readFeature(byte, int, *Trace) ([]byte, error)
	}); ok {
		r, err = d.readFeature(id, n, x.t)
	} else {
		r, err = x.d.GetFeature(id, n)
		x.t.featureRead(id, start, err)
	}
	x.t.record(kindGet, [3]byte{id}, 1, n, start, err)
	return r, err
}

func (x *traced) WriteStream(f [64]byte) error {
	start := x.t.now()
	err := x.d.WriteStream(f)
	x.t.record(kindWrite, [3]byte{f[0], f[1]}, 2, len(f), start, err)
	return err
}

func (x *traced) ReadStream(timeout time.Duration) ([64]byte, error) {
	start := x.t.now()
	f, err := x.d.ReadStream(timeout)
	var h [3]byte
	var nh uint8
	if err == nil {
		h, nh = [3]byte{f[0], f[1]}, 2
	}
	x.t.record(kindRead, h, nh, len(f), start, err)
	return f, err
}

func (x *traced) ReadInput(timeout time.Duration) ([]byte, error) {
	start := x.t.now()
	r, err := x.d.ReadInput(timeout)
	var h [3]byte
	var nh uint8
	switch {
	case len(r) == 0:
	case r[0] == notifyReport:
		nh = uint8(copy(h[:], r))
	default:
		h[0], nh = r[0], 1
	}
	x.t.record(kindInput, h, nh, len(r), start, err)
	return r, err
}

func (x *traced) Close() error {
	err := x.d.Close()
	text := "closed (" + x.label + ")"
	if err != nil {
		text += ": " + err.Error()
	}
	x.t.Mark(text)
	return err
}
