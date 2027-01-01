// SPDX-License-Identifier: GPL-2.0-or-later

package guest

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/module"
)

type wrong string

func (w *world) finds(format string, args ...any) { panic(wrong(fmt.Sprintf(format, args...))) }

const roomToAnswer = 2 * time.Second

type judge struct {
	units    map[Unit]*judgedUnit
	asleep   bool
	sleepNo  int
	opens    map[Count]bool
	pings    map[Count]time.Duration
	saves    []judgedSave
	writes   bool
	toldTo   time.Time
	toldAt   time.Time
	by       Count
	ends     bool
	after    Count
	limit    time.Time
	slept    Count
	sleptAt  time.Time
	savedTo  map[Count]Use
	lost     map[Unit]judgedLost
	releases map[Count]Use
	released map[Use]bool
	told     map[Use]bool
	pingAt   time.Duration
	answered time.Duration
	saved    time.Duration
	slow     time.Duration
	woke     time.Duration
	heard    time.Duration
	heardAt  time.Time
	broke    time.Duration
	unread   time.Duration
	isBroken bool
	faulted  bool
	held     time.Duration
	pinged   time.Duration
	alive    time.Duration
	until    time.Time
	busy     time.Duration
	hold     bool
	lastID   Count
	closed   bool
	ended    bool
	stopped  bool
	stopAt   time.Duration
	said     bool
	failed   bool
	blocked  bool
	bound    map[*Instance]*judgedUse
	lists    int
	untold   int
	expects  *Press
	faults   map[uint32]string
	skips    map[Count][]string
	exit     uint32
	mustLet  Unit
	letAll   bool
}

type judgedUnit struct {
	n     Count
	gen   Count
	open  bool
	left  bool
	down  map[Key]bool
	isNew bool
}

type judgedSave struct {
	id      Count
	wait    time.Duration
	began   time.Time
	written time.Time
	isTold  bool
}

type judgedLost struct {
	gen         Count
	guess, most time.Time
}

type judgedUse struct {
	of       Use
	run      runNo
	stopping bool
	letGo    bool
	over     bool
	last     State
}

func newJudge() judge {
	return judge{units: map[Unit]*judgedUnit{}, opens: map[Count]bool{}, pings: map[Count]time.Duration{}, bound: map[*Instance]*judgedUse{}, savedTo: map[Count]Use{}, lost: map[Unit]judgedLost{}, releases: map[Count]Use{}, released: map[Use]bool{}, told: map[Use]bool{}, faults: map[uint32]string{}, skips: map[Count][]string{}}
}

func (j *judge) newRun() {
	bound, lists := j.bound, j.lists
	*j = newJudge()
	j.bound, j.lists = bound, lists
}

func (j *judge) protects(answers bool) time.Time {
	var end time.Time
	switch {
	case j.writes && answers:
		end = j.toldAt.Add(writingMost)
	case j.writes:
		end = j.toldTo
	}
	if !j.limit.IsZero() && end.After(j.limit) {
		end = j.limit
	}
	for _, s := range j.saves {
		from := s.written
		if from.IsZero() {
			from = s.began
		}
		switch {
		case answers:
			end = later(end, from.Add(writingMost))
		case !s.isTold:
			end = later(end, from.Add(max(s.wait, roomToAnswer)))
		}
	}
	for _, l := range j.lost {
		if answers {
			end = later(end, l.most)
		} else {
			end = later(end, l.guess)
		}
	}
	return end
}

func (j *judge) isWritten(id Count, now time.Time, awake time.Duration) {
	for i := range j.saves {
		if j.saves[i].id == id {
			j.saves[i].written, j.saved = now, awake
		}
	}
}

func (j *judge) noMore(last Count) {
	if !j.ends {
		j.ends, j.after = true, last
	}
}

func (j *judge) loses(m answer) {
	got, err := m.to("save")
	if err != nil || got.(Saved).Outcome != OutcomeUnknown || m.id > j.slept {
		return
	}
	of, isSave := j.savedTo[m.id]
	if !isSave {
		return
	}
	now := judgedLost{of.Gen, j.protects(false), j.sleptAt.Add(writingMost)}
	if l, before := j.lost[of.Unit]; before {
		now.guess, now.most = later(l.guess, now.guess), later(l.most, now.most)
	}
	j.lost[of.Unit] = now
}

