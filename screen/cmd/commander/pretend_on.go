// SPDX-License-Identifier: GPL-2.0-or-later

//go:build pretend

package main

import (
	"context"
	"path/filepath"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
)

const isTestVersion = true

const pretendLook = 2 * time.Second

var pretendSum string

func pretendProgram(exe string, portable bool) (pretending, bool) {
	if exe == "" || !portable || pretendSum == "" {
		return pretending{}, false
	}
	at := func(name string) string { return filepath.Join(filepath.Dir(exe), name) }
	return pretending{
		program: func() (string, string, bool) { return at("commander-devices-pretend.exe"), pretendSum, true },
		args:    []string{"keyboard", "mouse", "read_only_mouse", "controller", "--follow", at("pretend.txt")},
		plugged: func([]uint16) ([]device.Plugged, error) {
			return []device.Plugged{{Vendor: 0x1532, Product: 0xff01}, {Vendor: 0x1532, Product: 0xff02}, {Vendor: 0x1532, Product: 0xff03}, {Vendor: 0x1e71, Product: 0xff02}}, nil
		},
		follows: func(ctx context.Context, changed func()) {
			t := time.NewTicker(pretendLook)
			defer t.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-t.C:
					changed()
				}
			}
		},
	}, true
}
