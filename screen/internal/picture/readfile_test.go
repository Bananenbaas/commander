// SPDX-License-Identifier: GPL-2.0-or-later

package picture

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

type endless struct{ read int }

func (e *endless) Read(b []byte) (int, error) {
	e.read += len(b)
	return len(b), nil
}

func TestReadingStopsAtTheLimit(t *testing.T) {
	const most = 1000
	from := &endless{}
	if _, err := readAll(from, most); !errors.Is(err, ErrFileTooLarge) || from.read > most+1 {
		t.Errorf("a file that grows: %v after %d bytes", err, from.read)
	}
	path := filepath.Join(t.TempDir(), "a.png")
	for size, want := range map[int]error{0: nil, most: nil, most + 1: ErrFileTooLarge} {
		if err := os.WriteFile(path, make([]byte, size), 0o600); err != nil {
			t.Fatal(err)
		}
		if data, err := ReadFile(path, most); !errors.Is(err, want) || err == nil && len(data) != size {
			t.Errorf("%d bytes: %d read, %v, want %v", size, len(data), err, want)
		}
	}
	if _, err := ReadFile(path+"x", most); !IsOpenError(err) {
		t.Errorf("a file that isn't there: %v", err)
	}
}
