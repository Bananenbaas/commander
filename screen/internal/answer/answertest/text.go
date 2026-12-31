// SPDX-License-Identifier: GPL-2.0-or-later

package answertest

import (
	"fmt"
	"strings"
	"testing"
)

const (
	Text   = "SER1AL9876XYZW"
	window = 4
)

func Fill(length int) []byte {
	b := make([]byte, length)
	for i := range b {
		b[i] = Text[i%len(Text)]
	}
	return b
}

func Fullest(example []byte, seal func([]byte), accepted func([]byte) bool) []byte {
	b := append([]byte{}, example...)
	for i := range b {
		next := append([]byte{}, b...)
		next[i] = Text[i%len(Text)]
		if seal != nil {
			seal(next)
		}
		if accepted(next) {
			b = next
		}
	}
	return b
}

func forms(s string) []string {
	spaced := func(format, between string) string {
		parts := make([]string, len(s))
		for i := range s {
			parts[i] = fmt.Sprintf(format, s[i])
		}
		return strings.Join(parts, between)
	}
	return []string{
		s, spaced("%02x", " "), spaced("%02x", ""), spaced("%02x 00", " "), spaced("%d", ", "), spaced("%d", "."), spaced("%d", " "), spaced("%c", " "),
	}
}

func Find(s string) string {
	s = strings.ToUpper(s)
	twice := Text + Text
	for i := range Text {
		for _, form := range forms(twice[i : i+window]) {
			if strings.Contains(s, strings.ToUpper(form)) {
				return form
			}
		}
	}
	return ""
}

func Absent(t *testing.T, where, s string) {
	t.Helper()
	if found := Find(s); found != "" {
		t.Errorf("%s has %q in it:\n%s", where, found, lineWith(s, found))
	}
}

func lineWith(s, part string) string {
	for line := range strings.SplitSeq(s, "\n") {
		if strings.Contains(strings.ToUpper(line), strings.ToUpper(part)) {
			return line
		}
	}
	return ""
}
