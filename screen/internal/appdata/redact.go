// SPDX-License-Identifier: GPL-2.0-or-later

package appdata

import (
	"os"
	"sync/atomic"
	"unicode"
	"unicode/utf8"
)

// Logs are pasted into public bug reports, and the default folders lie under
// the user's profile folder, whose name is often a real name. So every line
// that goes to a log file passes redactor first: the profile folder is
// replaced by homeToken (and the rest of the path stays). The one place is
// logFile.Write, which every log of Commander (commander.log, the detailed
// lines that go there, and window.log) is written through.

// userHome is where the profile folder comes from; tests replace it.
var userHome = os.UserHomeDir

// homeRedactor replaces one profile folder in lines of text.
type homeRedactor struct {
	pat    []rune // the folder; sepMark stands for a separator
	lo, up byte   // the first byte of the folder, in both cases
}

// sepMark stands for a path separator in homeRedactor.pat (Windows only).
const sepMark rune = -1

// redactor is the redactor of this process, made from the profile folder
// at the first line; nil until then, and a redactor with no pattern when
// there is nothing to replace.
var redactor atomic.Pointer[homeRedactor]

// redact returns line with the profile folder replaced. A line with no
// match comes back as it is, without a copy.
func redact(line []byte) []byte {
	r := redactor.Load()
	if r == nil {
		home, _ := userHome()
		r = newHomeRedactor(home)
		if !redactor.CompareAndSwap(nil, r) {
			r = redactor.Load()
		}
	}
	return r.apply(line)
}

// newHomeRedactor makes the redactor of the folder home. An empty home, one
// shorter than 4 characters and a bare root (C:\ or /) replace nothing.
func newHomeRedactor(home string) *homeRedactor {
	home = trimSeps(home)
	if len(home) < 4 {
		return &homeRedactor{}
	}
	var pat []rune
	for _, c := range home {
		if isSep(c) && homeFoldsCase {
			c = sepMark
		}
		pat = append(pat, c)
	}
	first := home[:1]
	r := &homeRedactor{pat: pat, lo: first[0], up: first[0]}
	if homeFoldsCase {
		r.lo, r.up = lower(first[0]), upper(first[0])
	}
	return r
}

func lower(b byte) byte {
	if b >= 'A' && b <= 'Z' {
		return b + 32
	}
	return b
}

func upper(b byte) byte {
	if b >= 'a' && b <= 'z' {
		return b - 32
	}
	return b
}

func trimSeps(s string) string {
	for len(s) > 0 && isSep(rune(s[len(s)-1])) {
		s = s[:len(s)-1]
	}
	return s
}

// sameRune reports whether a and b are the same character, ignoring case
// where the system's paths do.
func sameRune(a, b rune) bool {
	if a == b {
		return true
	}
	return homeFoldsCase && unicode.ToLower(a) == unicode.ToLower(b)
}

func isAlnum(b byte) bool {
	return b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
}

// endsFolder reports whether the folder may end before s[j]: a separator,
// a quote, white space or punctuation that closes a path in a sentence. A
// dot counts only when no letter or digit follows it (name.old is another
// name).
func endsFolder(s []byte, j int) bool {
	b := s[j]
	switch b {
	case '"', '\'', ' ', '\t', '\r', '\n', ':', ',', ';', ')', ']', '}', '>':
		return true
	case '.':
		return j+1 >= len(s) || !isAlnum(s[j+1])
	}
	return isSep(rune(b))
}

// startsFolder reports whether a folder may start at s[i]. On Windows it
// always may: the folder starts with a drive letter and a colon, which is
// never the continuation of a longer path, so it is replaced whatever
// stands before it. Elsewhere it starts with "/", which can continue a
// longer path: a match right after a letter, a digit, ".", "_" or "-" is
// refused (so /var/root is not taken for the home /root, which would
// corrupt it). That leaves -I/home/ann unreplaced there; this is accepted,
// because the other choice damages longer paths.
func startsFolder(s []byte, i int) bool {
	if homeFoldsCase || i == 0 {
		return true
	}
	b := s[i-1]
	return !(isAlnum(b) || b == '.' || b == '_' || b == '-')
}

// match returns where the folder ends in s when it starts at i, or -1.
func (r *homeRedactor) match(s []byte, i int) int {
	j := i
	for _, h := range r.pat {
		if j >= len(s) {
			return -1
		}
		if h == sepMark {
			switch s[j] {
			case '/':
				j++
			case '\\':
				j++
				if j < len(s) && s[j] == '\\' { // as inside %q text
					j++
				}
			default:
				return -1
			}
			continue
		}
		c, size := utf8.DecodeRune(s[j:])
		if !sameRune(c, h) {
			return -1
		}
		j += size
	}
	if j < len(s) && !endsFolder(s, j) {
		return -1
	}
	return j
}

// apply is redact for this folder.
func (r *homeRedactor) apply(line []byte) []byte {
	if len(r.pat) == 0 {
		return line
	}
	var out []byte
	done := 0 // line[:done] is copied to out
	for i := 0; i < len(line); i++ {
		if b := line[i]; b != r.lo && b != r.up {
			continue
		}
		if !startsFolder(line, i) {
			continue
		}
		end := r.match(line, i)
		if end < 0 {
			continue
		}
		out = append(out, line[done:i]...)
		out = append(out, homeToken...)
		done, i = end, end-1
	}
	if out == nil {
		return line
	}
	return append(out, line[done:]...)
}
