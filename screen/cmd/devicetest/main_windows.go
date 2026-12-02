// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/windows"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/hidpp"
)

func main() {
	dir := "."
	if exe, err := os.Executable(); err == nil {
		dir = filepath.Dir(exe)
	}
	v := windows.RtlGetVersion()
	os.Exit(run(os.Stdin, os.Stdout, system{
		list:      device.ListHID,
		openHIDPP: hidpp.OpenTransport,
		openFeature: func(c device.HIDCollection) (featureTransport, error) {
			return device.OpenFeature(c.Path)
		},
		sleep:   time.Sleep,
		openURL: openURL,
		windows: fmt.Sprintf("Windows %d.%d.%d", v.MajorVersion, v.MinorVersion, v.BuildNumber),
		dir:     dir,
		now:     time.Now(),
		clock:   time.Now,
	}))
}

// openURL opens the page in the default browser (ShellExecute "open").
func openURL(u string) error {
	verb, err := windows.UTF16PtrFromString("open")
	if err != nil {
		return err
	}
	file, err := windows.UTF16PtrFromString(u)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, verb, file, nil, nil, windows.SW_SHOWNORMAL)
}
