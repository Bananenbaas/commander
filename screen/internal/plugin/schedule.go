// SPDX-License-Identifier: GPL-2.0-or-later

package plugin

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/layout"
)

func GamesIdle(cfg *layout.Config, running func([]string) (map[string]bool, error)) bool {
	if cfg == nil {
		return false
	}
	var names []string
	for _, game := range cfg.Games {
		if game.Program != "" {
			names = append(names, game.Program)
		}
	}
	found, err := running(names)
	if err != nil {
		return false
	}
	for _, name := range names {
		if active, known := found[name]; !known || active {
			return false
		}
	}
	return true
}

type Schedule struct {
	Load   func() (bool, int64, error)
	Save   func(int64) error
	check  func(context.Context) error
	mu     sync.Mutex
	cancel context.CancelFunc
	wake   chan struct{}
	next   int64
}

func NewSchedule(check func(context.Context) error) *Schedule {
	return &Schedule{check: check, wake: make(chan struct{}, 1)}
}

func (s *Schedule) Wake() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil {
		s.cancel()
	}
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *Schedule) tick(ctx context.Context, now time.Time) time.Duration {
	s.mu.Lock()
	ctx, cancel := context.WithCancel(ctx)
	s.cancel = cancel
	s.mu.Unlock()
	defer cancel()
	on, next, err := s.Load()
	if err != nil {
		return time.Hour
	}
	const day = 24 * time.Hour
	if !on {
		return day
	}
	left := time.UnixMilli(max(next, s.next)).Sub(now)
	if left > 0 && left <= day {
		return left
	}
	err = s.check(ctx)
	s.mu.Lock()
	defer s.mu.Unlock()
	if ctx.Err() != nil || errors.Is(err, ErrDeferred) || errors.Is(err, ErrBusy) {
		return time.Minute
	}
	delay := day
	if err != nil {
		delay = time.Hour
	}
	s.next = now.Add(delay).UnixMilli()
	if err := s.Save(s.next); err != nil {
		return time.Hour
	}
	return delay
}

func (s *Schedule) Run(ctx context.Context, first time.Duration) {
	timer := time.NewTimer(first)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		case <-s.wake:
		}
		if ctx.Err() != nil {
			return
		}
		timer.Reset(s.tick(ctx, time.Now()))
	}
}
