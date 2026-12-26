// SPDX-License-Identifier: GPL-2.0-or-later

//go:build !windows && !linux

package keys

import "context"

func Listen(ctx context.Context, seen func(Event)) (<-chan Event, error) {
	return nil, ErrUnsupported
}
