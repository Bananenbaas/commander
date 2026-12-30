// SPDX-License-Identifier: GPL-2.0-or-later

package plugin

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"syscall"
	"testing"
)

func TestAPathThatCannotBeReadIsNamedInShort(t *testing.T) {
	long := strings.Repeat("a", 75000)
	code := syscall.Errno(5)
	for _, err := range []error{
		&fs.PathError{Op: "lstat", Path: long, Err: code},
		fmt.Errorf("walking: %w", &fs.PathError{Op: "stat", Path: long, Err: code}),
	} {
		got := unreadable(long, err)
		if n := len(got.Error()); n > 500 {
			t.Errorf("a message of %d bytes", n)
		}
		if !errors.Is(got, code) || !isFileError(got) {
			t.Errorf("%.200v no longer says what went wrong", got)
		}
	}
}
