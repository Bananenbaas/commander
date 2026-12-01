// SPDX-License-Identifier: GPL-2.0-or-later

package g703

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// The SHA-256 of the test data, and of sector 1 after the write made on
// 2026-11-30 (Scroll Lock on Back).
const (
	hashSector0000   = "3e84dcce173e456c628849dac129d8b3b278d1922d4e79e9da475aec307fd8b2"
	hashSector0001   = "0ec890edacc0b186296f9e87a7a7bdb9957c52fa0ecd67d3ca1b9be258489dca"
	hashSector0101   = "fea88185c628ae52d2ab1d6217002f407937bb7722355dddf2c8ba3003ae1bf4"
	hashScrollOnBack = "6b868c14f3a9aaed93e07c1b533e53723995cdb437327b2a7d34678656df86e9"
)

// load reads a file of testdata.
func load(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func sum(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// measured parses sector 1 as read on 2026-11-30.
func measured(t *testing.T) *Profile {
	t.Helper()
	p, err := Parse(load(t, "sector-0001.bin"))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// differ lists the offsets where a and b differ.
func differ(a, b []byte) []int {
	var out []int
	for i := range min(len(a), len(b)) {
		if a[i] != b[i] {
			out = append(out, i)
		}
	}
	return out
}

func sameInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestTestDataIsTheMeasuredOne(t *testing.T) {
	for name, want := range map[string]string{
		"sector-0000.bin": hashSector0000,
		"sector-0001.bin": hashSector0001,
		"sector-0101.bin": hashSector0101,
	} {
		if got := sum(load(t, name)); got != want {
			t.Errorf("%s: SHA-256 %s, want %s", name, got, want)
		}
	}
}

func TestCRC(t *testing.T) {
	if got := CRC([]byte("123456789")); got != 0x29b1 {
		t.Errorf("CRC of 123456789 = %04x, want 29b1", got)
	}
	if got := CRC(load(t, "sector-0001.bin")[:253]); got != 0x2cac {
		t.Errorf("CRC of sector 1 = %04x, want 2cac", got)
	}
	if got := CRC(load(t, "sector-0000.bin")[:253]); got != 0x4037 {
		t.Errorf("CRC of sector 0 = %04x, want 4037", got)
	}
}

func TestCheck(t *testing.T) {
	for _, name := range []string{"sector-0001.bin", "sector-0000.bin"} {
		if err := Check(load(t, name)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := Check(load(t, "sector-0101.bin")); !errors.Is(err, ErrCRC) {
		t.Errorf("sector 0101: %v, want ErrCRC", err)
	}
	s := load(t, "sector-0001.bin")
	if err := Check(s[:254]); !errors.Is(err, ErrSize) {
		t.Errorf("254 bytes: %v, want ErrSize", err)
	}
	if err := Check(append(bytes.Clone(s), 0)); !errors.Is(err, ErrSize) {
		t.Errorf("256 bytes: %v, want ErrSize", err)
	}
	s[100] ^= 0x01
	if err := Check(s); !errors.Is(err, ErrCRC) {
		t.Errorf("a flipped byte: %v, want ErrCRC", err)
	}
}

func TestParseTheMeasuredProfile(t *testing.T) {
	p := measured(t)
	if p.RateMillis() != 1 {
		t.Errorf("rate %d, want 1", p.RateMillis())
	}
	if p.DefaultStep() != 1 {
		t.Errorf("default step %d, want 1", p.DefaultStep())
	}
	if p.ShiftStep() != 0 {
		t.Errorf("shift step %d, want 0", p.ShiftStep())
	}
	if got := p.DPI(); got != [DPISteps]uint16{400, 800, 1600, 3200, 0} {
		t.Errorf("DPI %v", got)
	}
	masks := []uint16{MouseLeft, MouseRight, MouseMiddle, MouseBack, MouseForward}
	for i, m := range masks {
		b := p.Button(i)
		if b.Kind != KindMouse || b.Button != m {
			t.Errorf("button %d = %+v, want the mouse button %04x", i, b, m)
		}
	}
	if b := p.Button(ButtonDPI); b.Kind != KindDPI || b.DPI != DPICycle {
		t.Errorf("DPI button = %+v, want cycle", b)
	}
}

func TestParseRefuses(t *testing.T) {
	s := load(t, "sector-0001.bin")
	if _, err := Parse(s[:200]); !errors.Is(err, ErrSize) {
		t.Errorf("200 bytes: %v", err)
	}
	s[3] ^= 0x10
	if _, err := Parse(s); !errors.Is(err, ErrCRC) {
		t.Errorf("a flipped byte: %v", err)
	}
}

func TestRoundTripChangesNothing(t *testing.T) {
	s := load(t, "sector-0001.bin")
	p := measured(t)
	if !bytes.Equal(p.Bytes(), s) {
		t.Fatal("Parse then Bytes differs")
	}
	for i := range Buttons {
		if err := p.SetButton(i, p.Button(i)); err != nil {
			t.Fatalf("button %d: %v", i, err)
		}
	}
	if err := p.SetDPI(p.DPI()); err != nil {
		t.Fatal(err)
	}
	if err := p.SetDefaultStep(p.DefaultStep()); err != nil {
		t.Fatal(err)
	}
	if err := p.SetRateMillis(p.RateMillis()); err != nil {
		t.Fatal(err)
	}
	if d := differ(p.Bytes(), s); len(d) != 0 {
		t.Fatalf("setting what was read changed the offsets %v", d)
	}
}

func TestScrollLockOnBack(t *testing.T) {
	s := load(t, "sector-0001.bin")
	p := measured(t)
	if err := p.SetButton(ButtonBack, Binding{Kind: KindKey, Usage: 0x47}); err != nil {
		t.Fatal(err)
	}
	got := p.Bytes()
	for _, i := range differ(got, s) {
		if (i < 44 || i > 47) && i < 253 {
			t.Errorf("offset %d changed", i)
		}
	}
	if !bytes.Equal(got[44:48], []byte{0x80, 0x02, 0x00, 0x47}) {
		t.Errorf("binding % x", got[44:48])
	}
	if !bytes.Equal(got[253:], []byte{0x79, 0x37}) {
		t.Errorf("CRC % x, want 79 37", got[253:])
	}
	if h := sum(got); h != hashScrollOnBack {
		t.Errorf("SHA-256 %s, want %s", h, hashScrollOnBack)
	}
}

func TestAnEditChangesOnlyItsBytes(t *testing.T) {
	s := load(t, "sector-0001.bin")
	p := measured(t)
	if err := p.SetDefaultStep(2); err != nil {
		t.Fatal(err)
	}
	if d := differ(p.Bytes(), s); !sameInts(d, []int{1, 253, 254}) {
		t.Errorf("a default step of 2 changed the offsets %v", d)
	}

	p = measured(t)
	if err := p.SetDPI([DPISteps]uint16{400, 800, 1600}); err != nil {
		t.Fatal(err)
	}
	if d := differ(p.Bytes(), s); !sameInts(d, []int{9, 10, 253, 254}) {
		t.Errorf("removing a DPI step changed the offsets %v", d)
	}
}

// withSteps is the measured profile with its default and shift step set in
// the bytes.
func withSteps(t *testing.T, def, shift byte) *Profile {
	t.Helper()
	s := load(t, "sector-0001.bin")
	s[1], s[2] = def, shift
	crc := CRC(s[:253])
	s[253], s[254] = byte(crc>>8), byte(crc)
	p, err := Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestSetDPIRules(t *testing.T) {
	refused := map[string][DPISteps]uint16{
		"all zero":                 {},
		"a zero between two steps": {400, 0, 1600},
		"the default step removed": {400},
	}
	for name, steps := range refused {
		p := measured(t)
		before := p.Bytes()
		if err := p.SetDPI(steps); err == nil {
			t.Errorf("%s: no error", name)
		}
		if !bytes.Equal(p.Bytes(), before) {
			t.Errorf("%s: the profile changed", name)
		}
	}

	p := withSteps(t, 1, 3)
	if err := p.SetDPI([DPISteps]uint16{400, 800, 1600}); err != nil {
		t.Fatal(err)
	}
	if p.ShiftStep() != 1 {
		t.Errorf("shift step %d, want the default step 1", p.ShiftStep())
	}
	if p.DefaultStep() != 1 {
		t.Errorf("default step %d", p.DefaultStep())
	}

	p = measured(t)
	if err := p.SetDPI([DPISteps]uint16{800, 800, 3200, 3200, 400}); err != nil {
		t.Errorf("a step given twice: %v", err)
	}
}

func TestSetDefaultStepRules(t *testing.T) {
	for _, i := range []int{4, -1, 5} {
		p := measured(t)
		before := p.Bytes()
		if err := p.SetDefaultStep(i); err == nil {
			t.Errorf("default step %d: no error", i)
		}
		if !bytes.Equal(p.Bytes(), before) {
			t.Errorf("default step %d: the profile changed", i)
		}
	}
}

func TestSetRateMillis(t *testing.T) {
	p := measured(t)
	if err := p.SetRateMillis(0); err == nil {
		t.Error("a rate of 0 was taken")
	}
	if err := p.SetRateMillis(2); err != nil || p.RateMillis() != 2 {
		t.Errorf("rate 2: %v, %d", err, p.RateMillis())
	}
}

func TestBytesIsACopy(t *testing.T) {
	p := measured(t)
	b := p.Bytes()
	b[0], b[44] = 0x7f, 0x00
	if p.RateMillis() != 1 || p.Button(ButtonBack).Button != MouseBack {
		t.Fatal("changing what Bytes returned changed the profile")
	}
	s := load(t, "sector-0001.bin")
	q, err := Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	s[0] = 0x7f
	if q.RateMillis() != 1 {
		t.Fatal("changing the bytes given to Parse changed the profile")
	}
}
