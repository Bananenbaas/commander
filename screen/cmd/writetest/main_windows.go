// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/procs"
	"github.com/Bananenbaas/commander/screen/internal/testtool"
)

func main() {
	dir := "."
	if exe, err := os.Executable(); err == nil {
		dir = filepath.Dir(exe)
	}
	os.Exit(run(os.Stdin, os.Stdout, system{
		list:      device.ListHID,
		open:      openDeck,
		makerRuns: makerRuns,
		openURL:   testtool.OpenURL,
		showFile:  testtool.ShowFile,
		windows:   testtool.WindowsVersion(),
		dir:       dir,
		now:       time.Now(),
		clock:     time.Now,
	}))
}

// makerRuns reports whether one of the programs of Elgato's Stream Deck
// software runs.
func makerRuns() (bool, error) {
	m, err := procs.Running(procs.StreamDeck)
	if err != nil {
		return false, err
	}
	for _, runs := range m {
		if runs {
			return true, nil
		}
	}
	return false, nil
}

// winDeck is the Stream Deck's collection opened twice: once for its
// feature reports and once for its output and input reports.
type winDeck struct {
	*device.Feature
	io *device.InOut
}

func openDeck(c device.HIDCollection) (deck, error) {
	f, err := device.OpenFeature(c.Path)
	if err != nil {
		return nil, err
	}
	x, err := device.OpenInOut(c.Path, c.InputLen, c.OutputLen)
	if err != nil {
		f.Close()
		return nil, err
	}
	return &winDeck{Feature: f, io: x}, nil
}

func (d *winDeck) Write(report []byte) error                  { return d.io.Write(report) }
func (d *winDeck) Flush() error                               { return d.io.Flush() }
func (d *winDeck) Read(timeout time.Duration) ([]byte, error) { return d.io.Read(timeout) }

func (d *winDeck) Close() error {
	return errors.Join(d.Feature.Close(), d.io.Close())
}
