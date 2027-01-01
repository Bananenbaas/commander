// SPDX-License-Identifier: GPL-2.0-or-later

package guest

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"reflect"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/module"
)

const slack = 60 * time.Millisecond

type mood struct{ no, trouble, leaps, stuck, slowKeys, stops, saves, longer, room int }

type world struct {
	r    *rand.Rand
	c    *core
	twin *core
	mood mood
	j    judge

	began, now   time.Time
	wake         time.Time
	leaped       time.Duration
	seen         time.Duration
	sleptAt      time.Time
	leapedBefore time.Duration
	steps        int
	trace        func(format string, args ...any)

	runs      runNo
	proc      *worldProc
	rust      *modelRust
	line      *writeLine
	lineAt    time.Time
	read      bool
	pipe      []message
	written   map[Count]time.Time
	wrote     Count
	pieces    []keepPiece
	keys      []deed
	keysIn    int
	keysOut   int
	life      module.Phase
	stopAsked bool
	takenOver bool
	quits     bool
	asks      map[caller]*request
	asked     int
	given     []given
	usedUnit  Unit
	skip      []string
	blamed    string
	failures  []time.Time
}

type worldProc struct {
	checked, asked         bool
	dropped                bool
	started, alive         bool
	watched, told, freeing bool
	outEnded, errsEnded    bool
	closing, inputGone     bool
	killed                 bool
	stuckUntil             time.Time
	exit                   error
	lastLine               string
}

type request struct {
	what  happened
	id    Count
	due   time.Duration
	no    int
	needs int
	run   runNo
}

type given struct {
	of  Use
	run runNo
}

func newWorld(seed uint64) *world {
	r := rand.New(rand.NewPCG(seed, 7))
	o := setup{level: LevelInfo, keeps: true, encode: func(message, side) ([]byte, error) { return nil, nil }}
	pick := func(list ...int) int { return list[r.IntN(len(list))] }
	at := time.Unix(1_000_000, 0)
	w := &world{
		r: r, c: newCore(o), began: at, now: at, life: module.Stopped, asks: map[caller]*request{}, j: newJudge(),
		mood:  mood{no: pick(0, 0, 3, 15), trouble: pick(0, 1, 3, 10), leaps: pick(0, 0, 0, 20), stuck: pick(0, 0, 30), slowKeys: pick(0, 50, 95), stops: pick(1, 5), saves: pick(0, 10, 40), longer: pick(0, 50), room: pick(0, 1, 4)},
		trace: func(string, ...any) {},
	}
	if seed%50 == 0 {
		w.twin = newCore(o)
	}
	return w
}

func (w *world) chance(percent int) bool { return w.r.IntN(100) < percent }

func (w *world) upTo(d time.Duration) time.Duration { return time.Duration(w.r.Int64N(int64(d) + 1)) }

func (w *world) oversleeps() {
	slept, unseen := w.now.Sub(w.wake), 5*time.Second
	if w.j.protects(true).After(w.wake) {
		unseen = 2 * time.Second
	}
	if w.wake.IsZero() || slept <= unseen || w.c.run == nil {
		return
	}
	w.trace("the PC slept, and Go sees %v of it", slept)
	w.sleptAt = w.now
	w.seen += slept
	w.j.oversleeps(slept, w.now)
	if w.rust == nil {
		return
	}
	for i := range w.rust.writes {
		w.rust.writes[i].seen += slept
	}
}

func (w *world) feed(what happened) {
	w.steps++
	w.oversleeps()
	w.trace("%12v  %T%+v", w.now.Sub(w.began), what, what)
	w.judgeBefore(what)
	deeds := w.c.step(w.now, what)
	if w.twin != nil {
		if again := w.twin.step(w.now, what); !reflect.DeepEqual(deeds, again) {
			w.finds("the same input gives %+v, and then %+v", deeds, again)
		}
	}
	for _, d := range deeds {
		w.trace("%12s    > %T%+v", "", d, d)
		w.judgeDeed(d)
		w.does(d)
	}
	if _, isTick := what.(tick); isTick && !w.wake.IsZero() && !w.wake.After(w.now) {
		w.finds("after the timer something is still due")
	}
	w.judgeAfter()
	w.leapedBefore = w.leaped
}

