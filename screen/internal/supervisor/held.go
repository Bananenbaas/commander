// SPDX-License-Identifier: GPL-2.0-or-later

package supervisor

import (
	"context"
	"fmt"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/keyboard"
	"github.com/Bananenbaas/commander/screen/internal/keys"
	"github.com/Bananenbaas/commander/screen/internal/panics"
	"github.com/Bananenbaas/commander/screen/internal/proto"
	"github.com/Bananenbaas/commander/screen/internal/session"
)

const heldEvery = time.Second

var watchLocks = session.Watch

func (s *Supervisor) watchHeld(ctx context.Context) (stop func()) {
	if s.held == nil {
		return func() {}
	}
	s.held.OnHold(func(press time.Time) {
		s.trace.History(press.Add(-15 * time.Second))
	})
	ctx, stop = context.WithCancel(ctx)
	if err := watchLocks(ctx, s.held.Locked); err != nil {
		s.logf("the log can't show whether the Windows key was down when Windows locked: %v", err)
	}
	go func() { defer panics.Log(); s.held.Watch(ctx, heldEvery, s.usesKB7) }()
	return stop
}

func (s *Supervisor) usesKB7() bool {
	p := s.current().Phase
	return p == Running || p == Applying
}

type notedKeyboard struct {
	*keyboard.KB
	held *keys.Held
}

func (k notedKeyboard) SwitchProfile(p byte) error {
	defer k.held.Doing(fmt.Sprintf("switching to profile %d", p))()
	return k.KB.SwitchProfile(p)
}

func (k notedKeyboard) SwitchProfileFresh(p byte) error {
	defer k.held.Doing(fmt.Sprintf("switching to profile %d", p))()
	return k.KB.SwitchProfileFresh(p)
}

func (k notedKeyboard) NextEvent(timeout time.Duration) (any, error) {
	ev, err := k.KB.NextEvent(timeout)
	if c, ok := ev.(proto.ProfileChanged); ok {
		k.held.Doing(fmt.Sprintf("profile %d chosen on the keyboard", c.Profile))()
	}
	return ev, err
}
