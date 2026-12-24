// SPDX-License-Identifier: GPL-2.0-or-later

//go:build !windows

package tray

import (
	"context"
	"errors"
)

type Tray struct{}

var errOnlyWindows = errors.New("the tray icon is only available on Windows")

func Run(ctx context.Context, o Options) (*Tray, error) { return nil, errOnlyWindows }

func (t *Tray) SetTip(s string) {}

func (t *Tray) SetFailed(failed bool) {}

func (t *Tray) SetAlert(on bool) {}

func (t *Tray) SetMain(ico []byte) {}

func (t *Tray) SetSecond(ico []byte, tip string) {}

func (t *Tray) Balloon(title, text string) {}

func (t *Tray) BalloonAction(title, text string, onClick func()) {}

func (t *Tray) Done() <-chan struct{} {
	c := make(chan struct{})
	close(c)
	return c
}
