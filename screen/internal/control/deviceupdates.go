// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/panics"
)

func (s *Service) setDeviceChecks(on *bool) error {
	c := s.d.DeviceUpdates
	if on != nil {
		if c == nil {
			return fmt.Errorf("device updates aren't available")
		}
		if err := c.SetEnabled(*on); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) deviceUpdate(ctx context.Context, call string, args json.RawMessage) (any, error) {
	c := s.d.DeviceUpdates
	hide := call == "hideDeviceUpdate"
	if !hide && !noArgs(args) || c == nil || !s.kb7Open() {
		return nil, fmt.Errorf("%s: unavailable", call)
	}
	if hide {
		var shown struct {
			Date string `json:"date"`
		}
		if err := json.Unmarshal(args, &shown); err != nil {
			return nil, fmt.Errorf("%s: %w", call, err)
		}
		if err := c.Hide(shown.Date); err != nil {
			return nil, fmt.Errorf("%s: %w", call, err)
		}
		s.queueState()
	} else {
		if s.d.Stopping != nil {
			var cancel context.CancelFunc
			ctx, cancel = context.WithCancel(ctx)
			defer cancel()
			stop := context.AfterFunc(s.d.Stopping, func() { defer panics.Log(); cancel() })
			defer stop()
		}
		if err := c.Check(ctx, true, time.Now()); err != nil {
			return nil, fmt.Errorf("Could not check for KB7 updates. Try again later.")
		}
	}
	return c.Status(), nil
}

func (s *Service) DeviceUpdateChanged() { s.queueState() }
