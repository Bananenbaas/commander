// SPDX-License-Identifier: GPL-2.0-or-later

package deviceread

import (
	"errors"
	"fmt"

	"github.com/Bananenbaas/commander/screen/internal/answer"
	"github.com/Bananenbaas/commander/screen/internal/g703"
)

const (
	textNamesLeftOut  = "The names of the profiles and the keys set on the buttons are left out of this report. Their bytes are shown as xx."
	textMemoryLeftOut = "The test doesn't know where this device keeps the names of its profiles, so it didn't read its profile memory."
)

const (
	profileSize    = 255
	profileCRCAt   = 253
	profileNameAt  = 160
	profileNameEnd = 208
	bindingsAt     = 32
	bindingLen     = 4
	ledsAt         = 208
	ledLen         = 11
	ledCount       = 4
	ledEffectMost  = 0x1f
	rateMost       = 8
	entryLen       = 4
	directoryEnd   = maxSectors * entryLen
	memoryRow      = 16
)

func knownProfiles(memory, format byte, size int) bool {
	return memory == 1 && format >= 2 && format <= 4 && size == profileSize
}

func (s *session) sectorRule(sector uint16) answer.Rule {
	sum := answer.Span{From: profileCRCAt, To: profileSize}
	r := answer.Rule{Need: profileSize, Known: profileKnown, Hides: profileKeys, Secret: []answer.Span{sum, {From: profileNameAt, To: profileNameEnd}}}
	check := checkProfile
	if sector == 0 {
		check = s.checkDirectory
		r.Known, r.Hides, r.Secret = directoryKnown, nil, []answer.Span{sum}
	}
	r.Check = func(b []byte) error {
		if g703.CRC(b[:profileCRCAt]) != uint16(b[profileCRCAt])<<8|uint16(b[profileCRCAt+1]) {
			return errors.New("its checksum is wrong")
		}
		return check(b)
	}
	return r
}

func directoryEntries(b []byte) int {
	n := 0
	for n < maxSectors && (b[n*entryLen] != 0xff || b[n*entryLen+1] != 0xff) {
		n++
	}
	return n
}

func (s *session) checkDirectory(b []byte) error {
	for n := range directoryEntries(b) {
		e := b[n*entryLen:]
		if sector := int(e[0])<<8 | int(e[1]); sector < 1 || sector >= s.count || e[2] > 1 {
			return errors.New("it isn't a list of profiles")
		}
	}
	return nil
}

func directoryKnown(b []byte) []answer.Span {
	var out []answer.Span
	for n := range directoryEntries(b) {
		at := n * entryLen
		out = append(out, answer.Span{From: at, To: at + 3})
		if last := b[at+3]; last == 0 || last == 0xff {
			out = append(out, answer.Span{From: at + 3, To: at + entryLen})
		}
	}
	return out
}

func checkProfile(b []byte) error {
	if b[0] < 1 || b[0] > rateMost || b[1] >= g703.DPISteps {
		return errors.New("it isn't a profile the test knows")
	}
	return nil
}

func profileKnown(b []byte) []answer.Span {
	out := []answer.Span{{From: 0, To: 3}, {From: 13, To: 18}, {From: 28, To: bindingsAt}}
	for step := range g703.DPISteps {
		out = append(out, answer.Span{From: 3 + 2*step, To: 5 + 2*step})
	}
	out = append(out, answer.Span{From: bindingsAt, To: profileNameAt})
	for n := range ledCount {
		if at := ledsAt + n*ledLen; b[at] <= ledEffectMost || b[at] == 0xff {
			out = append(out, answer.Span{From: at, To: at + 1}, answer.Span{From: at + 1, To: at + 4}, answer.Span{From: at + 4, To: at + ledLen})
		}
	}
	return out
}

func profileKeys(b []byte) []answer.Span {
	var out []answer.Span
	for at := bindingsAt; at < profileNameAt; at += bindingLen {
		if n := bindingKnown(b[at], b[at+1]); n < bindingLen {
			out = append(out, answer.Span{From: at + n, To: at + bindingLen})
		}
	}
	return out
}

func bindingKnown(kind, sub byte) int {
	const macro, button, special, none = 0x00, 0x80, 0x90, 0xff
	const mouse, key, media = 0x01, 0x02, 0x03
	switch {
	case kind == button && sub == mouse, kind == special, kind == none && sub == none:
		return bindingLen
	case kind == button && (sub == key || sub == media):
		return 2
	case kind == macro:
		return 1
	}
	return 0
}

func (s *session) showSector(sector uint16, a answer.Answer) {
	for from, next := 0, 0; from < a.Size(); from = next {
		to := min(from+memoryRow, a.Size())
		for a.Only(from, to, 0xff) && to+memoryRow < a.Size() && a.Only(to, to+memoryRow, 0xff) {
			to += memoryRow
		}
		text := a.Part(from, to)
		if a.Only(from, to, 0xff) {
			text = fmt.Sprintf("%d x ff", to-from)
		}
		fmt.Fprintf(s.w, "sector %04x bytes %d to %d: %s\n", sector, from, to-1, text)
		next = to
	}
}
