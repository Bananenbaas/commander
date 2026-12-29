// SPDX-License-Identifier: GPL-2.0-or-later

package everest

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/layout"
)

const (
	settingsWait = 1500 * time.Millisecond
	dockEvery    = time.Second
	clockEvery   = time.Hour
	clockSlack   = 2 * time.Second
)

var errDock = errors.New("the media dock's settings")

type PC interface {
	Percent(kind byte) (int, bool)
	Volume() (int, bool)
	Close()
}

type dockState struct {
	dock                    *layout.EverestDock
	state                   []byte
	dockDue, dockTried      bool
	clockDue, asked         bool
	clockAt, local, localAt time.Time
	volume                  int
}

func (l *loop) loadDock() {
	dock, err := layout.LoadEverestDock(l.d.Dir)
	if err != nil {
		l.d.Logf("Everest Max: %v", err)
	}
	l.dock = dock
}

func (l *loop) seen(answer []byte) {
	l.status.Dock, l.status.Numpad = sideName(answer[4]), sideName(answer[20])
	if !attached(answer) {
		l.dockTried = false
	} else {
		if !attached(l.state) || l.state[4] != answer[4] {
			l.dockDue, l.clockDue = true, true
		}
		l.status.DockNow, l.status.DockRead = dockOf(answer), true
	}
	l.state = answer
}

func (l *loop) stateEvery() time.Duration {
	if l.dock != nil && attached(l.state) {
		return dockEvery
	}
	return checkEvery
}

func (l *loop) inSync() bool {
	return l.partsAt.IsZero() && l.dock != nil && attached(l.state) && dockMatches(l.state, *l.dock) && !l.clockDue
}

func (l *loop) syncDock(ctx context.Context) error {
	if l.dock == nil {
		l.dockDue = false
	}
	if l.dock == nil || !attached(l.state) || !l.partsAt.IsZero() {
		return nil
	}
	if l.dockDue && !l.dockTried && !dockMatches(l.state, *l.dock) {
		if err := l.writeDock(ctx); err != nil {
			return err
		}
	}
	if !l.partsAt.IsZero() {
		return nil
	}
	l.dockDue = false
	reports := l.values()
	clock := l.clock()
	if clock != nil {
		reports = append(reports, clock)
	}
	if len(reports) == 0 {
		return nil
	}
	if !l.free() {
		return errHeld
	}
	for _, r := range reports {
		if err := l.port.write(r); err != nil {
			return err
		}
	}
	if clock != nil {
		l.clockDue, l.clockAt = false, time.Now().Add(clockEvery)
	}
	return nil
}

func (l *loop) writeDock(ctx context.Context) error {
	if !l.free() {
		return errHeld
	}
	if err := l.ask(ctx, stateCommand()); err != nil {
		return err
	}
	if !l.partsAt.IsZero() || !attached(l.state) || dockMatches(l.state, *l.dock) {
		return nil
	}
	if !l.free() {
		return errHeld
	}
	l.dockTried = true
	if err := l.ask(ctx, dockCommand(l.state, *l.dock)); err != nil {
		return fmt.Errorf("%w: %w", errDock, err)
	}
	if !l.free() {
		return errHeld
	}
	if err := l.ask(ctx, stateCommand()); err != nil {
		return fmt.Errorf("%w: %w", errDock, err)
	}
	if l.partsAt.IsZero() && !dockMatches(l.state, *l.dock) {
		l.d.Logf("Everest Max: the media dock answered, but kept its own settings")
	}
	return nil
}

func (l *loop) clock() []byte {
	now := l.d.Local()
	if !l.local.IsZero() && (now.Sub(l.local)-time.Since(l.localAt)).Abs() > clockSlack {
		l.clockDue = true
	}
	l.local, l.localAt = now, time.Now()
	if !l.clockDue && time.Now().Before(l.clockAt) {
		return nil
	}
	l.clockDue = true
	return clockCommand(now, l.dock.Clock)
}

func (l *loop) values() (reports [][]byte) {
	if !l.asked {
		return nil
	}
	kinds, volume := dockShows(l.state)
	for _, kind := range kinds {
		if v, ok := l.d.PC.Percent(kind); ok {
			reports = append(reports, valueCommand(kind, v))
		}
	}
	if !volume {
		l.volume = -1
	} else if v, ok := l.d.PC.Volume(); ok && v != l.volume {
		l.volume = v
		reports = append(reports, volumeCommand(v))
	}
	return reports
}
