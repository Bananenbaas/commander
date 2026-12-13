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

// workEvery is how often a "work" event goes to the window while Commander
// works on something: the window's sign that Commander is still there, also
// while one piece of work takes minutes. A variable so tests can shorten it.
var workEvery = 5 * time.Second

// Work is one piece of work in a "work" event: the device it is for ("" when
// the call names none), the call (or "apply" and "reload" for the KB7's
// loop) and how long it has run, in ms.
type Work struct {
	Device string `json:"device"`
	Call   string `json:"call"`
	MS     int64  `json:"ms"`
}

// WorkEvent is the data of a "work" event: the work that runs, the oldest
// first; empty in the event that says the last piece ended.
type WorkEvent struct {
	Work []Work `json:"work"`
}

// maxWorkDevice is the longest device id a piece of work keeps; a longer one
// is not a device of Commander's and is left out.
const maxWorkDevice = 32

// The KB7's loop as a piece of work.
const (
	kb7WorkApply  = "apply"
	kb7WorkReload = "reload"
)

type workPiece struct {
	device, call string
	since        time.Time
	seq          uint64 // the order it began in, for pieces that began at the same time
}

// workList is the work that runs: every call of the window while it is
// answered, and the KB7's loop while it applies or reloads. While it is not
// empty a ticker pushes a "work" event every workEvery; when the last piece
// ends one more event, with no work, goes out at once, if the window was told
// of the work. Its mutex is its own, never Service.mu, and nothing waits
// under it: push only tries to send.
type workList struct {
	mu     sync.Mutex
	now    func() time.Time
	push   func(bridge.Message)
	next   uint64
	pieces map[uint64]workPiece
	kb7    uint64 // the key of the KB7's piece; 0 while it has none
	stop   chan struct{}
	told   bool // a tick went out since the list was last empty
	closed bool
	wg     sync.WaitGroup // the ticker that runs
}

func newWorkList(push func(bridge.Message)) *workList {
	return &workList{now: time.Now, push: push, pieces: map[uint64]workPiece{}}
}

// begin adds a piece of work and returns the function that ends it, which may
// be called more than once.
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

// add adds a piece and starts the ticker for the first one; under mu.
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

// drop takes a piece away; with the last one the ticker stops and, if a
// tick told the window of the work, an event with no work goes out. Under
// mu, so it cannot pass a tick that read the list before it.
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

// setKB7 makes the KB7's loop a piece of work while it applies or reloads:
// call is kb7WorkApply or kb7WorkReload, "" when it does neither. The piece
// keeps its start while the loop goes from one to the other.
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

// tick pushes a "work" event every workEvery until stop is closed.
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
			// The list emptied while this tick waited for the lock.
		default:
			if !w.closed {
				w.told = true
				w.send()
			}
		}
		w.mu.Unlock()
	}
}

// send pushes a "work" event with the list as it is now; under mu.
func (w *workList) send() {
	data, err := json.Marshal(w.event())
	if err != nil {
		return
	}
	w.push(bridge.Message{Event: "work", Data: data})
}

// event is the list as an event: the oldest piece first; under mu.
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

// close stops the ticker and waits for it, so nothing of the list runs
// after; later pieces start nothing.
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

// kb7Work is the KB7's loop as a piece of work in st: kb7WorkApply while it
// applies, kb7WorkReload while the KB7 is away after a reload, else "".
func kb7Work(st supervisor.State) string {
	switch {
	case st.Phase == supervisor.Applying:
		return kb7WorkApply
	case st.Phase == supervisor.Running && st.Reloading:
		return kb7WorkReload
	}
	return ""
}

// deviceArg is the device a call's arguments name, "" when they name none.
func deviceArg(args json.RawMessage) string {
	var a struct {
		Device string `json:"device"`
	}
	if noArgs(args) || json.Unmarshal(args, &a) != nil {
		return ""
	}
	return a.Device
}