func (j *judge) oversleeps(slept time.Duration, now time.Time) {
	for unit, l := range j.lost {
		j.lost[unit] = judgedLost{l.gen, l.guess.Add(slept), l.most.Add(slept)}
	}
	j.slept, j.sleptAt = j.lastID, now
	times := []*time.Time{&j.toldTo, &j.toldAt, &j.limit}
	for i := range j.saves {
		times = append(times, &j.saves[i].began, &j.saves[i].written)
	}
	for _, at := range times {
		if !at.IsZero() {
			*at = at.Add(slept)
		}
	}
}

func (j *judge) anyDown() bool {
	for _, u := range j.units {
		if len(u.down) > 0 {
			return true
		}
	}
	return false
}

func (w *world) awake() time.Duration { return w.now.Sub(w.began) - w.leaped }

func (w *world) counted() time.Duration { return w.now.Sub(w.began) - w.seen }

func (w *world) answers() bool {
	j, now := &w.j, w.counted()
	switch {
	case j.isBroken:
		return false
	case j.faulted, now-j.alive < roomToAnswer:
		return true
	}
	for _, at := range j.pings {
		if now-at >= time.Second-slack {
			return false
		}
	}
	return w.awake()-j.slow > roomToAnswer
}

func (w *world) mayAnswer() bool {
	j := &w.j
	switch {
	case j.isBroken:
		return false
	case j.faulted, w.c.run != nil && w.c.run.line.closing:
		return true
	}
	return w.awake()-max(j.answered, j.saved, j.woke) <= 3*time.Second+5*slack
}

func (w *world) judgeBefore(what happened) {
	j := &w.j
	j.expects, j.mustLet, j.letAll = nil, "", false
	if of, ok := what.(interface{ number() runNo }); ok && (of.number() != w.runs || w.c.run == nil) {
		return
	}
	switch e := what.(type) {
	case startedUp:
		j.newRun()
		j.heard, j.heardAt, j.pinged, j.answered, j.alive = w.awake(), w.now, w.awake(), w.awake(), w.counted()
		if w.stopAsked {
			j.stopped, j.stopAt = true, w.awake()
			j.noMore(0)
		}
	case lineRead:
		w.judgeLine(e)
	case outputEnded:
		w.judgeBroken()
	case lineWritten:
		w.written[w.wrote] = w.now
		j.isWritten(w.wrote, w.now, w.awake())
		j.blocked = j.blocked || w.now.Sub(w.lineAt) >= stopWait-slack
		if e.err != nil {
			w.judgeBroken()
		}
	case errorLine:
		var code uint32
		var name string
		if n, _ := fmt.Sscanf(e.text, "fault %x %s", &code, &name); n == 2 {
			j.faults[code] = name
		}
	case processEnded:
		if code, isCode := e.exit.(exited); isCode {
			j.exit = uint32(code)
		}
	case listAsked:
		if w.c.run != nil {
			j.skips[w.c.run.line.last+1] = w.skip
		}
	case skipAsked:
		w.skip = e.numbers
	case againAsked:
		w.failures = nil
	case stopAsked:
		if w.life != module.Stopped && w.proc != nil && !j.stopped {
			j.stopped, j.stopAt = true, w.awake()
			if !j.ends && w.c.run != nil {
				j.noMore(w.c.run.line.last)
			}
		}
		for _, u := range j.bound {
			u.stopping = true
		}
		j.letAll = true
	case letGoAsked:
		if u := j.units[e.of.Unit]; u != nil && u.gen == e.of.Gen {
			u.left, u.open = true, false
			j.mustLet = e.of.Unit
		}
		for _, u := range j.bound {
			if u.of == e.of {
				u.stopping, u.letGo = true, true
			}
		}
	case callAsked:
		if e.name == "sleep" && w.c.run != nil && w.c.run.talks() {
			j.asleep = true
			w.shuts()
			clear(j.opens)
			w.asks[e.who].needs = w.keysIn
			j.sleepNo = w.asks[e.who].no
		}
	}
}

func (w *world) shuts() {
	w.j.letAll = true
	for _, u := range w.j.units {
		u.open = false
	}
}

func (w *world) judgeBroken() {
	j := &w.j
	if !j.isBroken {
		j.isBroken, j.broke, j.unread = true, w.awake(), w.counted()
	}
	w.shuts()
}

