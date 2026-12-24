// SPDX-License-Identifier: GPL-2.0-or-later

package supervisor

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/keys"
)

func TestRunningIsReportedBeforeTheLoopStarts(t *testing.T) {
	f := newFake()
	o := f.options()
	o.OnState = func(st State) {
		if st.Phase == Running {
			panic("boom")
		}
	}
	s, err := New(t.TempDir(), o)
	if err != nil {
		t.Fatal(err)
	}
	func() {
		defer func() { recover() }()
		s.Serve(context.Background())
	}()
	if n := f.nStarts(); n != 0 {
		t.Fatalf("%d loops started before Running was reported, want none", n)
	}
}

func TestStopKeysWaitsForTheReader(t *testing.T) {
	ch := make(chan keys.Event)
	asked := make(chan struct{})
	var over atomic.Bool
	go func() {
		<-asked
		ch <- keys.Event{}
		time.Sleep(50 * time.Millisecond)
		over.Store(true)
		close(ch)
	}()
	stopKeys(func() { close(asked) }, ch, t.Logf)
	if !over.Load() {
		t.Fatal("stopKeys returned while the key reader was still running")
	}
}
