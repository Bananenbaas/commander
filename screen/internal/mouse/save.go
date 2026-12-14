// SPDX-License-Identifier: GPL-2.0-or-later

package mouse

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/appdata"
	"github.com/Bananenbaas/commander/screen/internal/g703"
	"github.com/Bananenbaas/commander/screen/internal/hidpp"
)

// Edit is what the user wants a profile sector to hold, with the bytes
// the edit started from.
type Edit struct {
	Sector      uint16
	Base        []byte // what the edit started from
	RateMillis  byte
	DPI         [g703.DPISteps]uint16
	DefaultStep int
	Buttons     [g703.Buttons]g703.Binding
	// Lighting is the logo and the scroll wheel in use; nil keeps them as
	// read.
	Lighting *[g703.LEDZones]g703.LED
	// Still is the lighting while the mouse lies still; nil keeps the
	// setting as read, so Dimmed follows a changed lighting in use.
	Still *g703.Still
	// Idle is the two idle times; nil keeps them as read.
	Idle *g703.Idle
}

// Outcome is what a save did.
type Outcome struct {
	Written       bool    // false when the edit changes nothing
	DefaultsSaved bool    // the mouse defaults were saved by this call
	Reading       Reading // the mouse after the work; not Found when it was not read
}

// errDiffers is a read back that is not what was written.
var errDiffers = errors.New("the read back differs")

// writeChecked writes data whole into sector and reads it back.
func writeChecked(d *hidpp.Device, sector uint16, data []byte) (err error) {
	start := time.Now()
	defer func() {
		if !appdata.Detailed() {
			return
		}
		ms := time.Since(start).Milliseconds()
		switch {
		case err == nil:
			appdata.Detailf("mouse: wrote sector %04x in %dms, and the read back is the same", sector, ms)
		case errors.Is(err, errDiffers):
			appdata.Detailf("mouse: wrote sector %04x in %dms, but the read back differs", sector, ms)
		default:
			appdata.Detailf("mouse: writing sector %04x failed after %dms", sector, ms)
		}
	}()
	if err := d.WriteSector(sector, data); err != nil {
		return err
	}
	back, err := d.ReadSector(sector, len(data))
	if err != nil {
		return err
	}
	if !bytes.Equal(back, data) {
		return errDiffers
	}
	return nil
}

// Save writes the edit into the mouse. Every refusal comes before the
// first write request: the mouse not found, G HUB in charge, a sector that
// is not what the edit started from, a bad check value, Left or Right
// click changed, a value the mouse does not offer, lighting the mouse
// cannot hold, an idle time that was never tried, the mouse defaults that
// could not be saved. The first save of a folder saves the mouse defaults
// before it writes. The sector is read back; when it differs, what it held
// before is written back once and the error wraps ErrReadBack.
func (o *Owner) Save(e Edit) (Outcome, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	out, err := o.save(e)
	if err != nil {
		o.logf("mouse: save: %v", err)
	}
	return out, err
}

