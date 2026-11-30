// SPDX-License-Identifier: GPL-2.0-or-later

package apply

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/defaults"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/ledger"
)

// reports collects the progress reports of one run, each as "stage done/total".
type reports []string

func (r *reports) ctx() context.Context {
	return WithProgress(context.Background(), func(p Progress) {
		*r = append(*r, fmt.Sprintf("%s %d/%d", p.Stage, p.Done, p.Total))
	})
}

func (r reports) check(t *testing.T, want ...string) {
	t.Helper()
	if got := strings.Join(r, ", "); got != strings.Join(want, ", ") {
		t.Fatalf("reports:\n got %s\nwant %s", got, strings.Join(want, ", "))
	}
}

// named gives profile p a name, so that the apply has names to write.
func named(p layout.Profile, name string) layout.Profile {
	p.Name = name
	return p
}

func TestApplyReportsProgress(t *testing.T) {
	f := newFake(t)
	l := &ledger.Ledger{}
	cfg := cfgOf(
		named(prof(1, "sc.toml", "", btn(4, "Two"), btn(3, "One")), "SC"),
		prof(0, "desktop.toml", "", btn(0, "Zero")),
	)
	var r reports
	if _, err := ApplyOn(r.ctx(), f, cfg, l, false, nothingRuns, nil, NoProfile); err != nil {
		t.Fatal(err)
	}
	// A report comes before each upload and before the tables of each
	// profile, in the order the keyboard is written to.
	r.check(t,
		"pictures 0/3", "buttons 0/2",
		"pictures 1/3", "pictures 2/3", "buttons 1/2",
		"stored 0/0", "finishing 0/0")
}

// The reports sit between the keyboard calls and change none of them.
func TestApplyReportsBetweenTheKeyboardCalls(t *testing.T) {
	plain := newFake(t)
	cfg := cfgOf(
		prof(1, "sc.toml", "", btn(4, "Two"), btn(3, "One")),
		prof(0, "desktop.toml", "", btn(0, "Zero")),
	)
	mustApply(t, plain, cfg, &ledger.Ledger{}, false)

	f := newFake(t)
	ctx := WithProgress(context.Background(), func(p Progress) {
		f.calls = append(f.calls, fmt.Sprintf("[%s %d/%d]", p.Stage, p.Done, p.Total))
	})
	if _, err := ApplyOn(ctx, f, cfg, &ledger.Ledger{}, false, nothingRuns, nil, NoProfile); err != nil {
		t.Fatal(err)
	}
	checkCalls(t, f, 0, "notify, "+
		"read29 0, read25 0, read29 1, read25 1, "+
		"fresh 0, [pictures 0/3], upload 1, [buttons 0/2], write29 0, write25 0, redraw 0, "+
		"switch 1, [pictures 1/3], upload 2, [pictures 2/3], upload 3, [buttons 1/2], write29 1, write25 1, redraw 1, "+
		"[finishing 0/0], switch 0")
	var kept []string
	for _, c := range f.calls {
		if !strings.HasPrefix(c, "[") {
			kept = append(kept, c)
		}
	}
	if got, want := strings.Join(kept, ", "), plain.since(0); got != want {
		t.Errorf("keyboard calls with a reporter:\n got %s\nwant %s", got, want)
	}
}

// Pictures that are in their slots already are not counted: the total is the
// number of uploads this run makes, and a profile nothing changes in is no
// profile to write.
func TestApplyProgressLeavesOutWhatIsSkipped(t *testing.T) {
	f := newFake(t)
	l := &ledger.Ledger{}
	cfg := cfgOf(
		prof(0, "desktop.toml", "", btn(0, "Zero")),
		prof(1, "sc.toml", "", btn(3, "One")),
	)
	mustApply(t, f, cfg, l, false)

	cfg = cfgOf(
		prof(0, "desktop.toml", "", btn(0, "Zero")),
		prof(1, "sc.toml", "", btn(3, "One"), btn(4, "Two"), btn(5, "Three")),
	)
	var r reports
	rep, err := ApplyOn(r.ctx(), f, cfg, l, false, nothingRuns, nil, NoProfile)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Uploaded) != 2 || len(rep.Skipped) != 2 {
		t.Fatalf("Uploaded = %v, Skipped = %v, want two of each", rep.Uploaded, rep.Skipped)
	}
	r.check(t, "pictures 0/2", "pictures 1/2", "buttons 0/1", "finishing 0/0")

	// Nothing to send at all: only the end is reported.
	r = nil
	if _, err := ApplyOn(r.ctx(), f, cfg, l, false, nothingRuns, nil, NoProfile); err != nil {
		t.Fatal(err)
	}
	r.check(t, "finishing 0/0")
}

