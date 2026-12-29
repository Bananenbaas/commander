// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/panics"
)

const lineMax = 1 << 20

var (
	errStopped = errors.New("devicetest: stopped")
	errQuiet   = errors.New("devicetest: nothing typed yet")
)

type Line struct {
	Text string
	At   time.Time
}

type Input interface {
	Next(ctx context.Context, wait time.Duration) (Line, error)
}

type lines struct {
	c <-chan Line
}

func NewInput(ctx context.Context, in io.Reader, now func() time.Time) Input {
	c := make(chan Line, 256)
	go func() {
		defer panics.Log()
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

func (l *lines) Next(ctx context.Context, wait time.Duration) (Line, error) {
	if ctx.Err() != nil {
		return Line{}, errStopped
	}
	var quiet <-chan time.Time
	if wait > 0 {
		t := time.NewTimer(wait)
		defer t.Stop()
		quiet = t.C
	}
	select {
	case <-quiet:
		return Line{}, errQuiet
	case <-ctx.Done():
		return Line{}, errStopped
	case v, ok := <-l.c:
		if !ok || ctx.Err() != nil {
			return Line{}, errStopped
		}
		return v, nil
	}
}

func (r *runner) guided(j *job, z Zone) error {
	line := fmt.Sprintf(textStepOf, r.step(0), r.total(), z.Name)
	r.say("")
	r.note("")
	r.note("%s %s", r.clock(), line)
	if err := r.wait(line + " " + textGoOn); err != nil {
		return err
	}
	if z.Guide.Note != "" {
		r.note("%s", z.Guide.Note)
	}
	if err := r.show(j, z.Shows[0]); err != nil {
		return err
	}
	var results []string
	for _, q := range z.Guide.Asks {
		a, err := r.question(q)
		if err != nil {
			return err
		}
		results = append(results, q.Name+a.Result)
		if a.Last {
			break
		}
	}
	if z.Guide.Listen != nil {
		result, err := r.listen(j, *z.Guide.Listen)
		if err != nil {
			return err
		}
		results = append(results, result)
	}
	j.results[j.next] = strings.Join(results, "; ")
	j.remember(deckBrief(z.Name, results))
	return nil
}

func (r *runner) listen(j *job, l Listen) (string, error) {
	r.say(l.Prompt)
	r.note("%s %s: %s", r.clock(), l.Stage, l.Prompt)
	if j.keys == nil {
		j.keys = make(map[string]int)
	}
	previous := len(j.keys)
	r.inputs = j.keys
	r.times = make(map[int][]string)
	b, err := j.gate.hear(l)
	for _, id := range slices.Sorted(maps.Keys(r.times)) {
		times := r.times[id]
		if len(times) > 1 {
			r.note(textRepeatInput, id, len(times), strings.Join(times, ", "))
		} else if id <= previous {
			r.note("%s Input report %d", times[0], id)
		}
	}
	if err != nil {
		return "", err
	}
	told := Told{Screen: l.Nothing, Report: l.Nothing, Result: textNothingHeard}
	if b != nil {
		told = l.Result(b)
	} else if len(r.times) > 0 {
		told = Told{Screen: l.Release, Report: l.Release, Result: textDeckOnly}
	}
	r.say(told.Screen)
	r.note("%s %s", r.clock(), told.Report)
	return told.Result, nil
}

func (r *runner) question(q Question) (Answer, error) {
	r.note("%s Question: %s", r.clock(), q.Text)
	shown := r.sys.Now()
	for {
		r.say(q.Prompt)
		l, err := r.line(shown.Add(q.Wait), q.Dry)
		if err != nil {
			return Answer{}, err
		}
		a := q.Read(l)
		if a.Result == "" {
			continue
		}
		if a.Words {
			words, err := r.words(textDescribe)
			if err != nil {
				return Answer{}, err
			}
			a.Result += ": " + words
		}
		r.note("%s Answer: %s", r.clock(), a.Result)
		return a, nil
	}
}
