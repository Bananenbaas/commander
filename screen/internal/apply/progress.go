// SPDX-License-Identifier: GPL-2.0-or-later

package apply

import (
	"context"

	"github.com/Bananenbaas/commander/screen/internal/ledger"
	"github.com/Bananenbaas/commander/screen/internal/proto"
)

const (
	StagePictures  = "pictures"
	StageButtons   = "buttons"
	StageStored    = "stored"
	StageDefaults  = "defaults"
	StageFinishing = "finishing"
)

type Progress struct {
	Stage       string
	Done, Total int
}

type progressKey struct{}

func WithProgress(ctx context.Context, report func(Progress)) context.Context {
	if report == nil {
		return ctx
	}
	return context.WithValue(ctx, progressKey{}, report)
}

func ReportProgress(ctx context.Context, p Progress) {
	report, ok := ctx.Value(progressKey{}).(func(Progress))
	if !ok {
		return
	}
	defer func() { _ = recover() }()
	report(p)
}

type tally struct {
	ctx              context.Context
	pictures, sent   int
	profiles, writes int
}

func (t *tally) picture() {
	ReportProgress(t.ctx, Progress{Stage: StagePictures, Done: t.sent, Total: t.pictures})
}

func (t *tally) tables() {
	ReportProgress(t.ctx, Progress{Stage: StageButtons, Done: t.writes, Total: t.profiles})
}

func newTally(ctx context.Context, l *ledger.Ledger, profiles []byte, jobs map[byte][]job, read map[byte]tables) *tally {
	t := &tally{ctx: ctx}
	if _, ok := ctx.Value(progressKey{}).(func(Progress)); !ok {
		return t
	}
	c := l.Clone()
	uploaded := map[byte]bool{}
	for _, p := range profiles {
		redraw := false
		for _, j := range jobs[p] {
			slot, up, err := c.Assign(j.o, j.hash)
			if err != nil {
				return t
			}
			if up {
				uploaded[slot] = true
				t.pictures++
			}
			i29, i25, err := indexes(j.o)
			if err != nil {
				return t
			}
			if read[p].t29.Entry(i29) != proto.AppEntry(slot, j.b.Label) || read[p].t25.Type(i25) != proto.AppType || uploaded[slot] {
				redraw = true
			}
		}
		if redraw {
			t.profiles++
		}
	}
	return t
}