func (o *Owner) save(e Edit) (Outcome, error) {
	if err := g703.Check(e.Base); errors.Is(err, g703.ErrSize) {
		return Outcome{}, fmt.Errorf("mouse: what the edit started from: %w", err)
	}
	ghub := o.ghubRunning()
	if ghub {
		return Outcome{}, ErrGHub
	}
	c, err := o.open()
	if err != nil {
		return Outcome{}, err
	}
	defer c.d.Close()
	d := c.d
	refuse := func(err error) (Outcome, error) {
		return Outcome{Reading: o.fresh(c, ghub)}, err
	}

	mode, err := d.OnboardMode()
	if err != nil {
		return Outcome{}, notFound(err)
	}
	if mode != hidpp.ModeOnboard {
		return refuse(ErrGHub)
	}
	directory, entries, err := readDirectory(d)
	if err != nil {
		return Outcome{}, notFound(err)
	}
	if !enabled(entries, e.Sector) {
		return refuse(fmt.Errorf("%w: sector %04x is not an enabled profile", ErrChanged, e.Sector))
	}
	held, err := d.ReadSector(e.Sector, g703.SectorSize)
	if err != nil {
		return Outcome{}, notFound(err)
	}
	if !bytes.Equal(held, e.Base) {
		return refuse(ErrChanged)
	}
	p, err := g703.Parse(e.Base)
	if err != nil {
		return refuse(fmt.Errorf("%w: %v", ErrUnreadable, err))
	}

	for i, b := range e.Buttons {
		if err := p.SetButton(i, b); err != nil {
			return refuse(err)
		}
	}
	if e.Lighting != nil || e.Still != nil {
		zones := [g703.LEDZones]g703.LED{p.Zone(g703.ZoneLogo), p.Zone(g703.ZoneWheel)}
		if e.Lighting != nil {
			zones = *e.Lighting
		}
		still := p.Still()
		if e.Still != nil {
			still = *e.Still
		}
		if err := p.SetLighting(zones[g703.ZoneLogo], zones[g703.ZoneWheel], still); err != nil {
			return refuse(err)
		}
	}
	if e.Idle != nil {
		if err := p.SetIdle(*e.Idle); err != nil {
			return refuse(err)
		}
	}
	// A changed DPI step or report rate must be one the mouse offers, read
	// from the mouse here: what the page sent is not trusted.
	if e.DPI != p.DPI() {
		choices, err := dpiChoices(d)
		if gone(err) {
			return Outcome{}, notFound(err)
		}
		if !choices.Known() {
			return refuse(fmt.Errorf("%w: the DPI values the mouse offers cannot be read: %v", ErrNotOffered, err))
		}
		for _, v := range e.DPI {
			if v != 0 && !choices.Has(v) {
				return refuse(fmt.Errorf("%w: %d DPI", ErrNotOffered, v))
			}
		}
		if err := p.SetPointer(e.DPI, e.DefaultStep); err != nil {
			return refuse(fmt.Errorf("%w: %v", ErrNotOffered, err))
		}
	} else if err := p.SetDefaultStep(e.DefaultStep); err != nil {
		return refuse(fmt.Errorf("%w: %v", ErrNotOffered, err))
	}
	if e.RateMillis != p.RateMillis() {
		offered, err := rates(d)
		if gone(err) {
			return Outcome{}, notFound(err)
		}
		if offered == nil {
			return refuse(fmt.Errorf("%w: the report rates the mouse offers cannot be read: %v", ErrNotOffered, err))
		}
		if !slices.Contains(offered, e.RateMillis) {
			return refuse(fmt.Errorf("%w: a report interval of %d ms", ErrNotOffered, e.RateMillis))
		}
		if err := p.SetRateMillis(e.RateMillis); err != nil {
			return refuse(fmt.Errorf("%w: %v", ErrNotOffered, err))
		}
	}
	next := p.Bytes()
	if bytes.Equal(next, e.Base) {
		return Outcome{Reading: o.fresh(c, ghub)}, nil
	}

	saved := false
	have, err := haveDefaults(o.Dir)
	if err == nil && !have {
		err = o.saveDefaults(d, directory, entries, e.Sector, e.Base, SourceMouse, o.now())
		saved = err == nil
	}
	if err != nil {
		out := Outcome{Reading: o.fresh(c, ghub)}
		return out, fmt.Errorf("mouse: the default settings could not be saved, nothing was written: %w", missing(err, out.Reading.Found))
	}

	werr := writeChecked(d, e.Sector, next)
	if werr == nil {
		start := time.Now()
		err := d.SetCurrentProfile(e.Sector)
		if err == nil {
			appdata.Detailf("mouse: selected sector %04x as the profile in %dms, acknowledged", e.Sector, time.Since(start).Milliseconds())
		} else {
			appdata.Detailf("mouse: selecting sector %04x as the profile failed after %dms", e.Sector, time.Since(start).Milliseconds())
		}
		if err != nil {
			return Outcome{Written: true, DefaultsSaved: saved, Reading: o.fresh(c, ghub)},
				fmt.Errorf("%w: sector %04x was written and read back, but the mouse did not load it: %w", ErrNotLoaded, e.Sector, err)
		}
		o.logf("mouse: sector %04x written and read back", e.Sector)
		// After every write and select, also of a save that leaves the
		// lighting as it was: they put entries 0 and 1 on each other's
		// lamps. The mode was read as onboard above.
		o.reload(d)
		return Outcome{Written: true, DefaultsSaved: saved, Reading: o.fresh(c, ghub)}, nil
	}

	// What the mouse held before is written back, once. Once it is back
	// and selected, the mouse loads its profile again too.
	rerr := writeChecked(d, e.Sector, e.Base)
	serr := d.SetCurrentProfile(e.Sector)
	if rerr == nil && serr == nil {
		o.reload(d)
	}
	out := Outcome{DefaultsSaved: saved, Reading: o.fresh(c, ghub)}
	if rerr != nil {
		// When the receiver was pulled out, or the mouse stopped answering
		// and is not found again, it is not connected.
		return out, fmt.Errorf("%w (%v), and writing back what it held before failed too: %w", ErrReadBack, werr, missing(rerr, out.Reading.Found))
	}
	o.logf("mouse: sector %04x: the read back differs; what it held before was written back", e.Sector)
	if serr != nil {
		return out, fmt.Errorf("%w (%v); what it held before was written back, but the mouse did not load it: %v", ErrReadBack, werr, serr)
	}
	return out, fmt.Errorf("%w (%v); what it held before was written back", ErrReadBack, werr)
}

// saveDefaults saves the directory and every enabled profile sector as
// the mouse defaults: sector as given, the others read from the mouse.
func (o *Owner) saveDefaults(d *hidpp.Device, directory []byte, entries []g703.Entry, sector uint16, data []byte, source string, taken time.Time) error {
	s := Snapshot{Directory: directory, Sectors: map[uint16][]byte{sector: bytes.Clone(data)}}
	for _, en := range entries {
		if _, ok := s.Sectors[en.Sector]; ok || !enabled(entries, en.Sector) {
			continue
		}
		b, err := d.ReadSector(en.Sector, g703.SectorSize)
		if err != nil {
			// Whether the mouse is gone is told by reading it again
			// (missing).
			return err
		}
		s.Sectors[en.Sector] = b
	}
	if err := SaveDefaults(o.Dir, s, Info{Taken: taken, Version: o.version(), Source: source}); err != nil {
		return err
	}
	o.logf("mouse: mouse defaults saved (%d sectors)", len(s.Sectors))
	return nil
}