func (w *world) does(d deed) {
	switch d := d.(type) {
	case wakeAt:
		w.wake = d.at
	case checkFile:
		w.runs, w.proc, w.line, w.read = d.run, &worldProc{}, nil, false
	case dropFile:
		w.proc.dropped = true
	case startProcess:
		w.proc.asked = true
	case writeLine:
		w.line, w.lineAt = &d, w.now
	case closeInput:
		w.cuts("the input is closed", w.forgotten())
		w.proc.closing = true
	case watchExit:
		w.proc.watched = true
	case endProcess:
		w.kills()
	case freeProcess:
		w.proc.freeing = true
	case keepPiece:
		w.pieces = append(w.pieces, d)
	case tellPress, tellRelease, tellWhenDone:
		w.keys = append(w.keys, d)
		w.keysIn++
	case quit:
		w.quits = true
	}
}

func (w *world) kills() {
	p := w.proc
	if !p.alive || p.killed {
		return
	}
	p.killed, p.exit = true, exited(1)
	w.cuts("the program is ended", w.rust.writes)
	if w.chance(w.mood.stuck) {
		p.stuckUntil = w.now.Add(w.upTo(3 * time.Hour))
		return
	}
	p.alive = false
}

func (w *world) cuts(what string, writes []modelWrite) {
	for _, write := range writes {
		at, written := w.written[write.id]
		if write.known {
			at = later(at, write.began)
		}
		if written && write.runs(w.now) && w.now.Sub(at)-write.seen < writingMost && w.answers() {
			w.finds("%s %v before the end of a stored write, and the program answers or said a fault", what, write.until().Sub(w.now))
		}
	}
}

func (w *world) forgotten() (out []modelWrite) {
	for _, write := range w.rust.writes {
		if write.told {
			out = append(out, write)
		}
	}
	return out
}

func (w *world) asksFor(what func(caller) happened, wait time.Duration) {
	who := make(caller)
	w.asked++
	w.asks[who] = &request{what: what(who), due: w.awake() + wait, no: w.asked, run: w.runs}
	w.feed(w.asks[who].what)
}

func (w *world) writerGoes() bool {
	if w.line == nil && !(w.proc != nil && w.proc.closing) || w.rust == nil {
		return false
	}
	p, line := w.proc, w.line
	if line == nil {
		p.closing = false
		w.pipe = append(w.pipe, nil)
		return true
	}
	fails := !p.alive || p.killed || p.inputGone
	if !fails && !w.read {
		if len(w.pipe) >= max(w.mood.room, 1) || w.mood.room == 0 && w.rust.deaf {
			return false
		}
		w.read, w.pipe = true, append(w.pipe, line.m)
		if w.chance(30) {
			return true
		}
	}
	var err error
	if fails && !w.read {
		err = errors.New("nobody reads")
	}
	w.read, w.line, w.wrote = false, nil, line.id
	w.feed(lineWritten{inRun{w.runs}, err})
	return true
}

func (w *world) programReads() bool {
	if len(w.pipe) == 0 || w.rust == nil || w.rust.deaf || w.proc == nil || !w.proc.alive || w.proc.killed {
		return false
	}
	w.rust.inbox = append(w.rust.inbox, modelLine{w.pipe[0], w.now})
	w.pipe = w.pipe[1:]
	return true
}

func (w *world) lineGoes() bool {
	if w.proc == nil || w.rust == nil || w.proc.outEnded || len(w.rust.lines) == 0 {
		return false
	}
	what := w.rust.lines[0]
	w.rust.lines = w.rust.lines[1:]
	w.feed(what)
	return true
}

