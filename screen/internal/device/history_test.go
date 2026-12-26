// SPDX-License-Identifier: GPL-2.0-or-later

package device

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestHistoryKeepsOnlyCommandNames(t *testing.T) {
	c := newClock()
	var lines []string
	tr := newTestTrace(c, &lines)
	f := &Fake{}
	d := tr.Wrap(f, "run")
	d.SetFeature([]byte{0x29, 0xab, 0xcd})
	c.add(16 * time.Second)
	start := c.now()
	f.QueueInput([]byte{1, 0xab, 0xcd, 0xef}, []byte{0x33, 0xab, 0xcd, 0xef, 1, 2, 3, 1},
		[]byte{3, 0, 0x31, 1, 0xab}, []byte{3, 0, 1, 0xcd})
	for range 4 {
		d.ReadInput(0)
	}
	d.WriteStream([64]byte{0xa5, 0x3e, 0xab, 0xcd})
	d.WriteStream([64]byte{0xa3, 0, 0xab, 0xcd})
	f.FailAt(OpGetFeature, 1, errors.New("read failed"))
	d.GetFeature(0x11, 348)
	d.GetFeature(0x11, 348)
	tr.LightingPause(true, 0)
	tr.LightingPause(false, 50*time.Millisecond)
	tr.Mark("program private.exe ended")
	lines = nil
	tr.History(start)
	got := strings.Join(lines, "\n")
	for _, want := range []string{"input report", "input touch", "input redraw", "input profile", "stream picture",
		"stream mixer", "read failed", "lighting paused", "lock key released"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %s", want, got)
		}
	}
	if strings.Count(got, "get lighting") != 2 {
		t.Errorf("missing retry in %s", got)
	}
	for _, secret := range []string{"ab", "cd", "ef", "private", "buttons", "position", "key 1"} {
		if strings.Contains(got, secret) {
			t.Errorf("history contains %q: %s", secret, got)
		}
	}
	t.Log("\n" + got)
}

type slowDeviceForHistory struct {
	slowDevice
}

func (d *slowDeviceForHistory) ReadStream(timeout time.Duration) ([64]byte, error) {
	d.c.add(timeout)
	return [64]byte{}, ErrTimeout
}

func TestHistoryOfLighting(t *testing.T) {
	c := newClock()
	var lines []string
	tr := newTestTrace(c, &lines)
	d := tr.Wrap(&slowDeviceForHistory{slowDevice{c: c, delay: time.Millisecond}}, "run")
	for range 2 {
		d.WriteStream(streamFrame(0xa1, 1))
		c.add(time.Millisecond)
		d.ReadStream(time.Millisecond)
	}
	tr.Missed()
	got := strings.Join(lines, "\n")
	for _, want := range []string{"set 1 bank 1", "set 2 bank 1", "none", "-6ms", "-4ms"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %s", want, got)
		}
	}
}

func TestHistoryIgnoresKeyAndTouchData(t *testing.T) {
	c := newClock()
	record := func(secret byte) string {
		var lines []string
		tr := newTestTrace(c, &lines)
		f := &Fake{}
		d := tr.Wrap(f, "run")
		f.QueueInput([]byte{1, secret, secret, secret, secret, secret, secret, secret},
			[]byte{0x33, secret, secret, secret, secret, secret, secret, secret},
			[]byte{3, 0, 0x31, 1, secret}, []byte{3, 0, 0xf1, 1, secret, secret, secret})
		recordSet(tr, c.now(), func(bank byte) {
			if bank <= 4 {
				d.ReadInput(0)
			}
		})
		tr.History(c.now())
		tr.Missed()
		tr.Recent("privacy")
		return strings.Join(lines, "\n")
	}
	first, second := record(1), record(0xb7)
	if first != second || !strings.Contains(first, "input touch") || !strings.Contains(first, "input report") {
		t.Errorf("different keys and touch positions should give identical logs:\n%s\n%s", first, second)
	}
}

