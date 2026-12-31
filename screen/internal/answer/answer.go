// SPDX-License-Identifier: GPL-2.0-or-later

package answer

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
)

const (
	TextForeign = "it belongs to another command"
	textShort   = "it's too short"
	textLong    = "it's too long"
	textNumber  = "it has another report number"
	TextWords   = "it has text where numbers belong"
)

type Span struct{ From, To int }

type Text struct {
	Span
	Form *regexp.Regexp
}

type Rule struct {
	Starts     []byte
	Is         func(received []byte) bool
	Need       int
	ZeroNumber bool
	Check      func(answer []byte) error
	Known      func(answer []byte) []Span
	Texts      []Text
	Secret     []Span
	Hides      func(answer []byte) []Span
	Apart      string
}

type Refused struct {
	Size int
	Why  error
}

func (e *Refused) Error() string { return e.Why.Error() }
func (e *Refused) Unwrap() error { return e.Why }

func (e *Refused) Line() string {
	return fmt.Sprintf("answer of %s left out, because %v", Count(e.Size), e.Why)
}

type kind byte

const (
	unknown kind = iota
	known
	worded
	quiet
	filler
	secret
)

type Answer struct {
	size  int
	bytes []byte
	kinds []kind
	rest  bool
	apart string
	key   [sha256.Size]byte
}

func Spans(spans ...Span) func([]byte) []Span {
	return func([]byte) []Span { return spans }
}

func Same(answer, asked []byte, from, to int) []Span {
	var out []Span
	for i := from; i < min(to, len(answer), len(asked)); i++ {
		if answer[i] == asked[i] {
			out = append(out, Span{i, i + 1})
		}
	}
	return out
}

func refuse(size int, why string) error { return &Refused{Size: size, Why: errors.New(why)} }

func (r Rule) Take(b []byte, received int) (Answer, error) {
	switch {
	case received < r.Need || len(b) < r.Need:
		return Answer{}, refuse(received, textShort)
	case received > len(b):
		return Answer{}, refuse(received, textLong)
	}
	if r.Check != nil {
		if err := r.Check(b); err != nil {
			return Answer{}, &Refused{Size: received, Why: err}
		}
	}
	a := Answer{size: received, bytes: make([]byte, len(b)), kinds: make([]kind, received), apart: r.Apart, key: sha256.Sum256(b)}
	show := func(s Span, as kind) {
		for i := s.From; i < min(s.To, received); i++ {
			a.bytes[i], a.kinds[i] = b[i], as
		}
	}
	if r.Apart != "" {
		show(Span{0, received}, known)
		return a, nil
	}
	if bytes.HasPrefix(b, r.Starts) {
		show(Span{0, len(r.Starts)}, known)
	}
	if r.Known != nil {
		for _, s := range r.Known(b) {
			if s.From < 0 || s.From >= received {
				continue
			}
			if LooksLikeText(b[s.From:min(s.To, received)]) {
				return Answer{}, refuse(received, TextWords)
			}
			show(s, known)
		}
	}
	for _, t := range r.Texts {
		field, _, _ := bytes.Cut(b[t.From:min(t.To, received)], []byte{0})
		if at := t.Form.FindIndex(field); at != nil && at[0] == 0 {
			show(Span{t.From, t.From + at[1]}, worded)
		}
	}
	hidden := r.Secret
	if r.Hides != nil {
		hidden = append(slices.Clone(hidden), r.Hides(b)...)
	}
	for _, s := range hidden {
		for i := s.From; i < min(s.To, received); i++ {
			a.bytes[i], a.kinds[i] = 0, secret
		}
	}
	for i, k := range a.kinds {
		a.rest = a.rest || k == unknown && b[i] != 0
	}
	a.quieten()
	a.fill(b)
	return a, nil
}

func (a *Answer) quieten() {
	for _, s := range a.runs(0, a.size) {
		if a.kinds[s.From] != known {
			continue
		}
		for i := s.From; i+textRun <= s.To; i++ {
			if LooksLikeText(a.bytes[i : i+textRun]) {
				for j := i; j < i+textRun; j++ {
					a.kinds[j] = quiet
				}
			}
		}
	}
}

func (a *Answer) fill(b []byte) {
	for _, s := range a.runs(0, a.size) {
		if a.kinds[s.From] == unknown && (every(b[s.From:s.To], 0) || every(b[s.From:s.To], 0xff)) {
			for i := s.From; i < s.To; i++ {
				a.bytes[i], a.kinds[i] = b[i], filler
			}
		}
	}
	a.join()
}

func (a *Answer) join() {
	from := a.size
	for from > 0 && a.kinds[from-1] == filler && a.bytes[from-1] == 0 {
		from--
	}
	start := from
	for start > 0 && start < a.size && (a.kinds[start-1] == known || a.kinds[start-1] == worded) && a.bytes[start-1] == 0 {
		start--
	}
	if from-start >= inRow {
		for i := start; i < from; i++ {
			a.kinds[i] = filler
		}
	}
}

func (a Answer) runs(from, to int) []Span {
	var out []Span
	for i := from; i < to; i++ {
		if n := len(out); n > 0 && a.kinds[i] == a.kinds[i-1] {
			out[n-1].To++
		} else {
			out = append(out, Span{i, i + 1})
		}
	}
	return out
}