func (w *world) keysGo() bool {
	if len(w.keys) == 0 {
		return false
	}
	d := w.keys[0]
	w.keys = w.keys[1:]
	w.keysOut++
	if d, ok := d.(tellWhenDone); ok {
		w.feed(keysTold{d.n})
	}
	return true
}

func (w *world) shellGoes() bool {
	if len(w.pieces) > 0 && w.chance(50) {
		k := w.pieces[0]
		w.pieces = w.pieces[1:]
		w.feed(pieceKept{k.inRun, k.id, k.of, nil})
		return true
	}
	p, of := w.proc, inRun{w.runs}
	switch {
	case p == nil:
		return false
	case !p.checked:
		p.checked = true
		if w.fails(of, CauseMissing, CauseChanged, CauseNotStarted) {
			return true
		}
		if !p.dropped || w.chance(50) {
			w.feed(fileChecked{of})
		}
	case p.dropped:
		w.proc = nil
		w.feed(startFailed{of, dropped()})
	case p.asked && !p.started:
		if w.fails(of, CauseRefused, CauseNotStarted) {
			return true
		}
		p.started, p.alive = true, true
		w.pipe, w.written = nil, map[Count]time.Time{}
		w.rust = &modelRust{r: w.r, no: w.mood.no, longer: w.mood.longer, run: of}
		w.feed(startedUp{inRun: of})
	case p.freeing:
		w.proc, w.line, w.read = nil, nil, false
		w.feed(processFreed{of})
	case !p.stuckUntil.IsZero() && !p.stuckUntil.After(w.now):
		p.alive, p.stuckUntil = false, time.Time{}
	case !p.started:
		return false
	case p.alive:
		if !w.rust.isOver(w.now) {
			return false
		}
		p.alive = false
	default:
		return w.endsGo(of)
	}
	return true
}

func (w *world) endsGo(of inRun) bool {
	p := w.proc
	switch n := w.r.IntN(3); {
	case n == 0 && !p.outEnded:
		p.outEnded = true
		w.feed(outputEnded{of, errEnded})
	case n == 1 && p.lastLine != "":
		line := p.lastLine
		p.lastLine = ""
		w.feed(errorLine{of, line})
	case n == 1 && !p.errsEnded:
		p.errsEnded = true
		w.feed(errorsEnded{of})
	case n == 2 && p.watched && !p.told:
		p.told = true
		w.feed(processEnded{of, p.exit})
	default:
		return false
	}
	return true
}

func (w *world) fails(of inRun, causes ...Cause) bool {
	if !w.chance(2 * w.mood.no) {
		return false
	}
	w.proc = nil
	w.feed(startFailed{of, &notStarted{causes[w.r.IntN(len(causes))], errors.New("no")}})
	return true
}

func (w *world) isDue() bool { return !w.wake.IsZero() && !w.wake.After(w.now) }

func (w *world) timePasses() {
	if w.isDue() {
		w.feed(tick{})
		return
	}
	if w.read {
		return
	}
	d := w.upTo(50 * time.Millisecond)
	switch n := w.r.IntN(10); {
	case n < 4 && !w.wake.IsZero():
		d = w.wake.Sub(w.now)
	case n < 5 && !w.wake.IsZero():
		d = max(w.wake.Sub(w.now)-1, 0)
	case n < 6:
		d = w.upTo(10 * time.Second)
	case n == 9 && w.chance(w.mood.leaps):
		w.sleeps(w.upTo([]time.Duration{12 * time.Second, 10 * time.Minute, 9 * time.Hour}[w.r.IntN(3)]))
		return
	}
	if !w.wake.IsZero() {
		d = min(d, w.wake.Sub(w.now)+max(0, w.upTo(slack)-slack/2))
	}
	w.now = w.now.Add(d)
	if w.isDue() && w.chance(70) {
		w.feed(tick{})
	}
}

