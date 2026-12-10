// SPDX-License-Identifier: GPL-2.0-or-later

package appdata

import (
	"bytes"
	"errors"
	"testing"

	"golang.org/x/sys/windows"
)

// The DPAPI seal opens to what was sealed, does not hold it in plain text,
// and does not open with another entropy or with any byte changed. It
// uses no file.
func TestDPAPISeal(t *testing.T) {
	plain := consentText("weather", "sha256-v1:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")
	sealed, err := dpapiSealer{}.seal(plain)
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	if bytes.Contains(sealed, plain) || bytes.Contains(sealed, []byte("weather")) {
		t.Fatal("the seal holds the plain text")
	}
	got, err := dpapiSealer{}.open(sealed)
	if err != nil || !bytes.Equal(got, plain) {
		t.Fatalf("open = %q, %v; want %q", got, err, plain)
	}
	// The error text is in the language of Windows: compare the code.
	if _, err := dpapiUnprotect(sealed, []byte("another program")); !errors.Is(err, windows.ERROR_INVALID_DATA) {
		t.Fatalf("open with another entropy = %v, want ERROR_INVALID_DATA", err)
	}
	if _, err := dpapiUnprotect(sealed, nil); err == nil {
		t.Fatal("opened without the entropy")
	}
	for _, i := range []int{len(sealed) / 2, len(sealed) - 1} {
		flipped := bytes.Clone(sealed)
		flipped[i] ^= 0x01
		if got, err := (dpapiSealer{}).open(flipped); err == nil {
			t.Fatalf("a seal with byte %d of %d changed opened to %q", i, len(sealed), got)
		}
	}
}
