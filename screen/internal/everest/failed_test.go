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
				if c.unanswered {
					if s := l.status; s.Connected || s.Unanswered || s.Refusal.Kind != device.NotRefused {
						t.Errorf("first try: %+v", s)
					}
					time.Sleep(2 * time.Second)
					l.tick(context.Background())
				}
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

func TestEverestAnswersTheSecondStateRequest(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &fake{missState: true}
		l := newLoop(Deps{
			Open:    func() (Transport, error) { return f, nil },
			Running: func([]string) (map[string]bool, error) { return nil, nil },
		})
		defer l.drop()
		l.cfg = &layout.Config{}
		l.tick(context.Background())
		if s := l.status; s.Connected || s.Unanswered || s.Refusal.Kind != device.NotRefused {
			t.Errorf("first state request: %+v", s)
		}
		f.missState = false
		time.Sleep(2 * time.Second)
		l.tick(context.Background())
		if s := l.status; !s.Connected || s.Unanswered || s.Refusal.Kind != device.NotRefused {
			t.Errorf("second state request: %+v", s)
		}
	})
}

func TestUnreadLightingCollectionIsCheckedEveryTwoSeconds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		_, err := Find([]device.HIDCollection{{Vendor: Vendor, Product: Product, Unread: true}})
		var opens int
		l := newLoop(Deps{
			Open: func() (Transport, error) {
				opens++
				return nil, err
			},
			Running: func([]string) (map[string]bool, error) { return nil, nil },
		})
		l.cfg = &layout.Config{}
		for second := 0; second <= 10; second++ {
			l.tick(context.Background())
			if opens != 1+second/2 {
				t.Errorf("after %d seconds Commander looked %d times", second, opens)
			}
			if second < 10 && l.status.Refusal.Kind != device.NotRefused {
				t.Fatal(l.status)
			}
			time.Sleep(time.Second)
		}
		if l.status.Refusal.Kind != device.Failed {
			t.Errorf("after ten seconds: %+v", l.status)
		}
	})
}
