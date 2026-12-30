// SPDX-License-Identifier: GPL-2.0-or-later

package guest

import (
	"maps"
	"sync"
	"time"
)

const writingMost = maxWithin * time.Millisecond

type writing struct {
	news chan struct{}

	mu    sync.Mutex
	told  time.Time
	by    Count
	saves map[Count]time.Time
}

func newWriting() *writing {
	return &writing{news: make(chan struct{}, 1), saves: map[Count]time.Time{}}
}

func (w *writing) until() time.Time {
	w.mu.Lock()
	defer w.mu.Unlock()
	end := w.told
	for _, save := range w.saves {
		end = later(end, save)
	}
	return end
}

func (w *writing) sent(save Count, now time.Time, wait time.Duration) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.saves[save] = now.Add(min(wait, writingMost))
}

func (w *writing) done(save Count) {
	w.mu.Lock()
	delete(w.saves, save)
	w.mu.Unlock()
	w.tell()
}

func (w *writing) said(ping Count, now time.Time, left time.Duration) {
	end := now.Add(min(left, writingMost))
	w.mu.Lock()
	if ping > w.by {
		w.by, w.told = ping, end
		maps.DeleteFunc(w.saves, func(save Count, _ time.Time) bool { return save < ping })
	} else {
		w.told = later(w.told, end)
	}
	w.mu.Unlock()
	w.tell()
}

func (w *writing) tell() {
	select {
	case w.news <- struct{}{}:
	default:
	}
}

func later(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}
