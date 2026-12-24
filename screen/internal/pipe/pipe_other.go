// SPDX-License-Identifier: GPL-2.0-or-later

//go:build !windows

package pipe

import (
	"errors"
	"io"
	"time"
)

type Listener struct{}

func userSID() (string, error) { return "", errors.ErrUnsupported }

func Listen(name string) (*Listener, error) { return nil, errors.ErrUnsupported }

func (l *Listener) Accept() (io.ReadWriteCloser, error) { return nil, errors.ErrUnsupported }

func (l *Listener) Close() error { return errors.ErrUnsupported }

func Dial(name string, timeout time.Duration) (io.ReadWriteCloser, error) {
	return nil, errors.ErrUnsupported
}