func (w *world) sleeps(d time.Duration) {
	w.trace("the PC sleeps %v", d)
	w.leaped += d
	w.now = w.now.Add(d)
	w.j.heard, w.j.woke = max(w.j.heard, w.awake()), w.awake()
	if w.rust == nil {
		return
	}
	for i := range w.rust.writes {
		if write := &w.rust.writes[i]; write.runs(w.now.Add(-d)) {
			write.slept += d
		}
	}
}

func (w *world) someUse() (given, bool) {
	if len(w.given) == 0 {
		return given{}, false
	}
	if w.chance(70) {
		return w.given[len(w.given)-1], true
	}
	return w.given[w.r.IntN(len(w.given))], true
}

func (w *world) someWait() time.Duration {
	return []time.Duration{0, w.upTo(time.Second), 5 * time.Second, 8 * time.Second, time.Hour}[w.r.IntN(5)]
}

func (w *world) callerActs() bool {
	n := w.r.IntN(100)
	if w.life == module.Stopped && n < 60 {
		return w.starts(n)
	}
	of, some := w.someUse()
	call := func(name callName, args any, wait time.Duration) bool {
		w.asksFor(func(who caller) happened { return callAsked{who, name, of.of, args, wait} }, wait)
		return true
	}
	switch {
	case n < w.mood.stops, w.savesNow() && n < 6*w.mood.stops:
		wait := w.someWait()
		w.asksFor(func(who caller) happened { return stopAsked{who, WhyQuit, wait} }, wait)
		w.stopAsked = true
	case n < 40:
		if w.rust == nil || len(w.rust.units) == 0 {
			return false
		}
		w.usedUnit = w.rust.units[w.r.IntN(len(w.rust.units))].name
		at := Place{int(w.runs), w.usedUnit}
		if w.chance(10) {
			at.Run -= 1 + w.r.IntN(2)
		}
		w.asksFor(func(who caller) happened { return useAsked{who, at, &Instance{}} }, calls["use"].within)
	case n < 52 && some:
		wait := w.someWait()
		w.asksFor(func(who caller) happened { return letGoAsked{who, of.of, wait} }, wait)
	case n < 52+w.mood.saves && some:
		most := []time.Duration{3 * time.Minute, 3 * time.Minute, 3 * time.Second}[w.r.IntN(3)]
		return call("save", Wanted{Rev: 1}, max(time.Millisecond, w.upTo(most)))
	case n < 85 && some:
		return call("read", Nothing{}, 5*time.Second)
	case n < 87:
		w.j.lists++
		w.feed(listAsked{})
	case n == 87:
		w.feed(skipAsked{[][]string{nil, {"1532:ff02"}, {"1532:ff01", "1532:ff02"}}[w.r.IntN(3)]})
	case n == 88 && w.chance(20):
		w.feed(againAsked{})
	case n < 90:
		of = given{}
		return call("sleep", Nothing{}, 1500*time.Millisecond)
	case n < 97:
		of = given{}
		return call("wake", Nothing{}, 5*time.Second)
	default:
		of = given{}
		return call("ping", Nothing{}, time.Second)
	}
	return true
}

func (w *world) savesNow() bool {
	return w.life == module.Running && w.j.protects(true).After(w.now)
}

func (w *world) starts(n int) bool {
	switch {
	case n < 40:
		if w.c.life == idle {
			w.stopAsked = false
		}
		w.feed(startAsked{})
	case n < 50:
		w.feed(againAsked{})
	case n < 52:
		was := w.c.ran
		w.asksFor(func(who caller) happened { return takeOverAsked{who} }, 0)
		if w.takenOver = w.c.takenOver; w.takenOver && was {
			w.finds("a takeover, and something ran")
		}
	default:
		return false
	}
	return true
}

