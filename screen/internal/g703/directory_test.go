// SPDX-License-Identifier: GPL-2.0-or-later

package g703

import (
	"errors"
	"testing"
)

func TestParseDirectory(t *testing.T) {
	got, err := ParseDirectory(load(t, "sector-0000.bin"))
	if err != nil {
		t.Fatal(err)
	}
	want := []Entry{{1, true}, {2, false}, {3, false}, {4, false}, {5, false}}
	if len(got) != len(want) {
		t.Fatalf("%d entries: %+v", len(got), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("entry %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestParseDirectoryChecks(t *testing.T) {
	s := load(t, "sector-0000.bin")
	if _, err := ParseDirectory(s[:100]); !errors.Is(err, ErrSize) {
		t.Errorf("100 bytes: %v, want ErrSize", err)
	}
	s[2] = 0x00
	if _, err := ParseDirectory(s); !errors.Is(err, ErrCRC) {
		t.Errorf("a changed byte: %v, want ErrCRC", err)
	}
}

func TestParseDirectoryWithoutAnEnd(t *testing.T) {
	s := make([]byte, SectorSize)
	for i := range s {
		s[i] = byte(i%4 + 1) // 01 02 03 04: sector 0102, enabled
	}
	crc := CRC(s[:253])
	s[253], s[254] = byte(crc>>8), byte(crc)
	got, err := ParseDirectory(s)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 253/4 {
		t.Fatalf("%d entries, want %d", len(got), 253/4)
	}
	for _, e := range got {
		if e != (Entry{Sector: 0x0102, Enabled: true}) {
			t.Fatalf("entry %+v", e)
		}
	}
}
