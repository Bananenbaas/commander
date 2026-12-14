// SPDX-License-Identifier: GPL-2.0-or-later

package mouse_test

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/g703"
	"github.com/Bananenbaas/commander/screen/internal/hidpp"
	"github.com/Bananenbaas/commander/screen/internal/mouse"
	"github.com/Bananenbaas/commander/screen/internal/mouse/mousetest"
)

// pulled is a connection to the fake mouse whose receiver is pulled out at
// the first report pull says yes to: that write and every one after it
// fails with device.ErrDisconnected, as the device package reports it.
type pulled struct {
	*hidpp.Fake
	pull func(req []byte) bool

	mu   sync.Mutex
	gone bool
}

func (p *pulled) Write(req []byte) error {
	p.mu.Lock()
	if !p.gone && p.pull(req) {
		p.gone = true
	}
	gone := p.gone
	p.mu.Unlock()
	if gone {
		return fmt.Errorf("%w: write report: %w", device.ErrDisconnected, os.ErrClosed)
	}
	return p.Fake.Write(req)
}

// pullWhen makes o open fm on connections that are pulled out at the first
// report pull says yes to.
func pullWhen(o *mouse.Owner, fm *hidpp.FakeMouse, pull func(req []byte) bool) {
	o.Open = func() (*hidpp.Device, error) {
		return hidpp.New(&pulled{Fake: fm.Transport(), pull: pull}, hidpp.MouseIndex), nil
	}
}

// readOf reports whether req reads the sector of the onboard profiles at
// index onboard.
func readOf(req []byte, onboard byte, sector uint16) bool {
	return req[2] == onboard && req[3]>>4 == fnRead && uint16(req[4])<<8|uint16(req[5]) == sector
}

// twoProfiles gives fm a second enabled profile, sector 0002, which a first
// save reads for the default settings.
func twoProfiles(fm *hidpp.FakeMouse) {
	fm.Sectors[0] = withSector(fm.Sectors[0], 4, 0x00, 0x02, 0x01, 0x00, 0xff, 0xff, 0xff, 0xff)
	fm.Sectors[2] = bytes.Clone(fm.Sectors[1])
}

// TestReadWhenTheReceiverIsPulled: a receiver pulled out while the mouse is
// read is a mouse that is not connected, not an error.
func TestReadWhenTheReceiverIsPulled(t *testing.T) {
	fm := measured(t)
	o := mousetest.Owner(t, fm)
	onboard := onboardIndex(fm)
	pullWhen(o, fm, func(req []byte) bool { return readOf(req, onboard, 1) })
	r, err := o.Read()
	if err != nil || r.Found {
		t.Fatalf("found %v, %v; want not found and no error", r.Found, err)
	}
	allClosed(t, fm)
}

// TestSaveWhenTheMouseGoesWhileTheDefaultsAreRead: the first save reads
// every enabled profile for the default settings. A mouse that stops
// answering then, or whose receiver is pulled out, is not connected; nothing
// is written and no default settings are saved.
func TestSaveWhenTheMouseGoesWhileTheDefaultsAreRead(t *testing.T) {
	for name, set := range map[string]func(o *mouse.Owner, fm *hidpp.FakeMouse, onboard byte){
		"no answer": func(o *mouse.Owner, fm *hidpp.FakeMouse, onboard byte) {
			openWith(o, fm, func(req []byte) {
				if readOf(req, onboard, 2) {
					fm.Silent = true
				}
			})
		},
		"receiver pulled": func(o *mouse.Owner, fm *hidpp.FakeMouse, onboard byte) {
			pullWhen(o, fm, func(req []byte) bool { return readOf(req, onboard, 2) })
		},
	} {
		t.Run(name, func(t *testing.T) {
			fm := measured(t)
			twoProfiles(fm)
			o := mousetest.Owner(t, fm)
			e := readEdit(t, o)
			e.Buttons[g703.ButtonBack] = scrollLock
			set(o, fm, onboardIndex(fm))
			_, err := o.Save(e)
			if !errors.Is(err, mouse.ErrNotFound) {
				t.Fatalf("error %v, want ErrNotFound", err)
			}
			if w := fm.Writes(); len(w) != 0 {
				t.Fatalf("%d write requests", len(w))
			}
			if _, err := os.Stat(filepath.Join(mouse.DefaultsDir(o.Dir), "defaults.toml")); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("default settings saved: %v", err)
			}
			allClosed(t, fm)
		})
	}
}

