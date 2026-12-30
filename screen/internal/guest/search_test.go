// SPDX-License-Identifier: GPL-2.0-or-later

package guest

import (
	"fmt"
	"math/rand/v2"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const (
	seedEnv    = "COMMANDER_SEARCH_SEED"
	timeEnv    = "COMMANDER_SEARCH_TIME"
	movesOfOne = 600
)

func traced(seed uint64, most int) string {
	var text []string
	w := newWorld(seed)
	w.trace = func(format string, args ...any) { text = append(text, fmt.Sprintf(format, args...)) }
	func() {
		defer func() { recover() }()
		text = append(text, w.plays(movesOfOne))
	}()
	return strings.Join(text[max(0, len(text)-most):], "\n")
}

func TestNoOrderOfWhatHappensBreaksARule(t *testing.T) {
	if text := os.Getenv(seedEnv); text != "" {
		seed, err := strconv.ParseUint(text, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		if problem := newWorld(seed).plays(movesOfOne); problem != "" {
			t.Fatalf("seed %d: %s\n%s", seed, problem, traced(seed, 1<<20))
		}
		return
	}
	first, until := uint64(0), time.Time{}
	if text := os.Getenv(timeEnv); text != "" {
		d, err := time.ParseDuration(text)
		if err != nil {
			t.Fatal(err)
		}
		first, until = rand.Uint64()>>1, time.Now().Add(d)
	}
	var steps, worlds atomic.Int64
	var failed atomic.Bool
	var all sync.WaitGroup
	began := time.Now()
	for range runtime.GOMAXPROCS(0) {
		all.Add(1)
		go func() {
			defer all.Done()
			for !failed.Load() && (steps.Load() < stepsWanted && until.IsZero() || time.Now().Before(until)) {
				seed := first + uint64(worlds.Add(1))
				w := newWorld(seed)
				problem := w.plays(movesOfOne)
				steps.Add(int64(w.steps))
				if problem != "" && !failed.Swap(true) {
					t.Errorf("seed %d: %s\nRun it again with %s=%d\n%s", seed, problem, seedEnv, seed, traced(seed, 60))
				}
			}
		}()
	}
	all.Wait()
	t.Logf("%d steps in %d worlds from seed %d, in %v", steps.Load(), worlds.Load(), first+1, time.Since(began).Round(time.Millisecond))
}
