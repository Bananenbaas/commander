// SPDX-License-Identifier: GPL-2.0-or-later

//go:build !windows

package appdata

import (
	"bytes"
	"testing"
)

// The seal of other systems round-trips. It binds nothing to a user.
func TestPlainSeal(t *testing.T) {
	plain := consentText("weather", "sha256-v1:aa")
	sealed, err := plainSealer{}.seal(plain)
	if err != nil {
		t.Fatal(err)
	}
	got, err := plainSealer{}.open(sealed)
	if err != nil || !bytes.Equal(got, plain) {
		t.Fatalf("open = %q, %v; want %q", got, err, plain)
	}
}