func (w *world) trouble() bool {
	p, m := w.proc, w.rust
	if p == nil || !p.started {
		return false
	}
	of, old := inRun{w.runs}, inRun{w.runs - 1}
	switch w.r.IntN(15) {
	case 13:
		w.goesDown()
	case 14:
		w.feed(errorLine{of, w.faultLine(w.someFault())})
	case 12:
		w.feed([]happened{
			outputEnded{old, errEnded}, errorsEnded{old}, lineWritten{old, errEnded}, processEnded{old, nil}, processFreed{old},
			lineRead{old, Event{Name: "status", Use: Use{"u1", w.c.gen}, N: 1 << 20, Data: Status{State: StateClosed}}, nil},
		}[w.r.IntN(6)])
	case 0:
		m.hung = !m.hung
	case 1:
		m.deaf = !m.deaf
	case 2:
		p.alive = false
		m.lines = m.lines[:w.r.IntN(len(m.lines)+1)]
	case 3:
		if !p.outEnded {
			p.outEnded = true
			w.feed(outputEnded{of, errEnded})
		}
	case 4:
		p.inputGone = p.inputGone || w.chance(20)
	case 5, 6:
		m.lines = append(m.lines, lineRead{of, nil, &refused{fail: Fail{Code: CodeBadArgs}, isError: w.chance(30)}})
	case 7:
		if m.greeted && w.chance(20) {
			m.fault()
		}
	case 8, 9:
		m.asked++
		m.says(call{m.asked, "keep", Use{"u1", 1}, 5000, Piece{Name: "a", Piece: 1, Of: 1}})
	case 10:
		m.wakes()
	case 11:
		w.feed(errorLine{of, "a panic"})
	}
	return true
}

func (w *world) someFault() exited {
	return []exited{badPointer, fullStack, secondPanic}[w.r.IntN(3)]
}

func (w *world) faultLine(code exited) string {
	return fmt.Sprintf("fault %08x %s", uint32(code), []string{"1532:ff01", "1532:ff02"}[w.r.IntN(2)])
}

func (w *world) goesDown() {
	p, m := w.proc, w.rust
	if !p.alive || p.killed {
		return
	}
	code := w.someFault()
	p.alive, p.exit = false, code
	m.lines = m.lines[:w.r.IntN(len(m.lines)+1)]
	if w.chance(70) {
		p.lastLine = w.faultLine(code)
	}
}

func (w *world) moves() {
	if len(w.j.saves) > 0 && w.rust != nil && w.chance(2) {
		w.rust.deaf = !w.rust.deaf
	}
	w.rustTurns()
	for range 6 {
		n, did := w.r.IntN(100), false
		switch {
		case n < 12:
			w.timePasses()
			did = true
		case n < 27:
			did = w.chance(50) && w.programReads() || w.writerGoes()
		case n < 37:
			did = w.rust != nil && w.proc != nil && w.proc.alive && w.rust.answersOne(w.now)
		case n < 62:
			did = w.lineGoes()
		case n < 74:
			did = w.rust != nil && w.proc != nil && w.proc.alive && w.rust.deviceActs(w.now)
		case n < 82:
			did = !w.chance(w.mood.slowKeys) && w.keysGo()
		case n < 90:
			did = w.callerActs()
		case n < 97:
			did = w.shellGoes()
		default:
			did = w.chance(10*w.mood.trouble) && w.trouble()
		}
		if did {
			return
		}
	}
	w.timePasses()
}

func (w *world) rustTurns() {
	if w.rust != nil && w.proc != nil && w.proc.alive {
		w.rust.turns(w.now)
	}
}

func (w *world) atOnce() bool {
	w.rustTurns()
	if w.isDue() {
		w.feed(tick{})
		return true
	}
	if w.programReads() || w.writerGoes() || w.lineGoes() || w.keysGo() {
		return true
	}
	alive := w.rust != nil && w.proc != nil && w.proc.alive
	if alive && w.rust.answersOne(w.now) {
		return true
	}
	if alive && w.rust.greeted && !w.rust.hung {
		for _, u := range w.rust.units {
			switch {
			case u.closing && !w.rust.writesTo(u.name, w.now):
				w.rust.isClosed(u)
				return true
			case u.resend && !w.rust.asleep && !w.rust.isStuck(u.name, w.now):
				u.resend = false
				w.rust.status(u, StateReady)
				return true
			}
		}
	}
	for range 10 {
		if w.shellGoes() {
			return true
		}
	}
	return false
}

