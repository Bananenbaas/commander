// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"encoding/json"
	"sort"
	"sync"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/bridge"
	"github.com/Bananenbaas/commander/screen/internal/supervisor"

	"github.com/Bananenbaas/commander/screen/internal/panics"
)

var workEvery = 5 * time.Second

type Work struct {
	Device string `json:"device"`
	Call   string `json:"call"`
	MS     int64  `json:"ms"`
}

type WorkEvent struct {
	Work []Work `json:"work"`
}

const maxWorkDevice = 32

const (
	kb7WorkApply  = "apply"
	kb7WorkReload = "reload"
)

type workPiece struct {
	device, call string
	since        time.Time
	seq          uint64
}

type workList struct {
	mu     sync.Mutex
	now    func() time.Time
	push   func(bridge.Message)
	next   uint64
	pieces map[uint64]workPiece
	kb7    uint64
	stop   chan struct{}
	told   bool
	closed bool
	wg     sync.WaitGroup
}

func newWorkList(push func(bridge.Message)) *workList {
	return &workList{now: time.Now, push: push, pieces: map[uint64]workPiece{}}
}

func (w *workList) begin(device, call string) (end func()) {
	if len(device) > maxWorkDevice {
		device = ""
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return func() {}
	}
	key := w.add(device, call)
	var once sync.Once
	return func() { once.Do(func() { w.end(key) }) }
}

func (w *workList) add(device, call string) uint64 {
	w.next++
	key := w.next
	w.pieces[key] = workPiece{device: device, call: call, since: w.now(), seq: key}
	if w.stop == nil {
		w.stop = make(chan struct{})
		w.told = false
		w.wg.Add(1)
		stop := w.stop
		go func() { defer panics.Log(); w.tick(stop) }()
	}
	return key
}

func (w *workList) end(key uint64) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.drop(key)
}

func (w *workList) drop(key uint64) {
	if _, ok := w.pieces[key]; !ok {
		return
	}
	delete(w.pieces, key)
	if len(w.pieces) > 0 || w.stop == nil {
		return
	}
	close(w.stop)
	w.stop = nil
	if w.told && !w.closed {
		w.send()
	}
}

func (w *workList) setKB7(call string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return
	}
	switch {
	case call == "" && w.kb7 != 0:
		key := w.kb7
		w.kb7 = 0
		w.drop(key)
	case call != "" && w.kb7 == 0:
		w.kb7 = w.add("kb7", call)
	case call != "":
		p := w.pieces[w.kb7]
		p.call = call
		w.pieces[w.kb7] = p
	}
}

func (w *workList) tick(stop chan struct{}) {
	defer w.wg.Done()
	t := time.NewTicker(workEvery)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
		}
		w.mu.Lock()
		select {
		case <-stop:
		default:
			if !w.closed {
				w.told = true
				w.send()
			}
		}
		w.mu.Unlock()
	}
}

func (w *workList) send() {
	data, err := bridge.Encode(w.event())
	if err != nil {
		return
	}
	w.push(bridge.Message{Event: "work", Data: data})
}

func (w *workList) event() WorkEvent {
	ps := make([]workPiece, 0, len(w.pieces))
	for _, p := range w.pieces {
		ps = append(ps, p)
	}
	sort.Slice(ps, func(i, j int) bool { return ps[i].seq < ps[j].seq })
	now := w.now()
	out := WorkEvent{Work: make([]Work, 0, len(ps))}
	for _, p := range ps {
		out.Work = append(out.Work, Work{Device: p.device, Call: p.call, MS: max(0, now.Sub(p.since).Milliseconds())})
	}
	return out
}

func (w *workList) close() {
	w.mu.Lock()
	w.closed = true
	if w.stop != nil {
		close(w.stop)
		w.stop = nil
	}
	w.mu.Unlock()
	w.wg.Wait()
}

func kb7Work(st supervisor.State) string {
	switch {
	case st.Phase == supervisor.Applying:
		return kb7WorkApply
	case st.Phase == supervisor.Running && st.Reloading:
		return kb7WorkReload
	}
	return ""
}

func deviceArg(args json.RawMessage) string {
	var a struct {
		Device string `json:"device"`
	}
	if noArgs(args) || json.Unmarshal(args, &a) != nil {
		return ""
	}
	return a.Device
}