func TestRecordingABankDoesNotAllocate(t *testing.T) {
	tr := NewTrace(nil)
	d := tr.Wrap(nopDevice{}, "run")
	if n := testing.AllocsPerRun(1000, func() {
		d.WriteStream(streamFrame(0xa1, 1))
		d.ReadStream(time.Millisecond)
	}); n != 0 {
		t.Errorf("%v allocations per bank", n)
	}
}

type retryDevice struct {
	nopDevice
	c *clock
}

func (d *retryDevice) GetFeature(id byte, n int) ([]byte, error) {
	return d.readFeature(id, n, nil)
}

func (d *retryDevice) readFeature(id byte, n int, trace *Trace) ([]byte, error) {
	return readFeature(id, n, 1044, trace.featureReads(id, func(buf []byte) error {
		d.c.add(time.Millisecond)
		if len(buf) < 64 {
			return errors.New("short read failed")
		}
		return nil
	}))
}

func TestHistoryIncludesTheLongerFeatureRetry(t *testing.T) {
	c := newClock()
	var lines []string
	tr := newTestTrace(c, &lines)
	d := tr.Wrap(&retryDevice{c: c}, "run")
	if r, err := d.GetFeature(5, 4); err != nil || len(r) != 4 {
		t.Fatalf("read returned %d bytes, %v", len(r), err)
	}
	tr.History(time.Time{})
	got := strings.Join(lines, "\n")
	if strings.Count(got, "get selection") != 2 || !strings.Contains(got, "-2ms get selection 1ms short read failed") ||
		!strings.Contains(got, "-1ms get selection 1ms ok") {
		t.Errorf("missing separate attempts:\n%s", got)
	}
	if len(tr.entries()) != 2 {
		t.Error("want the open and one successful read in the folded trace")
	}
}

func TestHistoryLimits(t *testing.T) {
	c := newClock()
	var lines []string
	tr := newTestTrace(c, &lines)
	d := tr.Wrap(&Fake{}, "run")
	for i := 0; i < 10000; i++ {
		d.ReadInput(0)
	}
	tr.History(time.Time{})
	if len(lines) > 300 || !strings.Contains(lines[0], "lines left out") {
		t.Errorf("%d lines after 10000 calls", len(lines))
	}
	lines = nil
	for _, at := range []int{0, 1, 60, 540, 600, 659, 719, 1200} {
		c.t = newClock().t.Add(time.Duration(at) * time.Second)
		tr.Missed()
	}
	if got := strings.Count(strings.Join(lines, "\n"), "history: missed lighting answer"); got != 3 {
		t.Errorf("printed %d histories, want 3", got)
	}
}

func recordSet(tr *Trace, start time.Time, during func(byte)) {
	h := &tr.history
	for bank := byte(1); bank <= 6; bank++ {
		h.record(kindWrite, [3]byte{0xa1, bank}, start, time.Millisecond, resultOK, "")
		if during != nil {
			during(bank)
		}
		h.record(kindRead, [3]byte{0x32, bank}, start.Add(time.Millisecond), 2*time.Millisecond, resultOK, "")
		start = start.Add(3 * time.Millisecond)
	}
	(&traced{t: tr}).LightEnd()
}

