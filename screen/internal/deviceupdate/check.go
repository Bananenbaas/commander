// SPDX-License-Identifier: GPL-2.0-or-later

package deviceupdate

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

const (
	checkEvery = 24 * time.Hour
	retryAfter = time.Hour
)

type Checker struct {
	Source     Source
	Enabled    func() (bool, error)
	SetEnabled func(bool) error
	Save       func(History) error
	Changed    func()
	Notify     func()
	Logf       func(string, ...any)

	mu      sync.Mutex
	history History
	busy    bool
	wake    chan struct{}
	started bool
}

func New(source Source, history History) *Checker {
	return &Checker{Source: source, history: history, wake: make(chan struct{}, 1)}
}

func (c *Checker) Status() Notice {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := c.history.notice(c.Source)
	n.Checking = c.busy
	return n
}

func (c *Checker) Seen(release uint16) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if release == 0 || release == c.history.Release {
		return
	}
	c.history.Release = release
	if c.history.baseline(c.Source) == "" {
		c.history.Checked = 0
	}
	if err := c.Save(c.history); err != nil {
		c.Logf("device update: saving release: %v", err)
	}
	if c.started {
		c.Wake()
	}
}

func (c *Checker) Wake() {
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

func (c *Checker) Hide(date string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if shown := c.history.notice(c.Source).Date; c.busy || date == "" || shown != date {
		return errors.New("the list of updates has changed")
	}
	h := c.history
	h.Hidden = h.Entries[0].Version
	if err := c.Save(h); err != nil {
		return err
	}
	c.history = h
	return nil
}

func (c *Checker) Check(ctx context.Context, manual bool, now time.Time) error {
	c.mu.Lock()
	if c.busy {
		c.mu.Unlock()
		return errors.New("already checking")
	}
	release := c.history.Release
	if manual && release == 0 {
		c.mu.Unlock()
		return errors.New("no firmware seen yet")
	}
	if !manual && (release == 0 || now.Before(time.UnixMilli(c.history.Checked).Add(checkEvery))) {
		c.mu.Unlock()
		return nil
	}
	c.busy = true
	c.mu.Unlock()
	c.Changed()
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	data, err := c.Source.Fetch(ctx, c.Source.Address)
	var entries []Entry
	if err == nil && ctx.Err() != nil {
		err = ctx.Err()
	}
	if err == nil {
		entries, err = parse(data, c.Source.Name)
	}
	result, notify, err := c.finish(release, entries, err, manual, now)
	c.Logf("device update: %s", result)
	c.Changed()
	if notify && ctx.Err() == nil {
		c.Notify()
	}
	return err
}

func (c *Checker) finish(release uint16, entries []Entry, err error, manual bool, now time.Time) (string, bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.busy = false
	h := c.history
	if errors.Is(err, context.Canceled) {
		return err.Error(), false, err
	}
	h.Checked = now.UnixMilli()
	if h.Release != release {
		err = errors.New("device release changed")
	}
	result := fmt.Sprint(err)
	notify := false
	if err == nil {
		h.accept(c.Source, entries)
		newest := entries[0].Version
		available := h.notice(c.Source).Date != ""
		result = fmt.Sprintf("latest %s, available %t", newest, available)
		if available && !manual && compare(newest, h.Notified) > 0 {
			notify = true
			h.Notified = newest
		}
	} else {
		h.Checked = now.Add(retryAfter - checkEvery).UnixMilli()
	}
	if saveErr := c.Save(h); saveErr != nil {
		c.history.Checked = h.Checked
		return result + ", saving: " + saveErr.Error(), false, saveErr
	}
	c.history = h
	return result, notify, err
}

func (c *Checker) Schedule(ctx context.Context, first time.Duration, inUse func() bool) {
	timer := time.NewTimer(first)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return
	case <-timer.C:
	case <-c.wake:
	}
	c.mu.Lock()
	c.started = true
	c.mu.Unlock()
	for ctx.Err() == nil {
		delay := checkEvery
		if inUse() {
			on, err := c.Enabled()
			if err != nil {
				c.Logf("device update: reading settings: %v", err)
			}
			if on {
				c.Check(ctx, false, time.Now())
				c.mu.Lock()
				delay = time.Until(time.UnixMilli(c.history.Checked).Add(checkEvery))
				c.mu.Unlock()
				if delay < time.Second || delay > checkEvery {
					delay = time.Minute
				}
			}
		}
		timer.Reset(delay)
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		case <-c.wake:
		}
	}
}
