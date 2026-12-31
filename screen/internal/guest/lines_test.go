// SPDX-License-Identifier: GPL-2.0-or-later

package guest

import (
	"bytes"
	"errors"
	"io"
	"testing"
)

type slowly struct {
	from io.Reader
	step int
}

func (s slowly) Read(into []byte) (int, error) {
	return s.from.Read(into[:min(len(into), s.step)])
}

func linesFrom(r io.Reader) (out [][]byte, end error) {
	l := newLines(r)
	for {
		line, err := l.next()
		switch {
		case err == nil:
			out = append(out, bytes.Clone(line))
		case errors.Is(err, errLineTooLong):
			out = append(out, nil)
		default:
			return out, err
		}
	}
}

func TestTheReaderCasesHoldHoweverTheBytesArrive(t *testing.T) {
	ends := map[string]error{"closed": io.EOF, "cut": io.ErrUnexpectedEOF, "too_long": errFlood}
	for _, c := range casesOf(t, "reader.jsonl") {
		input := piecesOf(t, c.Input)
		for _, step := range []int{1, 7, 4096, 1 << 30} {
			if step == 1 && len(input) > 2*maxEnd {
				continue
			}
			got, end := linesFrom(slowly{bytes.NewReader(input), step})
			if want := ends[c.End]; want == nil || end != want {
				t.Errorf("%s by %d: ends with %v, want %s", c.Case, step, end, c.End)
			}
			same := len(got) == len(c.Out)
			for i := range min(len(got), len(c.Out)) {
				if c.Out[i] == "too_long" {
					same = same && got[i] == nil
				} else {
					same = same && got[i] != nil && bytes.Equal(got[i], piecesOf(t, c.Out[i]))
				}
			}
			if !same {
				t.Errorf("%s by %d: %d lines, and they aren't the ones of the case", c.Case, step, len(got))
			}
		}
	}
}

type flood struct{ read int }

func (f *flood) Read(into []byte) (int, error) {
	for i := range into {
		into[i] = '['
	}
	f.read += len(into)
	return len(into), nil
}

func TestAFloodWithoutALineEndStopsSoonAfterTheLimit(t *testing.T) {
	f := &flood{}
	l := newLines(f)
	if _, err := l.next(); err != errFlood {
		t.Errorf("ends with %v", err)
	}
	if f.read > maxEnd+maxLine {
		t.Errorf("%d bytes were read", f.read)
	}
	if cap(l.line) > 2*maxLine {
		t.Errorf("it holds %d bytes", cap(l.line))
	}
}

func TestAnotherErrorOfTheReaderEndsIt(t *testing.T) {
	broken := errors.New("broken")
	r := io.MultiReader(bytes.NewReader([]byte("one\ntw")), &failing{broken})
	got, end := linesFrom(r)
	if len(got) != 1 || !errors.Is(end, broken) {
		t.Errorf("%q, %v", got, end)
	}
}

type failing struct{ err error }

func (f *failing) Read([]byte) (int, error) { return 0, f.err }