func every(b []byte, v byte) bool {
	return !slices.ContainsFunc(b, func(x byte) bool { return x != v })
}

func (a Answer) Bytes() []byte { return slices.Clone(a.bytes) }

func (a Answer) Shown() []byte {
	b := a.Bytes()
	for i, k := range a.kinds {
		if k == quiet {
			b[i] = 0
		}
	}
	return b
}

func (a Answer) Size() int { return a.size }

func (a Answer) MoreThanKnown() bool { return a.rest }

func (a Answer) Key() string { return string(a.key[:]) }

func (a Answer) String() string { return a.Part(0, a.size) }

func (a Answer) Format(f fmt.State, _ rune) { fmt.Fprint(f, a.String()) }

func (a Answer) Only(from, to int, v byte) bool {
	return every(a.bytes[from:to], v) && !slices.ContainsFunc(a.kinds[from:to], func(k kind) bool { return k == secret || k == unknown || k == quiet })
}

func (a Answer) Part(from, to int) string {
	if a.apart != "" {
		return fmt.Sprintf("%s of %s", Count(to-from), a.apart)
	}
	var l line
	for _, s := range a.runs(from, min(to, a.size)) {
		switch b := a.bytes[s.From:s.To]; a.kinds[s.From] {
		case secret:
			l.plain(strings.TrimSpace(strings.Repeat("xx ", len(b))))
		case unknown, quiet:
			l.apart(Count(len(b)) + " left out")
		case filler:
			if len(b) >= inRow || s.To == a.size {
				l.apart(fmt.Sprintf("%d x %02x", len(b), b[0]))
			} else {
				l.plain(fmt.Sprintf("% x", b))
			}
		default:
			l.hex(b, s.To == a.size)
		}
	}
	return l.String()
}

func Count(n int) string {
	if n == 1 {
		return "1 byte"
	}
	return fmt.Sprintf("%d bytes", n)
}

type line struct {
	strings.Builder
	open bool
}

func (l *line) plain(s string) {
	if l.Len() > 0 {
		l.WriteString(map[bool]string{true: " ", false: " + "}[l.open])
	}
	l.WriteString(s)
	l.open = true
}

func (l *line) apart(s string) {
	l.open = false
	l.plain(s)
	l.open = false
}

const inRow = 8

func (l *line) hex(b []byte, last bool) {
	n := len(b)
	for last && n > 0 && b[n-1] == 0 {
		n--
	}
	if n > 0 {
		l.plain(fmt.Sprintf("% x", b[:n]))
	}
	if n < len(b) {
		l.apart(fmt.Sprintf("%d x 00", len(b)-n))
	}
}
func Numbers(b []byte) string {
	each := make([]Span, len(b))
	for i := range each {
		each[i] = Span{i, i + 1}
	}
	a, _ := Rule{Known: Spans(each...)}.Take(b, len(b))
	return a.String()
}

func Hex(b []byte) string {
	var l line
	l.hex(b, true)
	return l.String()
}

const textRun = 4

func LooksLikeText(b []byte) bool {
	var run []byte
	for _, v := range b {
		if v < '0' || v > 'z' || v > '9' && v < 'A' || v > 'Z' && v < 'a' {
			run = nil
			continue
		}
		run = append(run, v)
		if len(run) >= textRun {
			last := slices.Clone(run[len(run)-textRun:])
			slices.Sort(last)
			if len(slices.Compact(last)) == textRun {
				return true
			}
		}
	}
	return false
}

func (r Rule) Feature(get func(report []byte) (int, error), number byte, length int) (Answer, error) {
	b := make([]byte, length)
	b[0] = number
	received, err := get(b)
	if err != nil {
		return Answer{}, err
	}
	if number == 0 && received == length-1 {
		received = length
	}
	if b[0] != number && !(r.ZeroNumber && b[0] == 0) {
		return Answer{}, refuse(received, textNumber)
	}
	return r.Take(b, received)
}

func (r Rule) Reply(ask func() ([]byte, error), length int) (Answer, error) {
	got, err := ask()
	if err != nil {
		return Answer{}, err
	}
	b := make([]byte, length)
	copy(b, got)
	return r.Take(b, len(got))
}

type Input struct {
	Read   func(time.Duration) ([]byte, error)
	Now    func() time.Time
	Wait   time.Duration
	Most   int
	Length int
	Over   func(size int)
}

func (r Rule) Input(in Input) (a Answer, others int, err error) {
	until := in.Now().Add(in.Wait)
	for others < in.Most {
		left := until.Sub(in.Now())
		if left <= 0 {
			break
		}
		got, err := in.Read(left)
		if err != nil {
			return Answer{}, others, err
		}
		if bytes.HasPrefix(got, r.Starts) && (r.Is == nil || r.Is(got)) {
			b := make([]byte, max(len(got), in.Length))
			copy(b, got)
			a, err := r.Take(b, len(got))
			return a, others, err
		}
		if in.Over != nil {
			in.Over(len(got))
		}
		others++
	}
	return Answer{}, others, device.ErrTimeout
}
