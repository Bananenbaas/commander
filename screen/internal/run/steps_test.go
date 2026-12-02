// SPDX-License-Identifier: GPL-2.0-or-later

package run

import (
	"fmt"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/action"
)

// stepsLog is an Injector and Launcher that writes down what it is asked.
type stepsLog struct {
	mu   sync.Mutex
	done []string
}

func (s *stepsLog) add(e string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.done = append(s.done, e)
	return nil
}

func (s *stepsLog) Down(k action.Key) error           { return s.add(fmt.Sprintf("down %d", k)) }
func (s *stepsLog) Up(k action.Key) error             { return s.add(fmt.Sprintf("up %d", k)) }
func (s *stepsLog) Run(p string, args []string) error { return s.add("run " + p) }
func (s *stepsLog) Open(t string) error               { return s.add("open " + t) }

func (s *stepsLog) list() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.done...)
}

func TestStepsRunInOrder(t *testing.T) {
	l := &stepsLog{}
	s := StartSteps(&action.Executor{In: l, L: l, Sleep: func(time.Duration) {}}, nil)
	a, b := action.Key(4), action.Key(5)
	s.Tap([]action.Step{action.Run{Program: "x.exe"}, action.Open{Target: "https://example.org"}}, "first")
	s.HoldDown(action.Chord{Keys: []action.Key{a, b}}, "held")
	s.HoldUp(action.Chord{Keys: []action.Key{a, b}}, "held")
	s.HoldDown(action.Chord{Keys: []action.Key{a}}, "still held")
	s.Release("the end")
	want := []string{"run x.exe", "open https://example.org", "down 4", "down 5", "up 5", "up 4", "down 4", "up 4"}
	for end := time.Now().Add(5 * time.Second); len(l.list()) < len(want) && time.Now().Before(end); {
		time.Sleep(5 * time.Millisecond)
	}
	if !s.Stop(5 * time.Second) {
		t.Fatal("the runner did not stop")
	}
	if got := l.list(); !reflect.DeepEqual(got, want) {
		t.Fatalf("steps = %q, want %q", got, want)
	}
}
