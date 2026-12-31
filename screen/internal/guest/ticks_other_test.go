// SPDX-License-Identifier: GPL-2.0-or-later

//go:build !windows

package guest

import (
	"testing"
	"time"
)

var start = time.Now()

func sinceStart(*testing.T) time.Duration { return time.Since(start) }
