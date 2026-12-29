// SPDX-License-Identifier: GPL-2.0-or-later

package audio

import (
	"errors"
	"fmt"
	"math"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/Bananenbaas/commander/screen/internal/panics"
)

var ErrClosed = errors.New("the audio is closed")

var ErrUnsupported = errors.New("the mixer needs Windows")

var ErrNoDevice = errors.New("no default audio output device")

type engine interface {
	sessions() (system Session, programs []Session, err error)
	systemLevel() (int, error)
	setSystem(level int) error
	setProgram(id string, level int) error
	devices() int
	close()
}

type opener func(signal func(), logf func(string, ...any)) (engine, error)

type Windows struct {
	reqs    chan request
	changes chan struct{}
	quit    chan struct{}
	done    chan struct{}
	once    sync.Once
}

type request struct {
	fn    func(engine) error
	reply chan error
}

func New(logf func(string, ...any)) (*Windows, error) {
	return start(logf, openEngine)
}

func start(logf func(string, ...any), open opener) (*Windows, error) {
	if logf == nil {
		logf = func(string, ...any) {}
	}
	w := &Windows{
		reqs:    make(chan request),
		changes: make(chan struct{}, 1),
		quit:    make(chan struct{}),
		done:    make(chan struct{}),
	}
	ready := make(chan error, 1)
	go func() { defer panics.Log(); w.serve(logf, open, ready) }()
	if err := <-ready; err != nil {
		<-w.done
		return nil, err
	}
	return w, nil
}

func (w *Windows) serve(logf func(string, ...any), open opener, ready chan<- error) {
	defer close(w.done)
	runtime.LockOSThread()
	e, err := open(w.signal, logf)
	ready <- err
	if err != nil {
		return
	}
	defer e.close()
	for {
		select {
		case r := <-w.reqs:
			r.reply <- r.fn(e)
		case <-w.quit:
			return
		}
	}
}

func (w *Windows) signal() {
	select {
	case w.changes <- struct{}{}:
	default:
	}
}

func (w *Windows) do(fn func(engine) error) error {
	r := request{fn: fn, reply: make(chan error, 1)}
	select {
	case w.reqs <- r:
		return <-r.reply
	case <-w.done:
		return ErrClosed
	}
}

func (w *Windows) Sessions() (system Session, programs []Session, err error) {
	err = w.do(func(e engine) error {
		var err error
		system, programs, err = e.sessions()
		return err
	})
	return system, programs, err
}

func (w *Windows) SystemLevel() (level int, err error) {
	err = w.do(func(e engine) error {
		var err error
		level, err = e.systemLevel()
		return err
	})
	return level, err
}

func (w *Windows) SetSystemLevel(level int) error {
	level = clamp(level)
	return w.do(func(e engine) error { return e.setSystem(level) })
}

func (w *Windows) SetProgramLevel(id string, level int) error {
	level = clamp(level)
	return w.do(func(e engine) error { return e.setProgram(id, level) })
}

func (w *Windows) Devices() int {
	n := 0
	w.do(func(e engine) error {
		n = e.devices()
		return nil
	})
	return n
}

func (w *Windows) Changes() <-chan struct{} { return w.changes }

func (w *Windows) Close() error {
	w.once.Do(func() { close(w.quit) })
	<-w.done
	return nil
}

func clamp(level int) int {
	return min(max(level, 0), 100)
}

func levelOf(f float32) int {
	return clamp(int(math.Round(float64(f) * 100)))
}

type rawSession struct {
	PID     uint32
	Display string
	Exe     string
	Level   int
	Muted   bool
	Active  bool
}

func usableName(name string) bool {
	name = strings.TrimSpace(name)
	return name != "" && !strings.HasPrefix(name, "@")
}

func exeName(path string) string {
	if i := strings.LastIndexAny(path, `\/`); i >= 0 {
		path = path[i+1:]
	}
	if len(path) > 4 && strings.EqualFold(path[len(path)-4:], ".exe") {
		path = path[:len(path)-4]
	}
	return path
}

func programName(path string, info func(key string) string) string {
	if path == "" {
		return ""
	}
	for _, key := range []string{"FileDescription", "ProductName"} {
		if s := strings.TrimSpace(info(key)); s != "" {
			return s
		}
	}
	return exeName(path)
}

func stringBlocks(trans []uint16) []string {
	var out []string
	add := func(lang, cp uint16) {
		b := fmt.Sprintf(`\StringFileInfo\%04x%04x\`, lang, cp)
		if !slices.Contains(out, b) {
			out = append(out, b)
		}
	}
	for i := 0; i+1 < len(trans); i += 2 {
		add(trans[i], trans[i+1])
	}
	add(0x0409, 0x04b0)
	return out
}

func merge(raw []rawSession) []Session {
	var out []Session
	at := map[uint32]int{}
	named := map[uint32]bool{}
	exe := map[uint32]string{}
	for _, r := range raw {
		i, seen := at[r.PID]
		if !seen {
			i = len(out)
			at[r.PID] = i
			out = append(out, Session{ID: strconv.FormatUint(uint64(r.PID), 10), Level: r.Level, Muted: r.Muted})
		}
		out[i].Active = out[i].Active || r.Active
		if exe[r.PID] == "" {
			exe[r.PID] = r.Exe
		}
		if !named[r.PID] && usableName(r.Display) {
			out[i].Name = strings.TrimSpace(r.Display)
			named[r.PID] = true
		}
	}
	for pid, i := range at {
		if named[pid] {
			continue
		}
		if name := exe[pid]; name != "" {
			out[i].Name = name
		} else {
			out[i].Name = "Program " + out[i].ID
		}
	}
	return out
}