func TestHistoryBeforeHeldKey(t *testing.T) {
	for _, delay := range []time.Duration{10 * time.Second, 2 * time.Minute} {
		c := newClock()
		var lines []string
		tr := newTestTrace(c, &lines)
		press := c.now().Add(time.Minute)
		for second := 0; second < 60+int(delay.Seconds()); second++ {
			for frame := range 30 {
				start := c.now().Add(time.Duration(frame) * time.Second / 30)
				recordSet(tr, start, nil)
				if delay == 2*time.Minute {
					tr.history.record(kindInput, [3]byte{}, start.Add(19*time.Millisecond), time.Millisecond, resultTimeout, "")
				}
			}
			if second == 59 {
				tr.history.record(kindInput, [3]byte{notifyReport, 0, 1}, press.Add(-time.Millisecond), time.Millisecond, resultOK, "")
			}
			c.add(time.Second)
		}
		if delay == 2*time.Minute && tr.history.size < 150*60 {
			t.Errorf("only %d entries with 60 per second", tr.history.size)
		}
		tr.History(press.Add(-15 * time.Second))
		got := strings.Join(lines, "\n")
		if !strings.Contains(got, "input profile") || len(lines) > 300 {
			t.Errorf("after %v: %d lines, profile at press present: %v", delay, len(lines), strings.Contains(got, "input profile"))
		}
		if delay == 10*time.Second && !strings.Contains(got, "-25000ms sets 1351 to 1800 ok, slowest answer 2ms") {
			t.Errorf("missing the 15 seconds before the press: %s", lines[1])
		}
	}
}

func TestHistoryKeepsTheWholeMissedSet(t *testing.T) {
	c := newClock()
	var lines []string
	tr := newTestTrace(c, &lines)
	d := tr.Wrap(&Fake{}, "run").(*traced)
	for i := 1; i <= 2100; i++ {
		start := c.now()
		if i == 1651 {
			for bank := byte(1); bank <= 6; bank++ {
				tr.history.record(kindWrite, [3]byte{0xa1, bank}, start, time.Millisecond, resultOK, "")
				if bank == 3 {
					tr.history.record(kindRead, [3]byte{}, start.Add(time.Millisecond), 300*time.Millisecond, resultTimeout, "")
					start = start.Add(301 * time.Millisecond)
					continue
				}
				tr.history.record(kindRead, [3]byte{0x32, bank}, start.Add(time.Millisecond), 2*time.Millisecond, resultOK, "")
				start = start.Add(3 * time.Millisecond)
			}
			d.LightDrain()
			tr.history.record(kindRead, [3]byte{0x32, 3}, start, time.Millisecond, resultOK, "")
			d.LightEnd()
			c.add(317 * time.Millisecond)
		} else {
			recordSet(tr, start, nil)
		}
		c.add(time.Second / 30)
	}
	tr.History(c.now().Add(-25 * time.Second))
	got := strings.Join(lines, "\n")
	t.Log("\n" + got)
	if tr.history.size != 2099+13 || strings.Count(got, "set 1651 bank") != 7 ||
		!strings.Contains(got, "answer none 300ms") || !strings.Contains(got, "drain bank 3") {
		t.Errorf("want all calls of set 1651, got %d entries", tr.history.size)
	}
}

func TestHistoryBetweenBanks(t *testing.T) {
	c := newClock()
	var lines []string
	tr := newTestTrace(c, &lines)
	for range historySize - 4 {
		tr.history.add(call{start: c.now(), kind: kindInput})
	}
	start := c.now().Add(time.Second)
	recordSet(tr, start, func(bank byte) {
		switch bank {
		case 2:
			tr.history.record(kindInput, [3]byte{touchReport, 0xab, 0xcd}, start.Add(4*time.Millisecond), 0, resultOK, "")
		case 4:
			tr.history.record(kindInput, [3]byte{notifyReport, 0, 1}, start.Add(10*time.Millisecond), 0, resultOK, "")
		}
	})
	recordSet(tr, start.Add(time.Second), nil)
	c.add(3 * time.Second)
	tr.History(start)
	if len(lines) != 6 || !strings.Contains(lines[1], "set 1 ok") || !strings.Contains(lines[2], "input touch") ||
		!strings.Contains(lines[3], "input profile") || !strings.Contains(lines[4], "set 2 ok") {
		t.Errorf("unexpected order:\n%s", strings.Join(lines, "\n"))
	}
}

func TestHistorySpace(t *testing.T) {
	n := reflect.TypeFor[history]().Size()
	t.Logf("%d bytes", n)
	if n > 1000000 {
		t.Errorf("history uses %d bytes", n)
	}
}

