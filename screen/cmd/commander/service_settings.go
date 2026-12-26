// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"errors"
	"fmt"

	"github.com/Bananenbaas/commander/screen/internal/appdata"
	"github.com/Bananenbaas/commander/screen/internal/winsvc"
)

func switchWithSettings(name string, on bool, read func(string) (winsvc.State, error), change func(serviceArgs) error) error {
	svc, ok := winsvc.Lookup(name)
	if !ok {
		return winsvc.ErrUnknown
	}
	sa := serviceArgs{name: name, on: on}
	if svc.Program {
		if on {
			return winsvc.ErrOnlyOff
		}
		return change(sa)
	}
	st, err := read(name)
	if err != nil {
		return err
	}
	if !st.Installed || !st.Start.CanRestore() {
		return fmt.Errorf("can't restore the startup type of %s", name)
	}
	saved, err := appdata.ServiceStart(name)
	if err != nil {
		return err
	}
	if saved != "" && saved != "auto" && saved != "manual" && saved != "delayed" {
		return fmt.Errorf("invalid startup type for %s", name)
	}
	fresh := !on && saved == ""
	if fresh {
		mode := map[winsvc.Start]string{winsvc.StartAuto: "auto", winsvc.StartManual: "manual", winsvc.StartDelayed: "delayed"}[st.Start]
		if err := appdata.SaveServiceStart(name, mode); err != nil {
			return err
		}
	}
	if on && saved != "auto" {
		sa.mode = saved
	}
	err = change(sa)
	if fresh && unchangedStart(err) {
		return errors.Join(err, appdata.SaveServiceStart(name, ""))
	}
	if on && err == nil && saved != "" {
		return appdata.SaveServiceStart(name, "")
	}
	return err
}

func unchangedStart(err error) bool {
	if errors.Is(err, winsvc.ErrRefused) {
		return true
	}
	var se *winsvc.SwitchError
	if !errors.As(err, &se) {
		return false
	}
	switch se.Step {
	case winsvc.StepOpen, winsvc.StepStatus, winsvc.StepSetStart:
		return true
	case winsvc.StepStop, winsvc.StepStopWait:
		return !se.Manual
	}
	return false
}
