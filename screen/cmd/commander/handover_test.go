// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/control"
	"github.com/Bananenbaas/commander/screen/internal/module"
)

type handoverParts struct {
	f       *restartFake
	stopped bool
	giveErr error
	takeErr error
}

func (p *handoverParts) Pause(wait time.Duration) bool {
	p.f.event("devices stop")
	return p.stopped && wait == module.StopWait
}

func (p *handoverParts) Resume()               { p.f.event("devices start") }
func (p *handoverParts) GiveBackLocks() error  { p.f.event("locks back"); return p.giveErr }
func (p *handoverParts) TakeLocksAgain() error { p.f.event("locks again"); return p.takeErr }
func (p *handoverParts) Close()                { p.f.event("plugins stop") }
func (p *handoverParts) Reopen()               { p.f.event("plugins start") }

func (p *handoverParts) change() error {
	h := handoverOf(p, p, p, p.f.handover().mark, p.f.logf)
	return p.f.updater().restartIn(`D:\new`, p.f.prepare, h)
}

func (p *handoverParts) want(t *testing.T, want ...string) {
	t.Helper()
	if got := p.f.seen(); !slices.Equal(got, want) {
		t.Errorf("events %q, want %q", got, want)
	}
}

func TestADeviceThatDoesNotStopEndsTheFolderChange(t *testing.T) {
	p := &handoverParts{f: &restartFake{}}
	err := p.change()
	if !errors.Is(err, control.ErrNotStopped) || control.FolderReason(err) != control.ReasonNotStopped {
		t.Errorf("the change gave %v, reason %q", err, control.FolderReason(err))
	}
	p.want(t, "prepare", "mark", "devices stop", "undo", "devices start", "unmark")
}

func TestTheFolderChangeGoesOnOnceEverythingStopped(t *testing.T) {
	p := &handoverParts{f: &restartFake{}, stopped: true}
	if err := p.change(); err != nil {
		t.Error(err)
	}
	p.want(t, "prepare", "mark", "devices stop", "plugins stop", "locks back",
		"launch D:\\new "+restartedFlag, "wait", "close", "unmark", "stop")
}

func TestLocksThatStayPutEverythingBack(t *testing.T) {
	p := &handoverParts{f: &restartFake{}, stopped: true, giveErr: errors.New("a lock stays held")}
	if err := p.change(); control.FolderReason(err) != control.ReasonRestart {
		t.Errorf("the change gave %v", err)
	}
	p.want(t, "prepare", "mark", "devices stop", "plugins stop", "locks back",
		"undo", "locks again", "devices start", "plugins start", "unmark")
}

func TestNothingStartsWithoutTheLocks(t *testing.T) {
	p := &handoverParts{f: &restartFake{launchErr: errors.New("no")}, stopped: true, takeErr: errors.New("another Commander has them")}
	if err := p.change(); control.FolderReason(err) != control.ReasonUnexpected {
		t.Errorf("the change gave %v", err)
	}
	p.want(t, "prepare", "mark", "devices stop", "plugins stop", "locks back",
		"launch D:\\new "+restartedFlag, "undo", "locks again", "unmark")
	p.f.launchErr, p.takeErr, p.f.events = nil, nil, nil
	p.f.readyErr = errors.New("not ready")
	_ = p.change()
	if got := p.f.seen(); !slices.Contains(got, "devices start") || !slices.Contains(got, "plugins start") {
		t.Errorf("a second try that got the locks started nothing: %q", got)
	}
}

func TestTheLocksStayWithADeviceThatDidNotStop(t *testing.T) {
	for _, stopped := range []bool{true, false} {
		freed, line := false, ""
		freeAfterStop(stopped, func() error { freed = true; return nil }, func(format string, _ ...any) { line = format })
		if freed != stopped || stopped != (line == "") {
			t.Errorf("stopped %v: freed %v, logged %q", stopped, freed, line)
		}
	}
	line := ""
	freeAfterStop(true, func() error { return errors.New("the handle is invalid") }, func(format string, _ ...any) { line = format })
	if !strings.Contains(line, "locks") {
		t.Errorf("a lock that could not be given back: logged %q", line)
	}
}
