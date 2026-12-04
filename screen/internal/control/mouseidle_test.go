// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"bytes"
	"testing"
)

// idleOf is the idle times of a mouse answer.
func idleOf(t *testing.T, m map[string]any) map[string]any {
	t.Helper()
	got, ok := profileOf(t, m)["idle"].(map[string]any)
	if !ok {
		t.Fatalf("no idle times in %v", m)
	}
	return got
}

// The mouse call gives the two idle times as the mouse holds them, in
// seconds: the factory 60 and 240, and whatever else the sector holds.
func TestMouseCallIdle(t *testing.T) {
	s, fm, _ := mouseService(t)
	got := idleOf(t, call(t, s, "mouse", `{"device":"g703"}`))
	if got["dimAfter"] != 60.0 || got["offAfter"] != 240.0 {
		t.Errorf("factory: %v, want 60 and 240", got)
	}
	// 90 s and 600 s, little endian.
	fm.Sectors[1] = sectorWith(fm.Sectors[1], 28, 0x5a, 0x00, 0x58, 0x02)
	got = idleOf(t, call(t, s, "mouse", `{"device":"g703"}`))
	if got["dimAfter"] != 90.0 || got["offAfter"] != 600.0 {
		t.Errorf("%v, want 90 and 600", got)
	}
}

// Saved idle times change bytes 28 to 31 and the check value only, and the
// answer carries them as read back.
func TestSaveMouseIdle(t *testing.T) {
	for _, c := range []struct {
		dim, off int
		want     []byte
	}{
		{60, 120, []byte{0x3c, 0x00, 0x78, 0x00}},
		{120, 240, []byte{0x78, 0x00, 0xf0, 0x00}},
		{300, 600, []byte{0x2c, 0x01, 0x58, 0x02}},
		{600, 60, []byte{0x58, 0x02, 0x3c, 0x00}},
	} {
		s, fm, _ := mouseService(t)
		before := bytes.Clone(fm.Sectors[1])
		p := profileOf(t, call(t, s, "mouse", `{"device":"g703"}`))
		p["idle"] = map[string]any{"dimAfter": c.dim, "offAfter": c.off}
		m := call(t, s, "saveMouse", saveMouseArgs(t, p))
		if m["ok"] != true || m["written"] != true {
			t.Fatalf("%d and %d: saveMouse answered %v", c.dim, c.off, m)
		}
		after := fm.Sectors[1]
		for i := range before {
			if before[i] != after[i] && (i < 28 || i > 31) && i != 253 && i != 254 {
				t.Errorf("%d and %d: byte %d changed", c.dim, c.off, i)
			}
		}
		if !bytes.Equal(after[28:32], c.want) {
			t.Errorf("%d and %d: bytes 28 to 31 % x, want % x", c.dim, c.off, after[28:32], c.want)
		}
		got := idleOf(t, m["mouse"].(map[string]any))
		if got["dimAfter"] != float64(c.dim) || got["offAfter"] != float64(c.off) {
			t.Errorf("%d and %d: after the save %v", c.dim, c.off, got)
		}
	}
}

// The profile handed back as the window got it keeps the factory 240 s:
// nothing is written. Without "idle" the times are kept as read too.
func TestSaveMouseIdleAsReadWritesNothing(t *testing.T) {
	s, fm, _ := mouseService(t)
	p := profileOf(t, call(t, s, "mouse", `{"device":"g703"}`))
	if m := call(t, s, "saveMouse", saveMouseArgs(t, p)); m["ok"] != true || m["written"] != false {
		t.Fatalf("saveMouse answered %v", m)
	}
	delete(p, "idle")
	setButton(p, 3, map[string]any{"kind": "key", "key": "ScrollLock"})
	if m := call(t, s, "saveMouse", saveMouseArgs(t, p)); m["ok"] != true || m["written"] != true {
		t.Fatalf("saveMouse answered %v", m)
	}
	if !bytes.Equal(fm.Sectors[1][28:32], []byte{0x3c, 0x00, 0xf0, 0x00}) {
		t.Errorf("bytes 28 to 31 % x", fm.Sectors[1][28:32])
	}
}

// A time that is not one of the four and not the one the mouse holds is
// the refusal "value", with nothing written.
func TestSaveMouseRefusesIdle(t *testing.T) {
	for _, c := range [][2]int{
		{0, 240}, {30, 240}, {59, 240}, {240, 240}, {601, 240}, {900, 240}, {-60, 240}, {65536 + 60, 240},
		{60, 0}, {60, 30}, {60, 90}, {60, 601}, {60, 3600}, {60, -1}, {60, 65536 + 120},
	} {
		s, fm, _ := mouseService(t)
		p := profileOf(t, call(t, s, "mouse", `{"device":"g703"}`))
		p["idle"] = map[string]any{"dimAfter": c[0], "offAfter": c[1]}
		m := call(t, s, "saveMouse", saveMouseArgs(t, p))
		if m["ok"] != false || m["refused"] != "value" {
			t.Errorf("%v: saveMouse answered %v", c, m)
		}
		if len(fm.Writes()) != 0 {
			t.Errorf("%v: %d write requests", c, len(fm.Writes()))
		}
	}
}
