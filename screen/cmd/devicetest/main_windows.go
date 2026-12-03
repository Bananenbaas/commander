// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"os"
	"path/filepath"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/hidpp"
	"github.com/Bananenbaas/commander/screen/internal/testtool"
)

func main() {
	dir := "."
	if exe, err := os.Executable(); err == nil {
		dir = filepath.Dir(exe)
	}
	os.Exit(run(os.Stdin, os.Stdout, system{
		list:      device.ListHID,
		openHIDPP: hidpp.OpenTransport,
		openFeature: func(c device.HIDCollection) (featureTransport, error) {
			return device.OpenFeature(c.Path)
		},
		openReports: func(c device.HIDCollection) (reportTransport, error) {
			return device.OpenInOut(c.Path, c.InputLen, c.OutputLen)
		},
		sleep:    time.Sleep,
		openURL:  testtool.OpenURL,
		showFile: testtool.ShowFile,
		windows:  testtool.WindowsVersion(),
		dir:      dir,
		now:      time.Now(),
		clock:    time.Now,
	}))
}
