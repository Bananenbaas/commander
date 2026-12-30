// SPDX-License-Identifier: GPL-2.0-or-later

package device

import (
	"errors"
	"sync"
	"time"
)

const (
	JudgeWait = 10 * time.Second
	JudgeGap  = 5 * time.Second
)

type RefusalKind int

const (
	NotRefused RefusalKind = iota
	Firmware
	Incomplete
	Failed
	Silent
)

type Refusal struct {
	Kind    RefusalKind
	Version string
}

type Judge struct {
	Now  func() time.Time
	Logf func(format string, args ...any)

	mu      sync.Mutex
	seen    string
	since   time.Time
	last    time.Time
	done    bool
	refusal Refusal
	logged  string
}

func (j *Judge) See(err error) Refusal {
	var le *LayoutError
	refused := errors.As(err, &le)
	j.mu.Lock()
	defer j.mu.Unlock()
	if !refused {
		j.seen, j.done, j.refusal = "", false, Refusal{}
		return Refusal{}
	}
	now := time.Now()
	if j.Now != nil {
		now = j.Now()
	}
	what := le.Details()
	gap := now.Round(0).Sub(j.last.Round(0))
	if what != j.seen || !j.done && (gap < 0 || gap > JudgeGap) {
		j.seen, j.since, j.done, j.refusal = what, now, false, Refusal{}
	}
	j.last = now
	if !j.done && now.Sub(j.since) >= JudgeWait {
		j.done, j.refusal = true, le.refusal()
		if j.Logf != nil && j.logged != what {
			j.logged = what
			j.Logf("%s: connected, but %s: %s", le.Name, le.verdict(), what)
		}
	}
	return j.refusal
}

func (j *Judge) Weigh(err, absent error) Refusal {
	refusal := j.See(err)
	if err == nil || refusal.Kind != NotRefused {
		return refusal
	}
	var le *LayoutError
	j.mu.Lock()
	defer j.mu.Unlock()
	switch {
	case errors.As(err, &le):
		if !j.done {
			return refusal
		}
		refusal.Kind = Failed
	case errors.Is(err, absent), errors.Is(err, ErrDisconnected):
		return refusal
	case NoAnswer(err):
		refusal.Kind = Silent
	default:
		refusal.Kind = Failed
	}
	j.refusal = refusal
	return refusal
}

func (j *Judge) Of(err error) Refusal {
	var le *LayoutError
	if !errors.As(err, &le) {
		return Refusal{}
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	if le.Details() != j.seen {
		return Refusal{}
	}
	return j.refusal
}

func (j *Judge) Refusal() Refusal {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.refusal
}

func (j *Judge) Undecided() bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.seen != "" && !j.done
}

func (e *LayoutError) refusal() Refusal {
	switch {
	case e.Unread():
		return Refusal{}
	case e.Known:
		return Refusal{Kind: Incomplete}
	}
	return Refusal{Kind: Firmware, Version: e.Version}
}

func (e *LayoutError) verdict() string {
	switch e.refusal().Kind {
	case Firmware:
		return "Commander doesn't support its firmware yet"
	case Incomplete:
		return "not all of it is there, on a release that is known to work"
	}
	return "a part of it can't be read"
}
