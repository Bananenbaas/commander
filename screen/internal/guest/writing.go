// SPDX-License-Identifier: GPL-2.0-or-later

package guest

import (
	"slices"
	"time"
)

const writingMost = maxWithin * time.Millisecond

type writing struct {
	told  time.Time
	limit time.Time
	by    Count
	saves []saving
}

type saving struct {
	id    Count
	wait  time.Duration
	until time.Time
}

func (w *writing) until() time.Time {
	end := w.told
	if !w.limit.IsZero() && end.After(w.limit) {
		end = w.limit
	}
	for _, s := range w.saves {
		end = later(end, s.until)
	}
	return end
}

func (w *writing) begins(save Count, now time.Time, wait time.Duration) {
	w.saves = append(w.saves, saving{save, wait, now.Add(wait)})
}

func (w *writing) isWritten(save Count, now time.Time) {
	for i := range w.saves {
		s := &w.saves[i]
		if s.id != save {
			continue
		}
		s.until = now.Add(s.wait)
		if !w.limit.IsZero() {
			w.limit = later(w.limit, s.until)
		}
	}
}

func (w *writing) done(save Count) {
	w.saves = slices.DeleteFunc(w.saves, func(s saving) bool { return s.id == save })
}

func (w *writing) said(ping Count, now time.Time, left time.Duration) {
	end := now.Add(min(left, writingMost))
	if ping <= w.by {
		w.told = later(w.told, end)
		return
	}
	w.by, w.told = ping, end
	w.saves = slices.DeleteFunc(w.saves, func(s saving) bool { return s.id < ping })
}

func (w *writing) noMore(now time.Time) {
	if w.limit.IsZero() {
		w.limit = now.Add(writingMost)
	}
}

func later(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}
