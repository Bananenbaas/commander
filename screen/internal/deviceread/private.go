// SPDX-License-Identifier: GPL-2.0-or-later

package deviceread

import (
	"fmt"
	"strings"
)

const (
	textNamesLeftOut  = "The names of the profiles and the keys set on the buttons are left out of this report. Their bytes are shown as xx."
	textMemoryLeftOut = "The test doesn't know where this device keeps the names of its profiles, so its profile memory is left out of this report. Those bytes are shown as xx."
)

const (
	profileSize    = 255
	profileCRCAt   = 253
	profileNameAt  = 160
	profileNameEnd = 208
	bindingsAt     = 32
	bindingLen     = 4
	directoryEnd   = maxSectors * 4
)

func knownProfiles(memory, format byte, size int) bool {
	return memory == 1 && format >= 2 && format <= 4 && size == profileSize
}

func (s *session) answerText(id uint16, fn byte, params, answer []byte) string {
	if id != featOnboard || fn != onboardRead {
		return fmt.Sprintf("% x", answer)
	}
	sector := uint16(params[0])<<8 | uint16(params[1])
	off := int(params[2])<<8 | int(params[3])
	parts := make([]string, len(answer))
	for i, x := range answer {
		parts[i] = "xx"
		if s.known && shownInMemory(sector, off, i, answer) {
			parts[i] = fmt.Sprintf("%02x", x)
		}
	}
	return strings.Join(parts, " ")
}

func shownInMemory(sector uint16, off, i int, chunk []byte) bool {
	at := off + i
	switch {
	case at >= profileCRCAt:
		return false
	case sector == 0:
		return at < directoryEnd
	case at < bindingsAt || at >= profileNameEnd:
		return true
	case at >= profileNameAt:
		return false
	}
	start := at - at%bindingLen - off
	return at%bindingLen < 2 || start >= 0 && start+bindingLen <= len(chunk) && plainBinding(chunk[start], chunk[start+1])
}

func plainBinding(kind, sub byte) bool {
	const button, mouse, special, none = 0x80, 0x01, 0x90, 0xff
	return kind == button && sub == mouse || kind == special || kind == none && sub == none
}

func razerAnswerText(answer []byte, match bool) string {
	if match {
		return fmt.Sprintf("% x", answer)
	}
	return fmt.Sprintf("% x + %d bytes left out", answer[:razerArgsAt], len(answer)-razerArgsAt)
}