// TestSaveWhenADefaultsReadGoesUnanswered: a read of the default settings
// without an answer, after which the mouse answers again, is not a mouse
// that is gone: the save fails as it always did, with the mouse read again,
// and nothing is written.
func TestSaveWhenADefaultsReadGoesUnanswered(t *testing.T) {
	fm := measured(t)
	twoProfiles(fm)
	o := mousetest.Owner(t, fm)
	e := readEdit(t, o)
	e.Buttons[g703.ButtonBack] = scrollLock
	onboard := onboardIndex(fm)
	// Only the reads of sector 0002 go unanswered; reading the mouse again
	// does not read it.
	openWith(o, fm, func(req []byte) { fm.Silent = readOf(req, onboard, 2) })
	out, err := o.Save(e)
	if errors.Is(err, mouse.ErrNotFound) || !errors.Is(err, hidpp.ErrTimeout) {
		t.Fatalf("error %v, want the timeout and not ErrNotFound", err)
	}
	if !out.Reading.Found {
		t.Fatal("the mouse was not read again")
	}
	if w := fm.Writes(); len(w) != 0 {
		t.Fatalf("%d write requests", len(w))
	}
	if _, err := os.Stat(filepath.Join(mouse.DefaultsDir(o.Dir), "defaults.toml")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("default settings saved: %v", err)
	}
	allClosed(t, fm)
}

// TestRestoreWhenASectorReadGoesUnanswered: a read during a restore without
// an answer is a mouse that is not connected only when the mouse does not
// answer again after it; a receiver pulled out always is.
func TestRestoreWhenASectorReadGoesUnanswered(t *testing.T) {
	for _, c := range []struct {
		name     string
		set      func(o *mouse.Owner, fm *hidpp.FakeMouse, onboard byte)
		notFound bool
	}{
		{"it answers again", func(o *mouse.Owner, fm *hidpp.FakeMouse, onboard byte) {
			first := true
			openWith(o, fm, func(req []byte) {
				fm.Silent = first && readOf(req, onboard, 1)
				if fm.Silent {
					first = false
				}
			})
		}, false},
		{"it stays silent", func(o *mouse.Owner, fm *hidpp.FakeMouse, onboard byte) {
			openWith(o, fm, func(req []byte) {
				if readOf(req, onboard, 1) {
					fm.Silent = true
				}
			})
		}, true},
		{"receiver pulled", func(o *mouse.Owner, fm *hidpp.FakeMouse, onboard byte) {
			pullWhen(o, fm, func(req []byte) bool { return readOf(req, onboard, 1) })
		}, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			fm := measured(t)
			o := mousetest.Owner(t, fm)
			e := readEdit(t, o)
			e.Buttons[g703.ButtonBack] = scrollLock
			if _, err := o.Save(e); err != nil {
				t.Fatal(err)
			}
			c.set(o, fm, onboardIndex(fm))
			res, err := o.RestoreDefaults()
			if err == nil || errors.Is(err, mouse.ErrNotFound) != c.notFound {
				t.Fatalf("error %v, want ErrNotFound %v", err, c.notFound)
			}
			if res.Reading.Found == c.notFound {
				t.Fatalf("found %v after the restore", res.Reading.Found)
			}
			if len(res.Written) != 0 || sum(fm.Sectors[1]) != hashScrollOnBack {
				t.Fatalf("written %v; the sector is not the one saved", res.Written)
			}
			allClosed(t, fm)
		})
	}
}

// TestSaveWhenTheReceiverIsPulledDuringTheWrite: a receiver pulled out
// while the sector is written, so that what it held before cannot be
// written back either, is a mouse that is not connected.
func TestSaveWhenTheReceiverIsPulledDuringTheWrite(t *testing.T) {
	fm := measured(t)
	o := mousetest.Owner(t, fm)
	e := readEdit(t, o)
	e.Buttons[g703.ButtonBack] = scrollLock
	onboard := onboardIndex(fm)
	data := 0
	pullWhen(o, fm, func(req []byte) bool {
		if req[2] == onboard && req[3]>>4 == fnData {
			data++
		}
		return data == 5
	})
	_, err := o.Save(e)
	if !errors.Is(err, mouse.ErrNotFound) || !errors.Is(err, mouse.ErrReadBack) {
		t.Fatalf("error %v, want ErrNotFound and ErrReadBack", err)
	}
	allClosed(t, fm)
}
