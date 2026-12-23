// SPDX-License-Identifier: GPL-2.0-or-later

package supervisor

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/apply"
	"github.com/Bananenbaas/commander/screen/internal/layout"
)

// progressOutside returns the states that carry progress while they are not
// Applying.
func (f *fake) progressOutside() []State {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []State
	for _, st := range f.states {
		if st.Phase != Applying && st.Progress != (apply.Progress{}) {
			out = append(out, st)
		}
	}
	return out
}

func TestProgressShowsWhileApplying(t *testing.T) {
	f := newFake()
	o := f.options()
	release := make(chan struct{})
	pictures := apply.Progress{Stage: apply.StagePictures, Done: 6, Total: 13}
	o.Apply = func(ctx context.Context, _ *layout.Config, _ bool) (string, error) {
		apply.ReportProgress(ctx, pictures)
		<-release
		apply.ReportProgress(ctx, apply.Progress{Stage: apply.StageFinishing})
		return "13 pictures sent, 0 unchanged.", nil
	}
	s, err := New(t.TempDir(), o)
	if err != nil {
		t.Fatal(err)
	}
	serve(t, s)
	eventually(t, "a start", func() bool { return f.nStarts() == 1 })
	s.Apply()
	eventually(t, "the progress", func() bool { return f.last().Progress == pictures })
	if st := f.last(); st.Phase != Applying || st.Defaults {
		t.Fatalf("state %+v, want Applying with the progress of an Apply", st)
	}
	if st := s.State(); st.Progress != pictures {
		t.Fatalf("State() = %+v, want the progress", st)
	}
	close(release)
	eventually(t, "the summary", func() bool { return f.last().Note != "" })
	if st := f.last(); st.Phase != Running || st.Progress != (apply.Progress{}) {
		t.Fatalf("state %+v, want Running without progress", st)
	}
	if out := f.progressOutside(); len(out) != 0 {
		t.Fatalf("progress outside Applying: %+v", out)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	finishing := false
	for _, st := range f.states {
		finishing = finishing || st.Progress.Stage == apply.StageFinishing
	}
	if !finishing {
		t.Fatal("the change of stage to finishing was not reported")
	}
}

func TestProgressShowsWhileTheDefaultsAreRestored(t *testing.T) {
	f := newFake()
	o := f.options()
	release := make(chan struct{})
	second := apply.Progress{Stage: apply.StageDefaults, Done: 1, Total: 5}
	o.Defaults = func(ctx context.Context, _ DefaultsJob, _ bool) (string, bool, error) {
		apply.ReportProgress(ctx, second)
		<-release
		return "The KB7 has been restored to its default settings.", true, nil
	}
	s, err := New(t.TempDir(), o)
	if err != nil {
		t.Fatal(err)
	}
	serve(t, s)
	eventually(t, "a start", func() bool { return f.nStarts() == 1 })
	s.RestoreDefaults()
	eventually(t, "the progress", func() bool { return f.last().Progress == second })
	if st := f.last(); st.Phase != Applying || !st.Defaults {
		t.Fatalf("state %+v, want Applying for the defaults with the progress", st)
	}
	close(release)
	eventually(t, "Resting", f.resting)
	if st := f.last(); st.Progress != (apply.Progress{}) {
		t.Fatalf("state %+v, want no progress at rest", st)
	}
	if out := f.progressOutside(); len(out) != 0 {
		t.Fatalf("progress outside Applying: %+v", out)
	}
}

// The Stopped state of a Serve that ends during an Apply carries no progress.
func TestProgressIsClearedWhenServeStopsAfterAnApply(t *testing.T) {
	f := newFake()
	o := f.options()
	release := make(chan struct{})
	o.Apply = func(ctx context.Context, _ *layout.Config, _ bool) (string, error) {
		apply.ReportProgress(ctx, apply.Progress{Stage: apply.StageButtons, Done: 1, Total: 3})
		<-release
		return "", nil
	}
	s, err := New(t.TempDir(), o)
	if err != nil {
		t.Fatal(err)
	}
	done := serve(t, s)
	eventually(t, "a start", func() bool { return f.nStarts() == 1 })
	s.Apply()
	eventually(t, "the progress", func() bool { return f.last().Progress.Stage == apply.StageButtons })
	s.Stop()
	close(release)
	waitServe(t, done)
	if st := f.last(); st.Phase != Stopped || st.Progress != (apply.Progress{}) {
		t.Fatalf("last state %+v, want Stopped without progress", st)
	}
}

// At most about ten states a second come from progress, but a change of
// stage always gets through.
func TestProgressIsThrottled(t *testing.T) {
	f := newFake()
	s, _ := newSupervisor(t, f)
	defer s.Close()
	var mu sync.Mutex
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	s.now = func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return now
	}
	pass := func(d time.Duration) {
		mu.Lock()
		now = now.Add(d)
		mu.Unlock()
	}
	count := func() int {
		f.mu.Lock()
		defer f.mu.Unlock()
		return len(f.states)
	}

	// Outside Applying a report changes nothing.
	s.progress(apply.Progress{Stage: apply.StagePictures, Total: 100})
	if n := count(); n != 0 {
		t.Fatalf("%d states from a report outside Applying", n)
	}

	s.set(State{Phase: Applying, Run: noStatus})
	base := count()
	for i := range 50 {
		s.progress(apply.Progress{Stage: apply.StagePictures, Done: i, Total: 100})
	}
	if n := count() - base; n != 1 {
		t.Fatalf("%d states from 50 reports at one moment, want 1", n)
	}
	if st := f.last(); st.Progress.Done != 0 {
		t.Fatalf("state %+v, want the first report", st)
	}
	pass(progressGap - time.Millisecond)
	s.progress(apply.Progress{Stage: apply.StagePictures, Done: 50, Total: 100})
	if n := count() - base; n != 1 {
		t.Fatalf("a report within the gap got through: %d states", n)
	}
	pass(time.Millisecond)
	s.progress(apply.Progress{Stage: apply.StagePictures, Done: 51, Total: 100})
	if st := f.last(); count()-base != 2 || st.Progress.Done != 51 {
		t.Fatalf("after the gap: %d states, last %+v, want the report", count()-base, st)
	}
	// Another stage at the same moment is reported, and so is the next one.
	s.progress(apply.Progress{Stage: apply.StageButtons, Done: 0, Total: 2})
	s.progress(apply.Progress{Stage: apply.StageFinishing})
	if st := f.last(); count()-base != 4 || st.Progress.Stage != apply.StageFinishing {
		t.Fatalf("after two changes of stage: %d states, last %+v", count()-base, st)
	}
	// The same report again is no change.
	pass(time.Second)
	s.progress(apply.Progress{Stage: apply.StageFinishing})
	if n := count() - base; n != 4 {
		t.Fatalf("a repeated report made a state: %d", n)
	}
	// Over a second of steady reports, about ten get through.
	s.set(State{Phase: Applying, Run: noStatus})
	base = count()
	for i := range 1000 {
		s.progress(apply.Progress{Stage: apply.StagePictures, Done: i, Total: 1000})
		pass(time.Millisecond)
	}
	if n := count() - base; n < 9 || n > 11 {
		t.Fatalf("%d states from a second of reports, want about ten", n)
	}
}