func (w *world) judgeLine(e lineRead) {
	j := &w.j
	if e.wrong != nil {
		j.letAll = true
		return
	}
	j.heard, j.heardAt = w.awake(), w.now
	switch m := e.m.(type) {
	case answer:
		if j.opens[m.id] {
			j.asleep = false
		}
		j.loses(m)
		j.saves = slices.DeleteFunc(j.saves, func(s judgedSave) bool { return s.id == m.id })
		if of, isRelease := j.releases[m.id]; isRelease {
			delete(j.releases, m.id)
			inUse := slices.ContainsFunc(w.usesNow(), func(u *used) bool { return u.of == of })
			if inUse && m.fail != nil && (m.fail.Code == CodeBusy || m.fail.Code == CodeTooLate) {
				j.told[of], j.limit = false, time.Time{}
			}
		}
		if _, isPing := j.pings[m.id]; isPing {
			delete(j.pings, m.id)
			w.judgePing(m)
		}
	case Event:
		if m.Name == "fault" && m.Unit == "" {
			if j.faulted = true; j.writes || len(j.saves) > 0 {
				j.writes, j.toldAt = true, w.now
				w.rust.areKnown(w.now, maxNumber)
			}
		}
		w.judgeLost(m)
		if w.life == module.Running {
			w.judgeEvent(m)
		}
	}
}

func (w *world) judgeLost(e Event) {
	u := w.j.units[e.Unit]
	if u == nil || e.N <= u.n || w.c.run.stage >= ending {
		return
	}
	if s, ok := e.Data.(Status); ok && e.Gen == u.gen && (s.State == StateReady || s.State == StateClosed) {
		delete(w.j.lost, e.Unit)
	}
	if w.life != module.Running {
		u.n = e.N
	}
}

func (w *world) judgePing(m answer) {
	j := &w.j
	if j.ends && j.limit.IsZero() && m.id > j.after {
		j.limit = w.now.Add(writingMost)
	}
	j.answered = w.awake()
	if w.inTime(m.id) {
		j.pinged, j.alive = w.awake(), w.counted()
	}
	got, err := m.to("ping")
	if err != nil {
		return
	}
	newest, left := m.id > j.by, time.Duration(got.(Alive).CriticalMS)*time.Millisecond
	j.by = max(j.by, m.id)
	if left == 0 {
		j.writes = j.writes && !newest
		j.saves = slices.DeleteFunc(j.saves, func(s judgedSave) bool { return s.id < m.id })
		return
	}
	w.rust.areKnown(w.now, m.id)
	end := w.now.Add(max(left, roomToAnswer))
	if j.writes && !newest {
		end = later(end, j.toldTo)
	}
	j.writes, j.toldTo, j.toldAt = true, end, w.now
	for i := range j.saves {
		j.saves[i].isTold = j.saves[i].isTold || newest && j.saves[i].id < m.id
	}
}

func (w *world) judgeEvent(e Event) {
	j := &w.j
	if e.Unit == "" {
		if e.Name == "fault" {
			w.shuts()
		}
		return
	}
	u := j.units[e.Unit]
	if u == nil {
		if e.Name == EventFound {
			j.units[e.Unit] = &judgedUnit{n: e.N, down: map[Key]bool{}}
			j.untold++
		}
		return
	}
	if e.N != u.n+1 {
		j.mustLet = e.Unit
	}
	if e.N <= u.n {
		return
	}
	u.n = e.N
	if e.Gen != 0 && e.Gen != u.gen {
		return
	}
	switch data := e.Data.(type) {
	case Status:
		if data.State == StateReady {
			u.open = !u.left && !j.asleep && !j.isBroken
			return
		}
		u.open, j.mustLet = false, e.Unit
		u.left = u.left || data.State == StateClosed
	case Fault:
		u.open, j.mustLet = false, e.Unit
	case Nothing:
		u.open, u.left, j.mustLet = false, true, e.Unit
		u.isNew = true
		j.untold++
	case Press:
		if u.open {
			j.expects = &data
		}
	}
}

