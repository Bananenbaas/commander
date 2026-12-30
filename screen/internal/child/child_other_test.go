// SPDX-License-Identifier: GPL-2.0-or-later

//go:build !windows

package child

import (
	"os"
	"testing"
)

func onlyHere(string) int { return 1 }

func handles(t *testing.T) int {
	t.Helper()
	list, err := os.ReadDir("/dev/fd")
	if err != nil {
		t.Fatal(err)
	}
	return len(list)
}
