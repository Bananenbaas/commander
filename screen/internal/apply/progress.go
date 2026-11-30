// SPDX-License-Identifier: GPL-2.0-or-later

package apply

import (
	"context"

	"github.com/Bananenbaas/commander/screen/internal/ledger"
	"github.com/Bananenbaas/commander/screen/internal/proto"
)

// The stages of the work on the keyboard that are reported.
const (
	// StagePictures: pictures are sent. Done counts the uploads finished and
	// Total the uploads of this run; pictures already in their slots are not
	// among them.
	StagePictures = "pictures"
	// StageButtons: the button tables of a profile are written. Done counts
	// the profiles written and Total the profiles this run writes.
	StageButtons = "buttons"
	// StageStored: the stored lighting and the profile names are read and,
	// where they differ, written. It has no count.
	StageStored = "stored"
	// StageDefaults: the defaults of a profile are written back. Done counts
	// the profiles done and Total is the number of profiles, also those that
	// hold their defaults already.
	StageDefaults = "defaults"
	// StageFinishing: the keyboard work is over but for the last switch. It
	// has no count.
	StageFinishing = "finishing"
)

// Progress is one report of how far the work on the keyboard is. The zero
// value means that there is nothing to report. Total is 0 for a stage
// without a count.
type Progress struct {
	Stage       string
	Done, Total int
}

type progressKey struct{}

// WithProgress returns a context that carries report: ApplyOn, WriteDefaults
// and what calls them tell it how far they are. report is called from the
// goroutine that does the work, between two keyboard calls, so it must
// return at once; nothing it does changes the work. A nil report is none.
func WithProgress(ctx context.Context, report func(Progress)) context.Context {
	if report == nil {
		return ctx
	}
	return context.WithValue(ctx, progressKey{}, report)
}

// ReportProgress hands p to the reporter ctx carries; without one it does
// nothing. A reporter that panics is cut short here: a report never stops
// work on the keyboard.
func ReportProgress(ctx context.Context, p Progress) {
	report, ok := ctx.Value(progressKey{}).(func(Progress))
	if !ok {
		return
	}
	defer func() { _ = recover() }()
	report(p)
}

// tally counts the uploads and the profile writes of one Apply for its
// progress reports. It only counts and reports: it makes no keyboard call.
type tally struct {
	ctx              context.Context
	pictures, sent   int // uploads this Apply makes, and those finished
	profiles, writes int // profiles whose tables it writes, and those written
}

// picture reports that the next upload begins.
func (t *tally) picture() {
	ReportProgress(t.ctx, Progress{Stage: StagePictures, Done: t.sent, Total: t.pictures})
}

// tables reports that the tables of the next profile are written.
func (t *tally) tables() {
	ReportProgress(t.ctx, Progress{Stage: StageButtons, Done: t.writes, Total: t.profiles})
}

// newTally counts what the second pass of an Apply will do, once the first
// pass has ended: it assigns the slots on a copy of the ledger, in the order
// send does, so the ledger itself is as it was. Without a reporter in ctx
// nothing is counted. A job that cannot be assigned ends the count: Apply
// stops there too.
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
			// The conditions of write for a position that is to be redrawn.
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