func (w *world) judgeDeed(d deed) {
	j := &w.j
	switch d := d.(type) {
	case tellPress:
		w.judgePress(d)
	case tellRelease:
		if u := j.units[d.unit]; u != nil {
			clear(u.down)
		}
	case checkFile:
		if w.proc != nil {
			w.finds("a second program is prepared")
		}
		if w.stopAsked || w.takenOver {
			w.finds("a start after a stop or a takeover")
		}
	case startProcess:
		if w.stopAsked || w.takenOver || w.proc.alive {
			w.finds("started after a stop or a takeover, or twice")
		}
	case writeLine:
		w.judgeWrite(d)
	case closeInput:
		w.judgeProtected("the input is closed")
		if j.closed || w.line != nil {
			w.finds("the input is closed twice, or during a write")
		}
		j.closed = true
	case endProcess:
		if !j.ended && j.stopped && !j.isBroken && !j.failed && !j.blocked && !j.said && w.line == nil {
			w.finds("ended, and nobody said stop")
		}
		w.judgeProtected("the program is ended")
		j.ended = true
	case freeProcess:
		if w.proc.alive {
			w.finds("a program that runs is freed")
		}
	case tellNow:
		w.judgeNow(d.now)
	case tellStatus:
		w.judgeStatus(d)
	case answerTo:
		w.judgeAnswer(d)
	case tellEvent:
		w.judgeTold(d.e)
	case tellListed:
		w.judgeListed(d)
	case tellBlamed:
		w.judgeBlamed(d)
	}
}

func (w *world) judgeTold(e Event) {
	if e.Place() != (Place{int(w.runs), e.Unit}) {
		w.finds("%s of %s says that it is from %+v, and this is program %d", e.Name, e.Unit, e.Place(), w.runs)
	}
	if e.Name == EventFound || e.Name == EventGone {
		w.j.untold = max(w.j.untold-1, 0)
	}
}

func (w *world) judgeListed(d tellListed) {
	if w.j.lists--; w.j.lists < 0 {
		w.finds("a list is told that nobody asked for, or twice")
	}
	if d.run != int(w.runs) {
		w.finds("the list is from program %d, and this is %d", d.run, w.runs)
	}
	if d.err == nil && w.j.untold > 0 {
		w.finds("the list is told before %d devices that came or went", w.j.untold)
	}
}

func (w *world) judgePress(d tellPress) {
	j := &w.j
	if j.expects == nil || *j.expects != d.p {
		w.finds("a press of %s that must not get through", d.of.Unit)
	}
	j.expects = nil
	u := j.units[d.of.Unit]
	if d.of.Unit == j.mustLet && len(u.down) > 0 {
		w.finds("a press of %s before the release", d.of.Unit)
	}
	j.mustLet = ""
	key := Key{d.p.Control, d.p.Index}
	if !d.p.Down {
		delete(u.down, key)
		return
	}
	if !j.anyDown() {
		j.held = w.awake()
	}
	u.down[key] = true
}

func (w *world) judgeProtected(what string) {
	if until := w.j.protects(w.answers()); until.After(w.now) && w.proc.alive && !w.j.ended {
		w.finds("%s %v before the time of a stored write is over", what, until.Sub(w.now))
	}
}

func (w *world) judgeWrite(d writeLine) {
	j := &w.j
	if w.line != nil || j.closed || j.isBroken {
		w.finds("a line while another one is written, after the end of the input, or into a broken pipe")
	}
	m, ok := d.m.(call)
	if !ok {
		return
	}
	if m.id <= j.lastID {
		w.finds("call %d is written after call %d", m.id, j.lastID)
	}
	j.lastID = m.id
	var a asked
	for _, open := range w.c.run.line.open {
		if open.id == m.id {
			a = open
		}
	}
	if r := w.asks[a.who]; r != nil {
		r.id = m.id
	}
	switch m.name {
	case "hello":
		w.judgeSkip(m.name, m.args.(Hello).Skip, w.skip)
	case "devices_changed":
		w.judgeSkip(m.name, m.args.(Changed).Skip, j.skips[m.id])
	case "use":
		if r := w.asks[a.who]; r != nil && r.what.(useAsked).at.Run != int(w.runs) {
			w.finds("a use of an earlier program is written")
		}
	case "save":
		if j.stopped || j.faulted || w.life != module.Running {
			w.finds("a save is written after the stop began, or after a fault")
		}
		j.saves = append(j.saves, judgedSave{id: m.id, wait: time.Duration(m.within) * time.Millisecond, began: w.now})
		j.saved = w.awake()
		j.savedTo[m.id] = m.of
	case "ping":
		j.pings[m.id], j.pingAt = w.counted(), w.awake()
	case "release":
		if j.after = max(j.after, m.id); !j.told[m.of] {
			j.limit = time.Time{}
		}
		j.releases[m.id], j.released[m.of], j.told[m.of] = m.of, true, true
	case "stop":
		j.said = true
		w.cuts("stop is said", w.forgotten())
		w.judgeProtected("stop is said")
	case "sleep", "wake":
		r := w.asks[a.who]
		if r == nil {
			w.finds("a %s that nobody asked for", m.name)
		}
		if r.no >= j.sleepNo {
			j.opens[m.id] = true
		}
		if m.name == "sleep" && w.keysOut < r.needs {
			w.finds("sleep is written before the keys were let go")
		}
	}
}

