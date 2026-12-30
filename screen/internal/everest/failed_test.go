// SPDX-License-Identifier: GPL-2.0-or-later

package everest

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/layout"
)

func TestAKeyboardThatFailsIsNotGone(t *testing.T) {
	for name, c := range map[string]struct {
		err        error
		kind       device.RefusalKind
		unanswered bool
	}{
		"can't be opened": {errors.New("access is denied"), device.Failed, false},
		"no answer":       {fmt.Errorf("writing: %w", device.ErrTimeout), device.NotRefused, true},
		"not there":       {ErrNotFound, device.NotRefused, false},
		"pulled out":      {fmt.Errorf("writing: %w", device.ErrDisconnected), device.NotRefused, false},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				err := c.err
				l := newLoop(Deps{
					Open:    func() (Transport, error) { return &fake{}, err },
					Running: func([]string) (map[string]bool, error) { return nil, nil },
				})
				defer l.drop()
				l.cfg = &layout.Config{}
				l.tick(context.Background())
				if s := l.status; s.Connected || s.Refusal.Kind != c.kind || s.Unanswered != c.unanswered {
					t.Errorf("%+v", s)
				}
				err = nil
				time.Sleep(lookEvery)
				l.tick(context.Background())
				if s := l.status; !s.Connected || s.Refusal != (device.Refusal{}) || s.Unanswered {
					t.Errorf("once it works: %+v", s)
				}
				l.failed(c.err)
				if s := l.status; s.Connected || s.Refusal.Kind != c.kind || s.Unanswered != c.unanswered {
					t.Errorf("in use: %+v", s)
				}
			})
		})
	}
}
