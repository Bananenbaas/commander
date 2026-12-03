// SPDX-License-Identifier: GPL-2.0-or-later

package testtool

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/windows"
)

// WindowsVersion is "Windows 10.0.26200", for the top of a report.
func WindowsVersion() string {
	v := windows.RtlGetVersion()
	return fmt.Sprintf("Windows %d.%d.%d", v.MajorVersion, v.MinorVersion, v.BuildNumber)
}

// ShowFile opens Windows Explorer on the file's folder with the file
// selected (explorer.exe /select,"<path>"). Explorer's exit code says
// nothing about whether the window opened, so only a start that fails is
// an error.
func ShowFile(path string) error {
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

// OpenURL opens the page in the default browser (ShellExecute "open").
func OpenURL(u string) error {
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