func (w *world) quietly(most time.Duration, until func() bool) {
	for end := w.now.Add(most); w.now.Before(end) && !until(); {
		if w.atOnce() {
			continue
		}
		next := end
		sooner := func(at time.Time) {
			if at.After(w.now) && at.Before(next) {
				next = at
			}
		}
		sooner(w.wake)
		sooner(w.now.Add(time.Minute))
		if w.proc != nil {
			sooner(w.proc.stuckUntil)
		}
		if w.rust != nil {
			for _, write := range w.rust.writes {
				sooner(write.due)
				if !write.began.IsZero() {
					sooner(write.until())
				}
			}
		}
		w.now = next
	}
}

func never() bool { return false }

func (w *world) endsWell() {
	if w.proc != nil && w.proc.alive && w.life == module.Running && w.chance(60) {
		w.rust.hung, w.rust.deaf, w.rust.no, w.mood.no, w.mood.trouble = false, false, 0, 0, 0
		w.quietly(4*time.Minute, never)
		w.keysWork()
	}
	w.asksFor(func(who caller) happened { return stopAsked{who, WhyQuit, 1000 * time.Hour} }, 1000*time.Hour)
	w.stopAsked = true
	w.quietly(999*time.Hour, func() bool { return len(w.asks) == 0 && w.life == module.Stopped })
	w.quietly(time.Minute, never)
	c := w.c
	if len(w.asks)+len(w.keys)+len(c.stops) > 0 || c.run != nil || c.life != idle || w.proc != nil || !w.wake.IsZero() {
		w.finds("after the end %d callers, %d calls about keys, life %v, a program %v, and a timer at %v are left", len(w.asks), len(w.keys), c.life, w.proc != nil, w.wake)
	}
	for to, u := range w.j.bound {
		if !u.over {
			w.finds("%s never said its end (%p)", u.of.Unit, to)
		}
	}
	if w.j.lists != 0 {
		w.finds("%d lists were asked for, and never told", w.j.lists)
	}
	w.asksFor(func(who caller) happened { return closeAsked{who} }, 0)
	if !w.quits {
		w.finds("it doesn't close")
	}
}

func (w *world) keysWork() {
	if w.life != module.Running || !w.proc.alive {
		return
	}
	for _, u := range w.c.run.uses {
		if u.stopping {
			w.finds("%s was asked to stop and stays open: %+v", u.of.Unit, *u)
		}
	}
	w.asksFor(func(who caller) happened { return callAsked{who, "wake", Use{}, Nothing{}, 5 * time.Second} }, 5*time.Second)
	w.quietly(10*time.Second, never)
	for _, u := range w.rust.units {
		if w.life != module.Running || !u.open || w.c.run.usedBy(u.name, u.gen) == nil {
			continue
		}
		w.rust.status(u, StateReady)
		w.quietly(time.Millisecond, never)
		if unit := w.j.units[u.name]; !unit.open {
			w.finds("the keys of %s stay dead: %+v", u.name, *unit)
		}
		u.down[0] = !u.down[0]
		w.rust.event(u, "press", u.gen, Press{Control: ControlKey, Down: u.down[0]})
		w.quietly(time.Millisecond, never)
	}
}

func (w *world) inTime(id Count) bool { return w.c.run != nil && w.c.run.ping.id == id }

func (w *world) plays(moves int) (problem string) {
	defer func() {
		switch p := recover().(type) {
		case nil:
		case wrong:
			problem = string(p)
		default:
			problem = fmt.Sprintf("a panic: %v", p)
			panic(p)
		}
	}()
	w.feed(startAsked{})
	for range moves {
		w.moves()
	}
	w.endsWell()
	return ""
}