func (w *world) judgeReleases() {
	r := w.c.run
	if r == nil || !w.j.stopped || w.j.isBroken || r.line.closing || w.j.ended || w.line != nil || len(r.line.queue) > 0 {
		return
	}
	for _, u := range r.uses {
		if !w.j.released[u.of] && u.again.IsZero() {
			w.finds("a stop was asked, and nobody asks %s to close", u.of.Unit)
		}
	}
}

func (w *world) judgeAsking() {
	j, now := &w.j, w.awake()
	if w.line != nil || w.c.run != nil && len(w.c.run.line.queue) > 0 {
		j.slow = now
	}
	quiet := now - max(j.pingAt, j.saved, j.slow, j.answered, j.woke)
	if w.life == module.Running && !j.isBroken && !j.stopped && quiet > time.Second+3*slack && j.protects(true).After(w.now) {
		w.finds("a write may run, and nobody asked for %v", quiet)
	}
}

func (w *world) judgeBlamed(d tellBlamed) {
	if w.blamed != "" || d.usb == "" {
		w.finds("blamed twice, or nobody is: %+v", d)
	}
	w.blamed = d.usb
}

func (w *world) judgeEnd(n Now) {
	want := ""
	if n.Cause == CauseEnded && !w.j.stopped {
		want = w.j.faults[w.j.exit]
	}
	if w.blamed != want {
		w.finds("the program ended with %x after %v, and %q is blamed, want %q", w.j.exit, w.j.faults, w.blamed, want)
	}
	w.blamed = ""
	if n.Cause == "" || n.Cause.nothingRan() {
		w.failures = nil
		return
	}
	w.failures = append(slices.DeleteFunc(w.failures, func(at time.Time) bool { return w.now.Sub(at) >= 10*time.Minute }), w.now)
	if n.Off != (len(w.failures) > 3) {
		w.finds("off: %v, after %d ends since somebody asked for another try", n.Off, len(w.failures))
	}
	if n.Off {
		w.failures = nil
	}
}

func (w *world) judgeSkip(name callName, skip, want []string) {
	if !slices.Equal(skip, want) {
		w.finds("%s skips %q, and it was asked to skip %q", name, skip, want)
	}
}

func (w *world) judgeNow(n Now) {
	j := &w.j
	if n.Phase == module.Stopped {
		w.judgeEnd(n)
	}
	if n.Cause == CauseHung && n.Phase == module.Stopping {
		if silent := w.now.Sub(later(j.heardAt, w.sleptAt)); silent < silentMost {
			w.finds("hung after %v", silent)
		}
	}
	j.failed = j.failed || n.Phase == module.Stopping && n.Cause != ""
	if n.Phase == module.Stopping && !j.ends && w.c.run != nil {
		j.noMore(w.c.run.line.last)
	}
	w.life = n.Phase
}

func (w *world) judgeStatus(d tellStatus) {
	u := w.j.bound[d.to]
	if u == nil {
		u = &judgedUse{of: Use{w.usedUnit, w.c.gen}, run: w.runs}
		w.j.bound[d.to] = u
		if unit := w.j.units[w.usedUnit]; unit != nil {
			unit.gen, unit.open, unit.left = w.c.gen, false, false
			w.j.mustLet = w.usedUnit
		}
	}
	if u.over {
		w.finds("%s says %s after its end", u.of.Unit, d.s.State)
	}
	allowed := []State{StateStopping, StateStillStopping, StateClosed}
	if u.stopping && !slices.Contains(allowed, d.s.State) {
		w.finds("%s says %s after a stop was asked", u.of.Unit, d.s.State)
	}
	u.last = d.s.State
	if u.last == StateClosed {
		w.isOver(u)
	}
}

