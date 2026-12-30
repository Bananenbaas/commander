// SPDX-License-Identifier: GPL-2.0-or-later

package device

import (
	"fmt"
	"time"
)

const (
	historySize                = 10240
	lightingBanks              = 6
	lightingCalls              = 2 * lightingBanks
	LightingDeadline           = 100 * time.Millisecond
	kindLighting     traceKind = numKinds
	missEvery                  = 10 * time.Minute
)

type call struct {
	start   time.Time
	took    time.Duration
	name    string
	error   string
	set     uint64
	kind    traceKind
	result  traceResult
	bank    byte
	answer  byte
	drain   bool
	elapsed time.Duration
}

type history struct {
	ring    [historySize]call
	next    int
	pending int
	size    int
	set     uint64
	bank    byte
	wrote   time.Time
	drain   bool
	last    time.Time
	printed time.Time
}

func (h *history) add(c call) {
	if c.kind == kindWrite && c.bank == 1 {
		h.pending = 1
	} else if h.pending > 0 {
		h.pending = min(h.pending+1, len(h.ring)+1)
	}
	h.ring[h.next] = c
	h.next = (h.next + 1) % len(h.ring)
	h.size = min(h.size+1, len(h.ring))
}

func (x *traced) LightDeadline() {
	t := x.t
	t.mu.Lock()
	h := &t.history
	now := t.now()
	h.add(call{start: now, kind: kindRead, set: h.set, bank: h.bank, result: resultTimeout, elapsed: now.Sub(h.wrote)})
	t.mu.Unlock()
}

func (x *traced) LightEnd() {
	x.t.mu.Lock()
	h := &x.t.history
	h.foldSet()
	h.bank, h.drain, h.pending = 0, false, 0
	x.t.mu.Unlock()
}

func (h *history) foldSet() {
	if h.pending < lightingCalls || h.pending > h.size || h.drain {
		return
	}
	first := (h.next + len(h.ring) - h.pending) % len(h.ring)
	summary := call{kind: kindLighting, set: h.set, start: h.ring[first].start}
	bank := byte(1)
	want := kindWrite
	for i := range h.pending {
		c := &h.ring[(first+i)%len(h.ring)]
		if c.bank == 0 {
			continue
		}
		if c.kind != want || c.bank != bank || c.set != h.set || c.result != resultOK || c.drain {
			return
		}
		if want == kindWrite {
			want = kindRead
			continue
		}
		if c.answer != bank || c.elapsed > LightingDeadline {
			return
		}
		summary.elapsed = max(summary.elapsed, c.elapsed)
		summary.took = c.start.Add(c.took).Sub(summary.start)
		bank++
		want = kindWrite
	}
	if bank != lightingBanks+1 || want != kindWrite {
		return
	}
	h.ring[first] = summary
	dst := (first + 1) % len(h.ring)
	for i := 1; i < h.pending; i++ {
		c := &h.ring[(first+i)%len(h.ring)]
		if c.bank == 0 {
			h.ring[dst] = *c
			dst = (dst + 1) % len(h.ring)
		}
	}
	h.next = dst
	h.size -= lightingCalls - 1
}

func (x *traced) LightDrain() {
	x.t.mu.Lock()
	x.t.history.drain = true
	x.t.mu.Unlock()
}

func (h *history) record(kind traceKind, head [3]byte, start time.Time, took time.Duration, result traceResult, failure string) {
	c := call{kind: kind, start: start, took: took, result: result, error: failure}
	if kind != kindRead && kind != kindInput {
		h.bank, h.drain = 0, false
	}
	switch kind {
	case kindSet, kindGet:
		c.name = featureName(head[0])
	case kindInput:
		c.name = inputName(head)
	case kindWrite:
		switch head[0] {
		case 0xa1:
			if head[1] < 1 || head[1] > 6 {
				c.name = "lighting"
				break
			}
			if head[1] == 1 || h.set == 0 {
				h.set++
			}
			h.bank, h.wrote = head[1], start.Add(took)
			c.set, c.bank = h.set, h.bank
		case 0xa3:
			c.name = "mixer"
		case 0xa5:
			c.name = "picture"
		default:
			c.name = "other"
		}
	case kindRead:
		c.name = "other"
		if h.bank != 0 {
			c.set, c.bank, c.drain = h.set, h.bank, h.drain
			c.elapsed = start.Add(took).Sub(h.wrote)
			if head[0] == 0x32 && (head[1] >= 1 && head[1] <= 6 || head[1] == 0xff) {
				c.name = "lighting"
				c.answer = head[1]
			}
		} else if head[0] == 0xa5 || head[0] == 0xff {
			c.name = "picture"
		}
	}
	h.add(c)
}

func (t *Trace) featureReads(id byte, read func([]byte) error) func([]byte) error {
	if t == nil {
		return read
	}
	return func(buf []byte) error {
		start := t.now()
		err := read(buf)
		t.featureRead(id, start, err)
		return err
	}
}

func (t *Trace) featureRead(id byte, start time.Time, err error) {
	took := t.now().Sub(start)
	result := resultOK
	var failure string
	if err != nil {
		result, failure = resultFailed, oneLine(err.Error())
	}
	t.mu.Lock()
	t.history.record(kindGet, [3]byte{id}, start, took, result, failure)
	t.mu.Unlock()
}

func featureName(id byte) string {
	switch id {
	case 0x05:
		return "selection"
	case 0x06:
		return "profile switch"
	case 0x0d:
		return "screen"
	case 0x0e:
		return "notifications"
	case 0x11:
		return "lighting"
	case 0x16:
		return "profile names"
	case 0x25:
		return "types"
	case 0x28:
		return "mixer list"
	case 0x29:
		return "buttons"
	case 0x35:
		return "widget"
	case 0xa5:
		return "reset"
	}
	return "other"
}

