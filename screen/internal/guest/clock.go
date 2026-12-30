// SPDX-License-Identifier: GPL-2.0-or-later

package guest

import "time"

type Clock interface {
	Now() time.Time
	Timer(d time.Duration) (due <-chan time.Time, stop func())
}

type SystemClock struct{}

func (SystemClock) Now() time.Time { return time.Now() }

func (SystemClock) Timer(d time.Duration) (<-chan time.Time, func()) {
	t := time.NewTimer(d)
	return t.C, func() { t.Stop() }
}

type pace struct {
	most int
	last []time.Time
}

func (p *pace) lets(now time.Time) bool {
	for len(p.last) > 0 && now.Sub(p.last[0]) >= time.Second {
		p.last = p.last[1:]
	}
	if len(p.last) >= p.most {
		return false
	}
	p.last = append(p.last, now)
	return true
}
