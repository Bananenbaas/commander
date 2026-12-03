// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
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
		openReports: func(c device.HIDCollection) (reportTransport, error) {
			return device.OpenInOut(c.Path, c.InputLen, c.OutputLen)
		},
		sleep:    time.Sleep,
		openURL:  openURL,
		showFile: showFile,
		windows:  fmt.Sprintf("Windows %d.%d.%d", v.MajorVersion, v.MinorVersion, v.BuildNumber),
		dir:      dir,
		now:      time.Now(),
		clock:    time.Now,
	}))
}

// showFile opens Windows Explorer on the file's folder with the file
// selected (explorer.exe /select,"<path>"). Explorer's exit code says
// nothing about whether the window opened, so only a start that fails is
// an error.
func showFile(path string) error {
	exe := filepath.Join(os.Getenv("SystemRoot"), "explorer.exe")
	if os.Getenv("SystemRoot") == "" {
		exe = "explorer.exe"
	}
	cmd := exec.Command(exe)
	// The path in quotes after the comma, as Explorer reads it; exec would
	// quote the whole argument instead.
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `explorer.exe /select,"` + path + `"`}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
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