func (w *world) isOver(u *judgedUse) {
	u.over = true
	if unit := w.j.units[u.of.Unit]; unit != nil && unit.gen == u.of.Gen {
		unit.open, unit.left = false, true
	}
}

func (w *world) judgeUses() {
	for to, u := range w.j.bound {
		if u.over || slices.ContainsFunc(w.usesNow(), func(now *used) bool { return now.to == to }) {
			continue
		}
		if u.last != StateSilent || u.stopping {
			w.finds("%s is gone, and the last it said is %s", u.of.Unit, u.last)
		}
		w.isOver(u)
	}
}

func (w *world) usesNow() []*used {
	if w.c.run == nil {
		return nil
	}
	return w.c.run.uses
}

func (w *world) judgeAnswer(d answerTo) {
	r := w.asks[d.who]
	if r == nil {
		w.finds("a caller gets a second answer, or one that nobody asked for: %v", d.reply)
	}
	delete(w.asks, d.who)
	isOpen := func(of Use, run runNo) bool {
		if w.proc == nil || !w.proc.alive || run != w.runs {
			return false
		}
		u := w.rust.unit(of.Unit)
		return u != nil && u.open && u.gen == of.Gen
	}
	if errors.Is(d.err, errEnded) {
		w.judgeUnread(r)
	}
	switch a := r.what.(type) {
	case stopAsked:
		if d.err != nil {
			return
		}
		if w.proc != nil || w.keysOut < w.keysIn {
			w.finds("stopped, and something is still there")
		}
	case letGoAsked:
		if d.err == nil && isOpen(a.of, r.run) {
			w.finds("%s is said to be let go, and it is open", a.of.Unit)
		}
	case useAsked:
		if d.err == nil {
			of := d.got.(Use)
			w.given = append(w.given, given{of, r.run})
			return
		}
		if u := w.j.bound[a.to]; u != nil && !errors.Is(d.err, errEnded) && isOpen(u.of, u.run) {
			w.finds("%s can't be used, and it is open: %v", a.at.Unit, d.err)
		}
	}
}

func (w *world) judgeUnread(r *request) {
	if r.id == 0 || r.run != w.runs || w.proc == nil || w.proc.outEnded || w.proc.watched || w.counted()-w.j.unread >= time.Second {
		return
	}
	for _, l := range w.rust.lines {
		if m, ok := l.(lineRead).m.(answer); ok && m.id == r.id {
			w.finds("the answer to call %d is there, and the caller hears that the connection has ended", r.id)
		}
	}
}

func (w *world) judgeAfter() {
	j := &w.j
	if j.expects != nil {
		w.finds("a press that must get through doesn't: %+v", *j.expects)
	}
	for name, u := range j.units {
		if len(u.down) > 0 && (j.letAll || name == j.mustLet || w.life != module.Running) {
			w.finds("a key of %s stays down", name)
		}
		if u.isNew {
			delete(j.units, name)
		}
	}
	w.judgeUses()
	w.judgeReleases()
	now := w.awake()
	if j.anyDown() && now-max(j.held, j.pinged) > 2*time.Second+slack {
		w.finds("a key is held for %v without a sign of life", now-max(j.held, j.pinged))
	}
	w.judgeTime(now)
	for _, r := range w.asks {
		if now > r.due+slack {
			w.finds("a caller waits %v too long: %+v", now-r.due, r.what)
		}
	}
	w.judgeAsking()
	j.until = j.protects(w.mayAnswer())
	j.hold = j.until.After(w.now)
}

func (w *world) judgeTime(now time.Duration) {
	j := &w.j
	if j.hold {
		j.busy = max(j.busy, min(j.until.Sub(w.began)-w.leapedBefore, now))
	}
	if w.proc == nil || !w.proc.started || w.proc.told || j.ended {
		return
	}
	switch {
	case j.isBroken:
		if now > max(max(j.broke, j.woke)+time.Second+lastWords, j.busy)+slack {
			w.finds("not ended %v after the connection broke", now-j.broke)
		}
	case j.stopped:
		if now > max(j.stopAt, j.busy)+releaseWait+stopWait+3*slack {
			w.finds("not ended %v after the stop", now-j.stopAt)
		}
	default:
		if now > max(j.heard+silentMost, j.busy)+slack {
			w.finds("not ended after %v of silence", now-j.heard)
		}
	}
}
