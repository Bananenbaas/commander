// SPDX-License-Identifier: GPL-2.0-or-later

package access

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/apply"
	"github.com/Bananenbaas/commander/screen/internal/defaults"
	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/keyboard"
	"github.com/Bananenbaas/commander/screen/internal/ledger"
	"github.com/Bananenbaas/commander/screen/internal/procs"
)

const LedgerName = ".kb7screen-state.json"

var ErrApplyStopped = errors.New("stopped after the current picture; the ledger is saved")

func SwarmRunning() ([]string, error) {
	m, err := procs.Running(procs.Swarm)
	if err != nil {
		return nil, fmt.Errorf("cannot tell whether Swarm II runs: %w", err)
	}
	var names []string
	for _, n := range procs.Swarm {
		if m[n] {
			names = append(names, n)
		}
	}
	return names, nil
}

func RefuseWhileSwarm(what string) error {
	names, err := SwarmRunning()
	if err != nil {
		return err
	}
	if len(names) > 0 {
		return fmt.Errorf("%s is running. Close it, then %s again. Otherwise, it will overwrite your buttons and react when you press them.", strings.Join(names, " and "), what)
	}
	return nil
}

func OpenKeyboard() (*keyboard.KB, error) { return OpenKeyboardTraced(nil, "") }

func OpenKeyboardTraced(t *device.Trace, label string) (*keyboard.KB, error) {
	dev, err := t.Open(label, device.Open)
	if err != nil {
		return nil, err
	}
	return keyboard.New(dev), nil
}

func ProgramRunning(name string) bool {
	m, err := procs.Running([]string{name})
	return err == nil && m[name]
}

func LoadLedger(dir string) (*ledger.Ledger, func() error, error) {
	path := filepath.Join(dir, LedgerName)
	l, err := ledger.Load(path)
	if err != nil {
		return nil, nil, err
	}
	return l, func() error { return l.Save(path) }, nil
}

const (
	DefaultsSavedFactory = "Default settings saved (factory settings)"
	DefaultsSavedFound   = "Default settings saved (the settings Commander found on the KB7)"
)

func DefaultsSavedFoundOf(device string) string {
	return "Default settings saved (the settings Commander found on " + device + ")"
}

func SaveDefaults(kb apply.Keyboard, l *ledger.Ledger, dir, version string) (saved string, err error) {
	if version == "" {
		version = "dev"
	}
	ok, err := apply.EnsureDefaults(kb, l, dir, defaults.Info{Taken: time.Now(), Version: version})
	if err != nil {
		return "", fmt.Errorf("the default settings could not be saved. Nothing was changed: %w", err)
	}
	if !ok {
		return "", nil
	}
	if info, err := defaults.ReadInfo(dir); err == nil && info.Kind == defaults.KindFactory {
		return DefaultsSavedFactory, nil
	}
	return DefaultsSavedFound, nil
}

func SaveAfter(workErr error, save func() error, stopped error) error {
	saveErr := save()
	switch {
	case workErr != nil && saveErr != nil:
		return errors.Join(workErr, fmt.Errorf("saving the ledger: %w", saveErr))
	case saveErr != nil:
		return fmt.Errorf("saving the ledger: %w", saveErr)
	case errors.Is(workErr, apply.ErrStopped):
		return stopped
	}
	return workErr
}
