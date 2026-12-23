// SPDX-License-Identifier: GPL-2.0-or-later

package supervisor

import (
	"errors"
	"os"

	"github.com/Bananenbaas/commander/screen/internal/runlock"
	"github.com/Bananenbaas/commander/screen/internal/store"
)

var ErrFolderRuns = errors.New("Commander or kb7screen run is already running for this folder")

func Convert(dir string, logf func(string, ...any)) error {
	if fi, err := os.Stat(dir); err == nil && !fi.IsDir() {
		return nil
	}
	if old, err := store.IsOldFolder(dir, nil); err != nil || !old {
		return err
	}
	release, err := runlock.Acquire(dir)
	if errors.Is(err, runlock.ErrHeld) {
		if needs, err := store.NeedsConversion(dir); err == nil && !needs {
			return nil
		}
		return ErrFolderRuns
	}
	if err != nil {
		return err
	}
	return errors.Join(store.Convert(dir, logf), release())
}
