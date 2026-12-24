// SPDX-License-Identifier: GPL-2.0-or-later

package lighttest

import (
	"bufio"
	"context"
	"errors"
	"io"
	"time"
)

const lineMax = 1 << 20

var errStopped = errors.New("lighttest: stopped")

type Line struct {
	Text string
	At   time.Time
}

type Input interface {
	Next(ctx context.Context) (Line, error)
}

type lines struct {
	c <-chan Line
}

func NewInput(ctx context.Context, in io.Reader, now func() time.Time) Input {
	c := make(chan Line, 256)
	go func() {
		defer close(c)
		sc := bufio.NewScanner(in)
		sc.Buffer(nil, lineMax)
		for sc.Scan() {
			select {
			case c <- Line{Text: sc.Text(), At: now()}:
			case <-ctx.Done():
				return
			}
		}
	}()
	return &lines{c: c}
}

func (l *lines) Next(ctx context.Context) (Line, error) {
	if ctx.Err() != nil {
		return Line{}, errStopped
	}
	select {
	case <-ctx.Done():
		return Line{}, errStopped
	case v, ok := <-l.c:
		if !ok || ctx.Err() != nil {
			return Line{}, errStopped
		}
		return v, nil
	}
}