func inputName(head [3]byte) string {
	if head[0] == touchReport {
		return "touch"
	}
	if head[0] == notifyReport && head[1] == 0 {
		switch head[2] {
		case 0x01:
			return "profile"
		case 0x31:
			return "redraw"
		case 0x0c:
			return "brightness"
		case 0x11:
			return "lights off"
		}
		return "notification"
	}
	return "report"
}

func (t *Trace) LightingPause(held bool, duration time.Duration) {
	if t == nil {
		return
	}
	now := t.now()
	text := "lock key held: lighting paused"
	if !held {
		text = fmt.Sprintf("lock key released after %dms", duration.Milliseconds())
	}
	t.mu.Lock()
	t.mark(now, text)
	t.history.add(call{start: now, kind: kindMark, name: text})
	t.mu.Unlock()
}

func (t *Trace) Missed() {
	if t == nil {
		return
	}
	t.mu.Lock()
	now := t.now()
	h := &t.history
	healthy := h.last.IsZero() || now.Sub(h.last) >= time.Minute
	h.last = now
	limited := !h.printed.IsZero() && now.Sub(h.printed) < missEvery
	if !healthy || limited {
		t.mu.Unlock()
		return
	}
	h.printed = now
	t.mu.Unlock()
	t.printHistory("missed lighting answer", now, time.Time{})
}

func (t *Trace) History(since time.Time) {
	if t == nil {
		return
	}
	t.printHistory("held key", t.now(), since)
}

func (t *Trace) printHistory(reason string, now, since time.Time) {
	buf := make([]call, historySize)
	t.mu.Lock()
	h := &t.history
	calls := buf[:h.size]
	first := (h.next + len(h.ring) - h.size) % len(h.ring)
	n := copy(calls, h.ring[first:])
	copy(calls[n:], h.ring[:h.size-n])
	t.mu.Unlock()

	focus := now
	if !since.IsZero() {
		focus = since.Add(15 * time.Second)
		for len(calls) > 0 && calls[0].start.Add(calls[0].took).Before(since) {
			calls = calls[1:]
		}
	}
	count := len(calls)
	rows := make([]int, 0, len(calls)+1)
	center := 0
	for i := 0; i < len(calls); {
		c := &calls[i]
		if !c.start.After(focus) {
			center = len(rows)
		}
		rows = append(rows, i)
		i++
		if c.kind == kindLighting {
			first := i - 1
			for i < len(calls) && calls[i].kind == kindLighting && calls[i].set == calls[i-1].set+1 {
				i++
			}
			count += (i - first) * (lightingCalls - 1)
		} else if c.kind == kindWrite && c.bank != 0 && i < len(calls) {
			next := &calls[i]
			if next.kind == kindRead && next.bank == c.bank && next.set == c.set && !next.drain {
				i++
			}
		}
	}
	total := len(rows)
	rows = append(rows, len(calls))
	const available = 300 - 2
	from := min(max(0, center-available/2), max(0, total-available))
	to := min(total, from+available)
	if total > available {
		t.logf("history: %s, %d calls, %d lines left out", reason, count, total-available)
	} else {
		t.logf("history: %s, %d calls", reason, count)
	}
	for i := from; i < to; i++ {
		group := calls[rows[i]:rows[i+1]]
		t.logf("history %s %s", ago(now, group[0].start), historyText(now, group))
	}
	t.logf("history: end")
}

func historyText(now time.Time, group []call) string {
	c := &group[0]
	if c.kind == kindLighting {
		slowest := c.elapsed
		for i := 1; i < len(group); i++ {
			slowest = max(slowest, group[i].elapsed)
		}
		if len(group) == 1 {
			return fmt.Sprintf("set %d ok, slowest answer %v", c.set, slowest.Round(time.Microsecond))
		}
		return fmt.Sprintf("sets %d to %d ok, slowest answer %v", c.set, group[len(group)-1].set, slowest.Round(time.Microsecond))
	}
	if len(group) == 2 {
		next := &group[1]
		return fmt.Sprintf("%s %s %s", c.describe(), ago(now, next.start), next.answerText())
	}
	return c.describe()
}

func (c *call) describe() string {
	if c.kind == kindMark {
		return c.name
	}
	status := c.result.String()
	if c.error != "" {
		status = c.error
	}
	took := c.took.Round(time.Microsecond)
	if c.bank == 0 {
		return fmt.Sprintf("%s %s %v %s", c.kind, c.name, took, status)
	}
	set := fmt.Sprintf("set %d bank %d", c.set, c.bank)
	if c.kind == kindWrite {
		return fmt.Sprintf("%s write %v %s", set, took, status)
	}
	return set + " " + c.answerText()
}

func (c *call) answerText() string {
	what := "answer"
	if c.drain {
		what = "drain"
	}
	answer := c.name
	switch {
	case c.result == resultTimeout:
		answer = "none"
	case c.result == resultFailed:
		answer = c.error
	case c.answer == 0xff:
		answer = "32 ff"
	case c.answer != 0:
		answer = fmt.Sprintf("bank %d", c.answer)
	}
	text := fmt.Sprintf("%s %s %v", what, answer, c.took.Round(time.Microsecond))
	if !c.drain && (c.elapsed-c.took).Round(time.Microsecond) > 0 {
		text += fmt.Sprintf(" (%v after write)", c.elapsed.Round(time.Microsecond))
	}
	return text
}
