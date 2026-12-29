// SPDX-License-Identifier: GPL-2.0-or-later

package plugin

import "time"

type rateWindow struct {
	start   time.Time
	count   int
	dropped int
}

func (w *rateWindow) take(now time.Time) (keep bool, flush int) {
	if w.start.IsZero() || now.Sub(w.start) >= logWindow {
		flush = w.dropped
		w.start, w.count, w.dropped = now, 0, 0
	}
	if w.count < logMax {
		w.count++
		return true, flush
	}
	w.dropped++
	return false, flush
}
