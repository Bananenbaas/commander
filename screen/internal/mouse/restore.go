// SPDX-License-Identifier: GPL-2.0-or-later

package mouse

import (
	"bytes"
	"fmt"
	"slices"

	"github.com/Bananenbaas/commander/screen/internal/g703"
	"github.com/Bananenbaas/commander/screen/internal/hidpp"
)

type Restored struct {
	Written          []uint16
	Skipped          []uint16
	DirectoryDiffers bool
	Reading          Reading
}

func (o *Owner) RestoreDefaults() (Restored, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	res, err := o.restore()
	if err != nil {
		o.logf("mouse: restore: %v", err)
	}
	return res, err
}

func (o *Owner) restore() (Restored, error) {
	ghub := o.ghubRunning()
	if ghub {
		return Restored{}, ErrGHub
	}
	c, err := o.open()
	if err != nil {
		return Restored{}, err
	}
	defer c.d.Close()
	d := c.d
	refuse := func(err error) (Restored, error) {
		return Restored{Reading: o.fresh(c, ghub)}, err
	}

	mode, err := d.OnboardMode()
	if err != nil {
		return Restored{}, notFound(err)
	}
	if mode != hidpp.ModeOnboard {
		return refuse(ErrGHub)
	}
	snap, _, err := LoadDefaults(o.Dir)
	if err != nil {
		return refuse(err)
	}
	current, err := d.CurrentProfile()
	if err != nil {
		return Restored{}, notFound(err)
	}
	directory, entries, err := readDirectory(d)
	if err != nil {
		return Restored{}, notFound(err)
	}
	res := Restored{DirectoryDiffers: !bytes.Equal(directory, snap.Directory)}

	sectors := make([]uint16, 0, len(snap.Sectors))
	for n := range snap.Sectors {
		sectors = append(sectors, n)
	}
	slices.Sort(sectors)
	var rerr, readErr error
	for _, n := range sectors {
		want := snap.Sectors[n]
		if n == 0 || g703.Check(want) != nil {
			res.Skipped = append(res.Skipped, n)
			continue
		}
		held, err := d.ReadSector(n, g703.SectorSize)
		if err != nil {
			readErr = err
			rerr = fmt.Errorf("mouse: %w", err)
			break
		}
		if bytes.Equal(held, want) {
			continue
		}
		if werr := writeChecked(d, n, want); werr != nil {
			if err := writeChecked(d, n, want); err != nil {
				rerr = fmt.Errorf("%w: sector %04x (%v), and the second write failed too: %v", ErrReadBack, n, werr, err)
			} else {
				rerr = fmt.Errorf("%w: sector %04x (%v); the second write was read back right", ErrReadBack, n, werr)
			}
			break
		}
		res.Written = append(res.Written, n)
	}

	sel := current
	if sel == 0 {
		sel = shown(entries, 0)
	}
	if sel != 0 {
		err := d.SetCurrentProfile(sel)
		if err != nil && rerr == nil {
			rerr = fmt.Errorf("%w: the mouse defaults were written, but the mouse did not load its profile: %w", ErrNotLoaded, err)
		}
		if err == nil {
			o.reload(d)
		}
	}
	if rerr == nil {
		o.logf("mouse: mouse defaults restored (sectors %v)", res.Written)
	}
	res.Reading = o.fresh(c, ghub)
	if readErr != nil {
		rerr = fmt.Errorf("mouse: %w", missing(readErr, res.Reading.Found))
	}
	return res, rerr
}
