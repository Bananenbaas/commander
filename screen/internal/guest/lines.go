// SPDX-License-Identifier: GPL-2.0-or-later

package guest

import (
	"bufio"
	"bytes"
	"errors"
	"io"
)

const blanks = " \t\r\n\f"

var (
	errLineTooLong = errors.New("a line of more than 64 KiB came in")
	errFlood       = errors.New("more than 1 MiB came in without a line end")
)

type lines struct {
	from *bufio.Reader
	line []byte
}

func newLines(r io.Reader) *lines {
	return &lines{from: bufio.NewReaderSize(r, 8<<10), line: make([]byte, 0, maxLine+1)}
}

func (l *lines) next() ([]byte, error) {
	for {
		n, err := l.fill()
		if err != nil {
			return nil, err
		}
		if line, cut := bytes.CutSuffix(l.line, []byte("\r")); cut {
			l.line, n = line, n-1
		}
		if n > maxLine {
			return nil, errLineTooLong
		}
		if len(bytes.Trim(l.line, blanks)) > 0 {
			return l.line, nil
		}
	}
}

func (l *lines) fill() (length int, err error) {
	l.line = l.line[:0]
	for {
		chunk, err := l.from.ReadSlice('\n')
		text, whole := bytes.CutSuffix(chunk, []byte("\n"))
		length += len(text)
		l.line = append(l.line, text[:min(len(text), maxLine+1-len(l.line))]...)
		switch {
		case length > maxEnd:
			return length, errFlood
		case whole:
			return length, nil
		case errors.Is(err, bufio.ErrBufferFull):
		case errors.Is(err, io.EOF) && length > 0:
			return length, io.ErrUnexpectedEOF
		case err != nil:
			return length, err
		}
	}
}
