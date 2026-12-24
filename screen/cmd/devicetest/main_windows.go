// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"os"
	"path/filepath"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/devicetest"
	"github.com/Bananenbaas/commander/screen/internal/testtool"
)

func main() {
	dir := "."
	if exe, err := os.Executable(); err == nil {
		dir = filepath.Dir(exe)
	}
	os.Exit(devicetest.Run(os.Stdin, os.Stdout, devicetest.System{
		Access:   devicetest.WindowsAccess(),
		List:     device.ListHID,
		OpenURL:  testtool.OpenURL,
		ShowFile: testtool.ShowFile,
		Version:  version,
		Windows:  testtool.WindowsVersion(),
		Dir:      dir,
		Now:      time.Now(),
	}))
}
