// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import (
	"fmt"

	"github.com/Bananenbaas/commander/screen/internal/device"
)

const lampArrayPage uint16 = 0x59

type Setting int

const (
	NotSet Setting = iota
	TurnedOff
	TurnedOn
)

func (s Setting) String() string {
	switch s {
	case TurnedOff:
		return textOff
	case TurnedOn:
		return textOn
	}
	return textNotSet
}

type WindowsLighting struct {
	All, This Setting
}

func (w WindowsLighting) on() bool {
	if w.This != NotSet {
		return w.This == TurnedOn
	}
	return w.All == TurnedOn
}

func (w WindowsLighting) unset() bool { return w.All == NotSet && w.This == NotSet }

func lampArrays(vendor, product uint16, cs []device.HIDCollection) []string {
	var paths []string
	for _, c := range cs {
		if c.Vendor == vendor && c.Product == product && c.UsagePage == lampArrayPage {
			paths = append(paths, c.Path)
		}
	}
	return paths
}

func (r *runner) windowsLightingLines(j *job) []string {
	paths := lampArrays(j.group[0].Vendor, j.group[0].Product, j.group)
	if len(paths) == 0 {
		return []string{textNotOffered}
	}
	var out []string
	for _, p := range paths {
		w, err := r.sys.WindowsLighting(p)
		if err != nil {
			out = append(out, fmt.Sprintf(textNotChecked, r.outside(err.Error())))
			continue
		}
		out = append(out, fmt.Sprintf(textWindowsLighting, w.All, w.This))
	}
	return out
}

func (r *runner) guard(j *job, cs []device.HIDCollection) func() error {
	programs := guardFor(r.running, j.dev.Programs)
	paths := lampArrays(j.dev.Vendor, j.dev.Product, cs)
	free := func() error {
		if err := programs(); err != nil {
			return err
		}
		for _, p := range paths {
			w, err := r.sys.WindowsLighting(p)
			if err != nil || w.on() {
				return &BlockedError{Windows: true, Err: err}
			}
			if w.unset() && !j.looked {
				return &BlockedError{Windows: true, Unset: true}
			}
		}
		return nil
	}
	return func() error {
		for range watchTries {
			if err := r.watchGuard(j.dev.Watch); err != nil {
				return err
			}
			if err := free(); err != nil {
				return err
			}
			if r.readLately(j.dev.Watch) {
				return nil
			}
		}
		return r.notWatched(r.watching, errNoReading)
	}
}
