// SPDX-License-Identifier: GPL-2.0-or-later

//go:build !(windows && amd64)

package audio

import (
	"errors"
	"runtime"
)

func openEngine(func(), func(string, ...any)) (engine, error) {
	if runtime.GOOS == "windows" {
		return nil, errors.New("the mixer needs 64-bit x86 Windows")
	}
	return nil, ErrUnsupported
}
