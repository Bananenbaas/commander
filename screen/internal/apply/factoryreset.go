// SPDX-License-Identifier: GPL-2.0-or-later

package apply

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/defaults"
	"github.com/Bananenbaas/commander/screen/internal/ledger"
)

// resetWait is how long the keyboard is left alone after the factory reset.
// In the captures of it the keyboard took the next command normally 2.7 s
// after the reset; nothing sooner was measured.
const resetWait = 3 * time.Second

// FactoryReset sends the keyboard's own reset, which puts the whole keyboard
// back as it left the factory, and empties the ledger. It is carried out
// only on the player's explicit request, never as a step of other work:
// WriteDefaults is the way back that erases nothing but what Commander
// wrote. What the reset erases beyond the names and the tables read
// afterwards is not known, and it cannot be undone.
//
// The steps: the names table is read, which shows that the keyboard answers
// and puts a read before the command; the reset is sent; the keyboard is
// left alone for 3 s; the names table is read again. The names it holds then
// go into a note of the report. Then every position is released and every
// slot's content forgotten, as no picture is on the keyboard any more, and
// the ledger is saved with save, which may be nil.
//
// Began is set once the reset is on its way, also when that write failed:
// from then on the keyboard may have been reset. When the keyboard does not
// answer the read that follows, the error says so and the ledger is left as
// it was: what the keyboard holds is then not known. Nothing is retried. A
// cancelled ctx stops it only before the first read; it then returns
// ErrStopped.
func FactoryReset(ctx context.Context, kb Keyboard, l *ledger.Ledger, save func() error) (Report, error) {
	return factoryReset(ctx, kb, l, save, time.Sleep)
}

// factoryReset is FactoryReset with the wait after the reset given, so that
// tests need not sleep.
func factoryReset(ctx context.Context, kb Keyboard, l *ledger.Ledger, save func() error, wait func(time.Duration)) (Report, error) {
	rep := Report{On: NoProfile}
	if err := stopped(ctx); err != nil {
		return rep, err
	}
	if _, err := kb.ReadNamesTable(); err != nil {
		return rep, fmt.Errorf("profile names: %w", err)
	}
	rep.Began = true
	if err := kb.FactoryReset(); err != nil {
		return rep, err
	}
	wait(resetWait)
	t, err := kb.ReadNamesTable()
	if err != nil {
		return rep, fmt.Errorf("the keyboard did not answer after the reset: %w", err)
	}
	names := make([]string, defaults.Profiles)
	for p := range names {
		names[p] = t.Name(p)
	}
	rep.Notes = append(rep.Notes, "names after the reset: "+strings.Join(names, ", "))
	l.ReleaseAll()
	l.Forget()
	return rep, saveLedger(save)
}
