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

const resetWait = 3 * time.Second

func FactoryReset(ctx context.Context, kb Keyboard, l *ledger.Ledger, save func() error) (Report, error) {
	return factoryReset(ctx, kb, l, save, time.Sleep)
}

func factoryReset(ctx context.Context, kb Keyboard, l *ledger.Ledger, save func() error, wait func(time.Duration)) (Report, error) {
	rep := Report{On: NoProfile, Chosen: NoProfile}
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
		return rep, fmt.Errorf("reading the names after the reset: %w", err)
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
