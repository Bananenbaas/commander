// SPDX-License-Identifier: GPL-2.0-or-later

package answer

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
)

func take(t *testing.T, r Rule, b ...byte) Answer {
	t.Helper()
	a, err := r.Take(b, len(b))
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestNothingIsShownThatIsNotNamed(t *testing.T) {
	for want, tt := range map[string]struct {
		r Rule
		b []byte
	}{
		"5 bytes left out":                   {Rule{}, []byte{1, 2, 3, 0, 0}},
		"5 x 00":                             {Rule{}, make([]byte, 5)},
		"01 02 + 3 bytes left out":           {Rule{Known: Spans(Span{0, 2})}, []byte{1, 2, 3, 0, 0}},
		"01 02 + 3 x 00":                     {Rule{Known: Spans(Span{0, 2})}, []byte{1, 2, 0, 0, 0}},
		"01 00 00 02 + 1 byte left out":      {Rule{Known: Spans(Span{0, 1}, Span{3, 4})}, []byte{1, 0, 0, 2, 9}},
		"01 xx xx 02":                        {Rule{Known: Spans(Span{0, 4}), Secret: []Span{{1, 3}}}, []byte{1, 0, 7, 2}},
		"01 + 8 x ff":                        {Rule{Known: Spans(Span{0, 1})}, []byte{1, 255, 255, 255, 255, 255, 255, 255, 255}},
		"31 2e 30 + 3 bytes left out":        {Rule{Texts: []Text{{Span{0, 6}, regexp.MustCompile(`^\d\.\d`)}}}, []byte("1.0abc")},
		"6 bytes left out":                   {Rule{Texts: []Text{{Span{0, 6}, regexp.MustCompile(`^\d\.\d`)}}}, []byte("abc1.0")},
		"01 41 62 33 + 1 byte left out":      {Rule{Known: Spans(Span{0, 4})}, []byte{1, 0x41, 0x62, 0x33, 0x44}},
		"01 + 4 bytes left out + 02":         {Rule{Known: Spans(Span{0, 4}, Span{4, 6})}, []byte{1, 0x41, 0x62, 0x33, 0x44, 2}},
		"3 bytes of the name":                {Rule{Apart: "the name"}, []byte("abc")},
		"01 02 03 + 1 byte left out + 00 05": {Rule{Known: Spans(Span{0, 3}, Span{4, 9})}, []byte{1, 2, 3, 4, 0, 5}},
	} {
		if got := take(t, tt.r, tt.b...).String(); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}

func TestWhatIsLeftOutIsGoneFromTheBytesToo(t *testing.T) {
	a := take(t, Rule{Known: Spans(Span{0, 1}), Secret: []Span{{2, 3}}}, 1, 2, 3, 4)
	if got := fmt.Sprint(a.Bytes()); got != "[1 0 0 0]" || !a.MoreThanKnown() {
		t.Errorf("%s, more than known: %v", got, a.MoreThanKnown())
	}
	for _, verb := range []string{"%v", "%+v", "%x", "%s", "%d"} {
		if got := fmt.Sprintf(verb, a); got != "01 + 1 byte left out + xx + 1 byte left out" {
			t.Errorf("%s: %s", verb, got)
		}
	}
	if b := take(t, Rule{Known: Spans(Span{0, 1})}, 1, 2, 3, 5); a.Key() == b.Key() {
		t.Error("two answers count as the same")
	}
}

func TestAnAnswerIsRefused(t *testing.T) {
	odd := errors.New("odd")
	for want, tt := range map[string]struct {
		r        Rule
		b        string
		received int
	}{
		"it's too short": {Rule{Need: 3}, "abc", 2},
		"it's too long":  {Rule{}, "abc", 4},
		"odd":            {Rule{Check: func([]byte) error { return odd }}, "abc", 3},
		TextWords:        {Rule{Known: Spans(Span{0, 5})}, "aB3cx", 5},
	} {
		_, err := tt.r.Take([]byte(tt.b), tt.received)
		var refused *Refused
		if !errors.As(err, &refused) || refused.Error() != want || refused.Size != tt.received || strings.Contains(refused.Line(), tt.b) {
			t.Errorf("%v, want %q", err, want)
		}
	}
	if _, err := (Rule{Known: Spans(Span{0, 5})}).Take([]byte{0x50, 0x50, 0x32, 0x32, 0x50}, 5); err != nil {
		t.Errorf("counts of LEDs: %v", err)
	}
}

func TestAFeatureReportHasOurNumber(t *testing.T) {
	give := func(n int, b ...byte) func([]byte) (int, error) {
		return func(buf []byte) (int, error) { copy(buf, b); return n, nil }
	}
	for name, tt := range map[string]struct {
		r      Rule
		get    func([]byte) (int, error)
		number byte
		ok     bool
	}{
		"ours":                          {Rule{Need: 4}, give(4, 5, 1, 2, 3), 5, true},
		"another number":                {Rule{Need: 4}, give(4, 6, 1, 2, 3), 5, false},
		"zero":                          {Rule{Need: 4}, give(4, 0, 1, 2, 3), 5, false},
		"zero that may be":              {Rule{Need: 4, ZeroNumber: true}, give(4, 0, 1, 2, 3), 5, true},
		"short":                         {Rule{Need: 4}, give(3, 5, 1, 2), 5, false},
		"no number, one byte uncounted": {Rule{Need: 4}, give(3, 0, 1, 2, 3), 0, true},
		"no number, two bytes missing":  {Rule{Need: 4}, give(2, 0, 1, 2, 3), 0, false},
	} {
		if _, err := tt.r.Feature(tt.get, tt.number, 4); (err == nil) != tt.ok {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestOtherReportsArePassedOver(t *testing.T) {
	queue := [][]byte{{1, 9}, {2}, {2, 7}}
	now := time.Time{}
	in := Input{
		Read: func(time.Duration) ([]byte, error) {
			if len(queue) == 0 {
				return nil, device.ErrTimeout
			}
			b := queue[0]
			queue = queue[1:]
			return b, nil
		},
		Now: func() time.Time { return now }, Wait: time.Second, Most: 5, Length: 4,
	}
	var sizes []int
	in.Over = func(size int) { sizes = append(sizes, size) }
	r := Rule{Starts: []byte{2, 7}, Known: Spans(Span{0, 2})}
	a, others, err := r.Input(in)
	if err != nil || others != 2 || fmt.Sprint(sizes) != "[2 1]" || a.String() != "02 07" || len(a.Bytes()) != 4 {
		t.Errorf("%v, %d others of %v, %v", a, others, sizes, err)
	}
	if _, _, err = r.Input(in); !errors.Is(err, device.ErrTimeout) {
		t.Errorf("%v", err)
	}
	in.Most = 1
	queue = [][]byte{{1}, {2, 7}}
	if _, others, err = r.Input(in); !errors.Is(err, device.ErrTimeout) || others != 1 {
		t.Errorf("%d others, %v", others, err)
	}
}

func TestShownHasZerosForWhatLooksLikeText(t *testing.T) {
	a := take(t, Rule{Known: Spans(Span{0, 2}, Span{2, 3}, Span{3, 5})}, 2, 0x6a, 0x4d, 0x79, 0x64)
	if got := fmt.Sprintf("%x %x %s", a.Bytes(), a.Shown(), a); got != "026a4d7964 0200000000 02 + 4 bytes left out" {
		t.Error(got)
	}
}