func TestHistoryLimitsAroundPressAndMiss(t *testing.T) {
	c := newClock()
	var lines []string
	tr := newTestTrace(c, &lines)
	start := c.now()
	for i := range 1000 {
		head := [3]byte{}
		switch i {
		case 500:
			head = [3]byte{touchReport}
		case 999:
			head = [3]byte{notifyReport, 0, 1}
		}
		tr.history.record(kindInput, head, c.now(), 0, resultOK, "")
		c.add(30 * time.Millisecond)
	}
	tr.History(start)
	if len(lines) > 300 || !strings.Contains(strings.Join(lines, "\n"), "input touch") || !strings.Contains(lines[0], "702 lines left out") {
		t.Errorf("held key: %d lines, header %s", len(lines), lines[0])
	}
	lines = nil
	tr.Missed()
	if len(lines) > 300 || !strings.Contains(lines[len(lines)-2], "input profile") || !strings.Contains(lines[0], "702 lines left out") {
		t.Errorf("miss: %d lines, header %s", len(lines), lines[0])
	}
}

func TestHistoryKeepsUnhealthySets(t *testing.T) {
	for _, fault := range []string{"32 ff", "wrong", "late", "write", "read", "deadline", "drain"} {
		t.Run(fault, func(t *testing.T) {
			c := newClock()
			tr := newTestTrace(c, nil)
			f := &Fake{}
			d := tr.Wrap(f, "run").(*traced)
			for bank := byte(1); bank <= 6; bank++ {
				if bank == 3 && fault == "write" {
					f.FailAt(OpWriteStream, 3, errors.New("write failed"))
				}
				d.WriteStream(streamFrame(0xa1, bank))
				answer := bank
				if bank == 3 {
					switch fault {
					case "32 ff":
						answer = 0xff
					case "wrong":
						answer = 2
					case "late":
						c.add(301 * time.Millisecond)
					case "read":
						f.FailAt(OpReadStream, 3, errors.New("read failed"))
					case "deadline":
						d.LightDeadline()
					}
				}
				f.QueueStream(streamFrame(0x32, answer))
				d.ReadStream(300 * time.Millisecond)
			}
			if fault == "drain" {
				d.LightDrain()
			}
			d.LightEnd()
			want := 12
			if fault == "deadline" {
				want++
			}
			if tr.history.size != want {
				t.Errorf("%d entries, want %d", tr.history.size, want)
			}
		})
	}
}

func TestHealthySetSpaceAndTiming(t *testing.T) {
	c := newClock()
	var lines []string
	tr := newTestTrace(c, &lines)
	d := tr.Wrap(nopDevice{}, "run").(*traced)
	if n := testing.AllocsPerRun(1000, func() { recordSet(tr, c.now(), nil) }); n != 0 {
		t.Errorf("%v allocations per set", n)
	}
	start := c.now().Add(time.Second)
	c.add(time.Second)
	for bank := byte(1); bank <= 6; bank++ {
		d.WriteStream(streamFrame(0xa1, bank))
		c.add(time.Duration(bank) * time.Millisecond)
		tr.history.record(kindRead, [3]byte{0x32, bank}, c.now(), time.Millisecond, resultOK, "")
		c.add(time.Millisecond)
	}
	d.LightEnd()
	h := &tr.history
	last := h.ring[h.next-1]
	if h.size != 1002 || last.start != start || last.took != 27*time.Millisecond || last.elapsed != 7*time.Millisecond {
		t.Errorf("got %d entries, last %+v", h.size, last)
	}
	tr.History(time.Time{})
	if len(lines) != 3 || !strings.Contains(lines[1], "sets 1 to 1002 ok, slowest answer 7ms") {
		t.Errorf("wrong range or timing: %s", strings.Join(lines, "\n"))
	}
}
