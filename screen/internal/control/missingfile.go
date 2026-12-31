// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"context"
	"errors"
	"fmt"

	"github.com/Bananenbaas/commander/screen/internal/device"
)

func (s *Service) missingFile() string {
	if s.d.MissingFile == nil {
		return ""
	}
	return s.d.MissingFile()
}

func (e *deviceInfo) needs(file string) {
	e.trouble(device.Failed)
	e.Missing = file
}

func (s *Service) fetchFile(ctx context.Context) (any, error) {
	if s.d.FetchFile == nil {
		return nil, errors.New("fetchFile: " + reasonInLogText)
	}
	if err := s.d.FetchFile(ctx); err != nil {
		return nil, fmt.Errorf("fetchFile: %w", err)
	}
	s.queueState()
	return map[string]any{"ok": true}, nil
}
