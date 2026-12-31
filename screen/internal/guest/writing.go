// SPDX-License-Identifier: GPL-2.0-or-later

package guest

import (
	"slices"
	"time"
)

const (
	writingMost   = maxWithin * time.Millisecond
	oneMoreAnswer = 2 * time.Second
)

type writing struct {
	told  span
	by    Count
	saves []saving
	slept Count
	woke  time.Time
	lost  []losing
	ends  bool
	after Count
	limit time.Time
}

type saving struct {
	id   Count
	wait time.Duration
	span
}

type losing struct {
	of Use
	span
}

type span struct{ guess, most time.Time }

func lasts(now time.Time, guess time.Duration) span {
	return span{now.Add(min(max(guess, oneMoreAnswer), writingMost)), now.Add(writingMost)}
}

func (s span) until(answers bool) time.Time {
	if answers {
		return s.most
	}
	return s.guess
}

func (w *writing) until(answers bool) time.Time {
	end := w.told.until(answers)
	if !w.limit.IsZero() && end.After(w.limit) {
		end = w.limit
	}
	for _, s := range w.saves {
		end = later(end, s.until(answers))
	}
	for _, l := range w.lost {
		end = later(end, l.until(answers))
	}
	return end
}

func (w *writing) begins(save Count, now time.Time, wait time.Duration) {
	w.saves = append(w.saves, saving{save, wait, lasts(now, wait)})
}

func (w *writing) isWritten(save Count, now time.Time) {
	for i := range w.saves {
		s := &w.saves[i]
		if s.id == save {
			s.span = lasts(now, s.wait)
		}
	}
}

func (w *writing) done(save Count) {
	w.saves = slices.DeleteFunc(w.saves, func(s saving) bool { return s.id == save })
}

func (w *writing) isUnknown(save Count, of Use) {
	if save <= w.slept {
		w.lost = append(w.lost, losing{of, span{w.until(false), w.woke.Add(writingMost)}})
	}
}

func (w *writing) isBack(of Use) {
	w.lost = slices.DeleteFunc(w.lost, func(l losing) bool { return l.of.Unit == of.Unit && l.of.Gen <= of.Gen })
}

func (w *writing) said(ping Count, now time.Time, left time.Duration) {
	var told span
	if left > 0 {
		told = lasts(now, left)
	}
	if ping < w.by {
		w.told = span{later(w.told.guess, told.guess), later(w.told.most, told.most)}
		return
	}
	w.by, w.told = ping, told
	w.saves = slices.DeleteFunc(w.saves, func(s saving) bool { return s.id < ping })
}

func (w *writing) faults(now time.Time) {
	if len(w.saves) > 0 || !w.told.most.IsZero() {
		w.told.most = now.Add(writingMost)
	}
}

func (w *writing) noMore(last Count) {
	if !w.ends {
		w.ends, w.after = true, last
	}
}

func (w *writing) releases(id Count, again bool) {
	if w.after = max(w.after, id); !again {
		w.limit = time.Time{}
	}
}

func (w *writing) heard(ping Count, now time.Time) {
	if w.ends && w.limit.IsZero() && ping > w.after {
		w.limit = now.Add(writingMost)
	}
}

func (w *writing) oversleeps(slept time.Duration, now time.Time, last Count) {
	w.slept, w.woke = last, now
	times := []*time.Time{&w.told.guess, &w.told.most, &w.limit}
	for i := range w.saves {
		times = append(times, &w.saves[i].guess, &w.saves[i].most)
	}
	for i := range w.lost {
		times = append(times, &w.lost[i].guess, &w.lost[i].most)
	}
	for _, at := range times {
		if !at.IsZero() {
			*at = at.Add(slept)
		}
	}
}

func later(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}