// Counting the uploads beforehand leaves the ledger as it would be without.
func TestApplyProgressDoesNotChangeTheSlots(t *testing.T) {
	cfg := cfgOf(
		prof(0, "desktop.toml", "", btn(0, "Zero"), btn(1, "Same"), btn(2, "Same")),
		prof(2, "sc.toml", "", btn(3, "One"), btn(4, "Zero")),
	)
	slots := func(ctx context.Context) string {
		f := newFake(t)
		l := &ledger.Ledger{}
		if _, err := ApplyOn(ctx, f, cfg, l, false, nothingRuns, nil, NoProfile); err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, p := range []int{0, 2} {
			for _, o := range l.Owners(p) {
				n, _ := l.SlotOf(o)
				out = append(out, fmt.Sprintf("%v=%d", o, n))
			}
		}
		return strings.Join(out, " ") + " | " + f.since(0)
	}
	var r reports
	if with, without := slots(r.ctx()), slots(context.Background()); with != without {
		t.Errorf("with a reporter:\n got %s\nwant %s", with, without)
	}
	r.check(t, "pictures 0/3", "pictures 1/3", "buttons 0/2", "pictures 2/3", "buttons 1/2", "finishing 0/0")
}

func TestWriteDefaultsReportsProgress(t *testing.T) {
	f := newFake(t)
	var r reports
	if _, err := WriteDefaults(r.ctx(), f, defaults.Factory(), seeded(t), f.save, NoProfile); err != nil {
		t.Fatal(err)
	}
	want := []string{"defaults 0/5", "defaults 1/5", "defaults 2/5", "defaults 3/5", "defaults 4/5", "stored 0/0", "finishing 0/0"}
	r.check(t, want...)
	checkAllCalls(t, f, 0, defaultsWrites("fresh 0", false))

	// Profiles that hold their defaults are left alone and still counted, so
	// the bar moves evenly.
	f = newFake(t)
	s := defaults.Factory()
	holds(f, s)
	r = nil
	rep, err := WriteDefaults(r.ctx(), f, s, seeded(t), nil, NoProfile)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Kept) != 5 {
		t.Fatalf("Kept = %v, want every profile", rep.Kept)
	}
	r.check(t, want...)
	checkAllCalls(t, f, 0, defaultsReads)
}

func TestFactoryResetReportsNoProgress(t *testing.T) {
	f := newFake(t)
	var r reports
	if _, err := factoryReset(r.ctx(), f, &ledger.Ledger{}, nil, func(time.Duration) {}); err != nil {
		t.Fatal(err)
	}
	r.check(t)
}

// A report without a reporter does nothing, a nil reporter counts as none,
// and a reporter that panics does not take the work down with it.
func TestProgressWithoutAReporter(t *testing.T) {
	ReportProgress(WithProgress(context.Background(), func(Progress) { panic("reporter") }), Progress{Stage: StageStored})
	ReportProgress(context.Background(), Progress{Stage: StagePictures, Done: 1, Total: 2})
	ReportProgress(WithProgress(context.Background(), nil), Progress{Stage: StageFinishing})
	var got []Progress
	ctx := WithProgress(context.Background(), func(p Progress) { got = append(got, p) })
	ReportProgress(ctx, Progress{Stage: StageButtons, Done: 1, Total: 3})
	if len(got) != 1 || got[0] != (Progress{Stage: StageButtons, Done: 1, Total: 3}) {
		t.Errorf("reported %v", got)
	}
	for _, s := range []string{StagePictures, StageButtons, StageStored, StageDefaults, StageFinishing} {
		if s == "" {
			t.Error("a stage without a name")
		}
	}
}
