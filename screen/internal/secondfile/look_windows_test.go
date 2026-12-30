// SPDX-License-Identifier: GPL-2.0-or-later

package secondfile

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func hold(t *testing.T, path string, share uint32) (letGo func()) {
	t.Helper()
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateFile(name, windows.GENERIC_READ, share, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	open := true
	letGo = func() {
		if open {
			open = false
			windows.CloseHandle(h)
		}
	}
	t.Cleanup(letGo)
	return letGo
}

func TestAFileThatAnotherProgramHolds(t *testing.T) {
	b := newBench(t)
	letGo := hold(t, b.write(t, ownName, ownData), 0)
	if got := b.Look(); got != Unreadable {
		t.Errorf("Look = %v", got)
	}
	if got := b.Fetch(t.Context()); got != CantSave {
		t.Errorf("Fetch = %q", got)
	}
	if isThere(b.at(ownName + ".new")) {
		t.Error("the download stays")
	}
	letGo()
	b.holds(t, map[string]string{ownName: ownData})
}

func TestAnOldFileThatIsHeldStaysNoted(t *testing.T) {
	b := newBench(t)
	old := b.write(t, oldName, "old")
	letGo := hold(t, old, windows.FILE_SHARE_READ)
	note(t, old)
	b.Tidy()
	noted(t, old)
	letGo()
	b.Tidy()
	noted(t)
	b.holds(t, map[string]string{})
}

func TestAScannerThatHoldsTheDownloadForAMoment(t *testing.T) {
	b := newBench(t)
	rename, tries := b.rename, 0
	var letGo func()
	b.rename = func(from, to string) error {
		if tries++; tries == 1 {
			letGo = hold(t, from, windows.FILE_SHARE_READ)
		}
		if tries == 3 {
			letGo()
		}
		return rename(from, to)
	}
	if got := b.Fetch(t.Context()); got != Fetched || tries != 3 {
		t.Errorf("Fetch = %q after %d tries", got, tries)
	}
}

type fetching struct {
	name string
	do   func(ctx context.Context, b *bench) Outcome
}

var bothWays = []fetching{
	{"Fetch", func(ctx context.Context, b *bench) Outcome { return b.Fetch(ctx) }},
	{"WithUpdate", func(ctx context.Context, b *bench) Outcome {
		b.github.put(downloads+nextTag+"/"+ownName, ownData)
		b.WithUpdate(ctx, nextTag, sums(ownName, ownData))
		return ""
	}},
}

func TestAGoodFileThatIsHeldForAMoment(t *testing.T) {
	for _, way := range bothWays {
		for _, isNoted := range []bool{true, false} {
			b := newBench(t)
			b.patience = 20 * time.Second
			if own := b.write(t, ownName, ownData); isNoted {
				note(t, own)
			}
			time.AfterFunc(50*time.Millisecond, hold(t, b.at(ownName), 0))
			if got := way.do(t.Context(), b); got != "" && got != Fetched {
				t.Errorf("%s = %q", way.name, got)
			}
			b.holds(t, map[string]string{ownName: ownData})
			if asked := b.github.requests(); len(asked) != 0 {
				t.Errorf("%s asked for %q", way.name, asked)
			}
		}
	}
}

func TestAGoodFileThatStaysHeldIsNotTouched(t *testing.T) {
	for _, way := range bothWays {
		b := newBench(t)
		note(t, b.write(t, ownName, ownData))
		letGo := hold(t, b.at(ownName), 0)
		if got := way.do(t.Context(), b); got != "" && got != CantSave {
			t.Errorf("%s = %q", way.name, got)
		}
		letGo()
		b.holds(t, map[string]string{ownName: ownData})
		noted(t, b.at(ownName))
		if asked := b.github.requests(); len(asked) != 0 {
			t.Errorf("%s asked for %q", way.name, asked)
		}
		if n := strings.Count(b.log.String(), "can't be read"); n != 1 {
			t.Errorf("%s logged it %d times:\n%s", way.name, n, b.log)
		}
	}
}

func TestAWrongFileThatIsHeldAfterTheDownloadStays(t *testing.T) {
	b := newBench(t)
	note(t, b.write(t, ownName, "half"))
	letGo := func() {}
	b.o.Client = afterIt{b.client, func() { letGo = hold(t, b.at(ownName), 0) }}
	if got := b.Fetch(t.Context()); got != CantSave {
		t.Errorf("Fetch = %q", got)
	}
	letGo()
	b.holds(t, map[string]string{ownName: "half"})
	noted(t, b.at(ownName))
}

func TestAHeldFileDoesNotKeepAFetchWaitingDuringAnUpdate(t *testing.T) {
	b := newBench(t)
	b.patience = time.Minute
	b.write(t, ownName, ownData)
	hold(t, b.at(ownName), 0)
	b.locked.Lock()
	begin := time.Now()
	if got := b.Fetch(t.Context()); got != Busy || time.Since(begin) > 10*time.Second {
		t.Errorf("Fetch = %q after %v", got, time.Since(begin))
	}
}

func TestQuittingEndsTheWaitForAHeldFile(t *testing.T) {
	for _, way := range bothWays {
		b := newBench(t)
		b.patience = time.Minute
		b.write(t, ownName, ownData)
		letGo := hold(t, b.at(ownName), 0)
		ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
		begin := time.Now()
		if got := way.do(ctx, b); slices.Contains([]Outcome{Fetched, Busy}, got) || time.Since(begin) > 10*time.Second {
			t.Errorf("%s = %q after %v", way.name, got, time.Since(begin))
		}
		cancel()
		letGo()
		b.holds(t, map[string]string{ownName: ownData})
	}
}
