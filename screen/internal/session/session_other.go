// SPDX-License-Identifier: GPL-2.0-or-later

//go:build !windows

package session

import "context"

func Watch(ctx context.Context, on func(locked bool)) error { return nil }
