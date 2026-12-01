// SPDX-License-Identifier: GPL-2.0-or-later

package mouse

import (
	"bytes"
	"fmt"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/g703"
)

// The bytes of a profile sector a file kept from before a write may differ
// in from what the mouse holds now: the button bindings and the check
// value.
const (
	bindingsFrom = 32
	bindingsTo   = 96 // sixteen bindings of four bytes
	crcFrom      = g703.SectorSize - 2
)

// ImportDefaults makes sector, a file kept from before a write, the mouse
// defaults of the folder. It only reads the mouse. number 0 is the profile
// sector Read would show; it must be an enabled profile, and the file may
// differ from what the mouse holds there only in the button bindings and
// the check value. The other enabled sectors and the directory are saved
// as read. It returns the sector the file was saved as.
func (o *Owner) ImportDefaults(sector []byte, number uint16, taken time.Time) (uint16, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	have, err := haveDefaults(o.Dir)
	if err != nil {
		return 0, fmt.Errorf("mouse: %s: %w", infoFile, err)
	}
	if have {
		return 0, fmt.Errorf("mouse: %s holds mouse defaults already; they are not replaced", DefaultsDir(o.Dir))
	}
	if err := g703.Check(sector); err != nil {
		return 0, fmt.Errorf("mouse: the sector file: %w", err)
	}
	c, err := o.open()
	if err != nil {
		return 0, err
	}
	defer c.d.Close()
	d := c.d

	current, err := d.CurrentProfile()
	if err != nil {
		return 0, notFound(err)
	}
	directory, entries, err := readDirectory(d)
	if err != nil {
		return 0, notFound(err)
	}
	if entries == nil {
		return 0, fmt.Errorf("mouse: the mouse's list of profiles cannot be read")
	}
	if number == 0 {
		number = shown(entries, current)
		if number == 0 {
			return 0, fmt.Errorf("mouse: the mouse has no enabled profile")
		}
	}
	if !enabled(entries, number) {
		return 0, fmt.Errorf("mouse: sector %04x is not an enabled profile of the mouse", number)
	}
	held, err := d.ReadSector(number, g703.SectorSize)
	if err != nil {
		return 0, notFound(err)
	}
	for i := range sector {
		if sector[i] != held[i] && (i < bindingsFrom || i >= bindingsTo) && i < crcFrom {
			return 0, fmt.Errorf("mouse: the file differs from the mouse's sector %04x at offset %d, outside the button bindings", number, i)
		}
	}
	if err := o.saveDefaults(d, directory, entries, number, bytes.Clone(sector), SourceFile, taken); err != nil {
		return 0, err
	}
	return number, nil
}
