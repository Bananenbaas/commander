// SPDX-License-Identifier: GPL-2.0-or-later

package keys

import (
	"testing"

	"golang.org/x/sys/windows"
)

func TestProcessIntegrity(t *testing.T) {
	var token windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_QUERY, &token); err != nil {
		t.Fatal(err)
	}
	defer token.Close()
	got, err := integrity(token)
	if err != nil {
		t.Fatal(err)
	}
	own, err := integrity(windows.GetCurrentProcessToken())
	if err != nil || got != own || got == 0 {
		t.Fatalf("process integrity %d, current token %d, error %v", got, own, err)
	}
}
