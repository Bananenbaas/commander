// SPDX-License-Identifier: GPL-2.0-or-later

package mouse

import (
	"bytes"
	"fmt"
	"slices"

	"github.com/Bananenbaas/commander/screen/internal/g703"
	"github.com/Bananenbaas/commander/screen/internal/hidpp"
)

// Restored is what a restore of the mouse defaults did.
type Restored struct {
	Written          []uint16 // the sectors written
	Skipped          []uint16 // saved sectors whose own check value does not match
	DirectoryDiffers bool     // the mouse's list of profiles is not the saved one; it is left alone
	Reading          Reading  // the mouse after the work; not Found when it was not read
}

// RestoreDefaults writes the mouse defaults back: every saved profile
// sector that differs from what the mouse holds, lowest first, each read
// back. The directory is never written. A sector whose check value is bad
// in the mouse is written like any other, which is the way out of a
// profile that cannot be read; a saved sector whose own check value is bad
// is skipped. A read back that differs is written once more and read back,
// and the restore stops with ErrReadBack. At the end the mouse loads its
// current profile again.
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
	var rerr error
	// What each sector is known to hold now: read, or written and read
	// back.
	holds := map[uint16][]byte{}
	for _, n := range sectors {
		want := snap.Sectors[n]
		if n == 0 || g703.Check(want) != nil {
			res.Skipped = append(res.Skipped, n)
			continue
		}
		held, err := d.ReadSector(n, g703.SectorSize)
		if err != nil {
			rerr = fmt.Errorf("mouse: %w", notFound(err))
			break
		}
		if bytes.Equal(held, want) {
			holds[n] = held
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
		holds[n] = want
	}

	// The mouse loads its profile again.
	sel := current
	if sel == 0 {
		sel = shown(entries, 0)
	}
	if sel != 0 {
		err := d.SetCurrentProfile(sel)
		if err != nil && rerr == nil {
			rerr = fmt.Errorf("mouse: the mouse defaults were written, but the mouse did not load its profile: %w", err)
		}
		if err == nil {
			// After the select, its lighting in use is sent live.
			data, ok := holds[sel]
			if !ok {
				data, err = d.ReadSector(sel, g703.SectorSize)
			}
			if err != nil {
				o.logf("mouse: the lighting was not sent live: sector %04x could not be read: %v", sel, err)
			} else {
				o.sendLive(d, data)
			}
		}
	}
	if rerr == nil {
		o.logf("mouse: mouse defaults restored (sectors %v)", res.Written)
	}
	res.Reading = o.fresh(c, ghub)
	return res, rerr
}
