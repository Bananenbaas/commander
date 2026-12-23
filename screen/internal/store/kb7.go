// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"fmt"
	"path/filepath"

	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/proto"
)

// SaveScreenOffAfter writes devices/kb7/settings.toml with the KB7's screen
// timeout, minutes 1 to 30, creating the folder devices/kb7/ when needed.
// Nothing is written unless the folder with the new file loads. The change is
// a Reload: the loop reads the KB7's value at its next connect and writes this
// one when it differs.
func SaveScreenOffAfter(dir string, minutes int) (Result, error) {
	if minutes < proto.MinScreenOff || minutes > proto.MaxScreenOff {
		return Result{}, fmt.Errorf("the screen timeout is %d to %d minutes, not %d", proto.MinScreenOff, proto.MaxScreenOff, minutes)
	}
	saveMu.Lock()
	defer saveMu.Unlock()
	abs, err := filepath.Abs(dir)
	if err != nil {
		return Result{}, err
	}
	m := int64(minutes)
	data, err := (&layout.KB7File{Screen: &layout.KB7Screen{OffAfter: &m}}).Encode()
	if err != nil {
		return Result{}, err
	}
	writes := []Write{{Rel: layout.KB7SettingsFile, Data: data}}
	if _, err := layout.LoadWith(abs, asFiles(writes)); err != nil {
		return Result{}, otherFile(err)
	}
	res := Result{Change: Reload}
	if err := commit(abs, writes, &res); err != nil {
		return res, err
	}
	res.Version = Version(data)
	return res, nil
}

// kb7Lossless is layoutLossless for devices/kb7/settings.toml.
func kb7Lossless(data []byte) bool {
	f, err := layout.DecodeKB7File(data)
	if err != nil {
		return false
	}
	out, err := f.Encode()
	return err == nil && string(out) == string(data)
}
