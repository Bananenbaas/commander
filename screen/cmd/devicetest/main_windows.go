// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"errors"
	"io"
	"os"
	"os/user"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/sys/windows/registry"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/deviceread"
	"github.com/Bananenbaas/commander/screen/internal/devicetest"
	"github.com/Bananenbaas/commander/screen/internal/procs"
	"github.com/Bananenbaas/commander/screen/internal/testtool"
)

var errNotOpened = errors.New("the device wasn't opened for this kind of report")

var colorWords = []string{
	"red", "green", "blue", "white", "black", "gray", "grey", "brown", "yellow",
	"orange", "pink", "purple", "violet", "cyan", "magenta", "gold", "silver",
}

func realSystem() (devicetest.System, error) {
	exe, err := os.Executable()
	if err != nil {
		return devicetest.System{}, err
	}
	dir := filepath.Dir(exe)
	board, maker := boardInfo()
	return devicetest.System{
		Windows:    testtool.WindowsVersion(),
		Board:      board,
		BoardMaker: maker,
		Personal:   personalNames(),
		Devices:    devicetest.Devices(board),
		List:       device.ListHID,
		Open:       open,
		Programs:   runningPrograms,

		WindowsLighting: windowsLighting,
		Access:          deviceread.WindowsAccess(),

		Report: func(name string) (devicetest.ReportFile, error) {
			f, err := os.OpenFile(filepath.Join(dir, name), os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o644)
			if err != nil {
				return nil, err
			}
			return savedFile{f}, nil
		},
		OpenURL:    testtool.OpenURL,
		ShowReport: func(name string) error { return testtool.ShowFile(filepath.Join(dir, name)) },
	}, nil
}

type savedFile struct {
	*os.File
}

func (f savedFile) Prepend(summary []byte) error {
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	body, err := io.ReadAll(f)
	if err != nil {
		return err
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	_, err = f.Write(append(summary, body...))
	return err
}

func (f savedFile) Write(b []byte) (int, error) {
	n, err := f.File.Write(b)
	if err != nil {
		return n, err
	}
	return n, f.Sync()
}

func runningPrograms() ([]string, error) {
	list, err := procs.List()
	if err != nil {
		return nil, err
	}
	names := make([]string, len(list))
	for i, p := range list {
		names[i] = p.Name
	}
	return names, nil
}

func boardInfo() (string, string) {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `HARDWARE\DESCRIPTION\System\BIOS`, registry.QUERY_VALUE)
	if err != nil {
		return "", ""
	}
	defer k.Close()
	name, _, _ := k.GetStringValue("BaseBoardProduct")
	maker, _, _ := k.GetStringValue("BaseBoardManufacturer")
	return name, maker
}

func personalNames() []string {
	names := []string{os.Getenv("USERNAME"), os.Getenv("COMPUTERNAME")}
	if p := os.Getenv("USERPROFILE"); p != "" {
		names = append(names, filepath.Base(p))
	}
	if u, err := user.Current(); err == nil {
		names = append(append(names, u.Name), nameWords(u.Name)...)
	}
	return names
}

func nameWords(name string) []string {
	apart := func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune("-'\u2019", r)
	}
	return slices.DeleteFunc(strings.FieldsFunc(name, apart), func(w string) bool {
		return utf8.RuneCountInString(w) < 3 || slices.Contains(colorWords, strings.ToLower(w))
	})
}

type handle struct {
	feature *device.Feature
	reports *device.InOut
}

func open(c device.HIDCollection, use devicetest.Use) (devicetest.Handle, error) {
	h := &handle{}
	var err error
	if use.Feature {
		if h.feature, err = device.OpenFeature(c.Path); err != nil {
			return nil, err
		}
	}
	if use.Output {
		if h.reports, err = device.OpenInOut(c.Path, max(c.InputLen, 1), c.OutputLen); err != nil {
			h.Close()
			return nil, err
		}
	}
	return h, nil
}

func (h *handle) SetFeature(report []byte) error {
	if h.feature == nil {
		return errNotOpened
	}
	return h.feature.SetFeature(report)
}

func (h *handle) GetFeature(report []byte) error {
	if h.feature == nil {
		return errNotOpened
	}
	return h.feature.GetFeature(report)
}

func (h *handle) GetFeatureCount(report []byte) (int, error) {
	if h.feature == nil {
		return 0, errNotOpened
	}
	return h.feature.GetFeatureCount(report)
}

func (h *handle) Write(report []byte) error {
	if h.reports == nil {
		return errNotOpened
	}
	return h.reports.Write(report)
}

func (h *handle) Read(timeout time.Duration) ([]byte, error) {
	if h.reports == nil {
		return nil, errNotOpened
	}
	return h.reports.Read(timeout)
}

func (h *handle) Flush() error {
	if h.reports == nil {
		return errNotOpened
	}
	return h.reports.Flush()
}

func (h *handle) Close() error {
	var errs []error
	if h.feature != nil {
		errs = append(errs, h.feature.Close())
	}
	if h.reports != nil {
		errs = append(errs, h.reports.Close())
	}
	return errors.Join(errs...)
}
