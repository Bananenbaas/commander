// SPDX-License-Identifier: GPL-2.0-or-later

//go:build !windows

// Package session tells when Windows locks and unlocks the user's session,
// for the DisplayPad's lock picture.
package session

import "context"

// Watch does nothing on this system: there is no lock handling. It
// returns nil.
func Watch(ctx context.Context, on func(locked bool)) error { return nil }
