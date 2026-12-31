// SPDX-License-Identifier: GPL-2.0-or-later

package guest

import (
	"errors"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/module"
)

const (
	releaseWait   = 5 * time.Second
	stopWait      = time.Second
	endWait       = 2 * time.Second
	endAgain      = time.Hour
	lastWords     = 100 * time.Millisecond
	lastLines     = time.Second
	pingEvery     = 5 * time.Second
	pingEveryHeld = time.Second
	lateMost      = 2
	silentMost    = 15 * time.Second
)

type stage int

const (
	checking stage = iota
	dropping
	starting
	greeting
	running
	freeing
	releasing
	quieting
	saying
	ending
	ended
	clearing
)

type run struct {
	n     runNo
	stage stage
	since time.Time
	due   time.Time
	cause Cause
	stop  bool
	why   Why

	broken   error
	unsent   error
	unsentAt time.Time
	faulted  bool
	quiet    bool
	watched  bool
	slow     bool
	freed    bool
	fence    int
	exit     error
	faults   map[string]string

	line   line
	writes writing
	ping   pings
	uses   []*used
	theirs map[Unit]int
}

type pings struct {
	id    Count
	asked time.Time
	heard time.Time
	late  int
}

func newRun(n runNo, now time.Time) *run {
	return &run{n: n, since: now, theirs: map[Unit]int{}, faults: map[string]string{}}
}

func (r *run) enters(s stage, now time.Time) { r.stage, r.since, r.due = s, now, time.Time{} }

func (r *run) sends() bool { return r.broken == nil && r.unsent == nil }

func (r *run) answers() bool { return r.sends() && (r.faulted || r.ping.late < lateMost) }

func (r *run) until() time.Time { return r.writes.until(r.answers()) }

func (r *run) talks() bool { return r.stage >= running && r.stage < ending && r.sends() }

func (c *core) inRun(what happened) {
	r := c.run
	switch w := what.(type) {
	case fileChecked:
		if r.stage == checking {
			r.enters(starting, c.now)
			c.do(startProcess{inRun{r.n}})
		}
	case startFailed:
		c.note("devices: not started: %v", w.not)
		c.finishes(w.not.cause)
	case startedUp:
		c.ran = true
		c.greets()
	case lineRead:
		c.reads(w)
	case outputEnded:
		c.breaks(w.err)
	case errorLine:
		r.hearsFault(w.text)
		c.limited("the program wrote %.300q", w.text)
	case errorsEnded:
		r.quiet = true
	case lineWritten:
		c.isWritten(w.err)
	case pieceKept:
		c.kept(w)
	case processEnded:
		r.exit = w.exit
		c.isGone(w.exit)
	case processFreed:
		c.finishes(r.cause)
	}
}

func (c *core) nextInRun(j *job) {
	r := c.run
	c.nextCall(j)
	c.nextUse(j)
	if r.unsent != nil && r.broken == nil {
		j.offer(r.unsentAt.Add(lastLines), (*core).readsNoMore, 0)
		if r.stage < ending {
			return
		}
	}
	switch r.stage {
	case running:
		if r.ping.late >= lateMost {
			j.offer(later(r.ping.heard.Add(silentMost), r.until()), (*core).hangs, 0)
		}
		c.nextPing(j)
	case freeing:
		j.offer(later(r.since, r.until()), (*core).releases, 0)
		c.nextPing(j)
	case releasing:
		if r.releasing() {
			j.offer(r.due, (*core).quiets, 0)
		} else {
			j.offer(r.since, (*core).quiets, 0)
		}
	case quieting:
		j.offer(later(r.since, r.until()), (*core).saysStop, 0)
		c.nextPing(j)
	case saying:
		if r.line.holdsTheEnd() {
			j.offer(later(r.since, r.until()), (*core).goesOn, 0)
		}
		j.offer(r.due, (*core).stopIsOver, 0)
	case ending:
		if !r.watched {
			j.offer(r.lastWords(), (*core).watches, 0)
		}
		j.offer(later(r.lastWords(), r.until()), (*core).ends, 0)
		c.nextPing(j)
	case ended:
		j.offer(r.due, (*core).endsAgain, 0)
	case clearing:
		j.offer(r.due, (*core).keysAreSlow, 0)
		if c.told >= r.fence && !r.freed {
			j.offer(r.since, (*core).frees, 0)
		}
	}
}

func (r *run) lastWords() time.Time {
	if r.quiet || r.watched || r.broken == nil {
		return r.since
	}
	return r.since.Add(lastWords)
}

func (c *core) nextPing(j *job) {
	r := c.run
	mayWrite := r.writes.until(true).After(c.now)
	if r.ping.id != 0 || r.stage != running && !mayWrite {
		return
	}
	every := pingEvery
	if mayWrite || c.keys.anyDown() {
		every = pingEveryHeld
	}
	j.offer(r.ping.asked.Add(every), (*core).pings, 0)
}

func (c *core) pings(int) {
	r := c.run
	r.ping.asked = c.now
	if !r.sends() || r.line.closing {
		return
	}
	id, err := c.ask(ask{name: "ping", args: Nothing{}})
	if err != nil {
		c.pingIsLate()
		return
	}
	r.ping.id = id
}

func (c *core) pingIsLate() {
	r := c.run
	r.ping.id = 0
	r.ping.late++
	c.keys.letGoOfWhatIsDown("the program is late")
	if r.ping.late >= lateMost {
		c.dropSaves(failure(CodeBusy, "the program is late"))
	}
}

func (c *core) hangs(int) { c.endBegins(CauseHung) }

func (c *core) faults() {
	c.run.faulted = true
	c.run.writes.faults(c.now)
	c.dropSaves(errFaulted)
}

func (c *core) greets() {
	r := c.run
	r.ping.asked, r.ping.heard = c.now, c.now
	if r.stop {
		c.noMoreSaves()
		c.becomes(Now{Phase: module.Stopping})
		r.enters(quieting, c.now)
		return
	}
	r.enters(greeting, c.now)
	_, err := c.ask(ask{name: "hello", args: Hello{Protocol: protocol, Log: c.o.level, Families: c.o.families, Skip: c.skip}})
	if err != nil {
		c.note("devices: %v", err)
		c.endBegins(CauseBadHello)
	}
}

func (c *core) greeted(got any, err error) {
	r := c.run
	if r.stage != greeting {
		return
	}
	var f Fail
	switch {
	case err == nil:
	case errors.Is(err, errLate):
		c.endBegins(CauseNoHello)
		return
	case errors.As(err, &f) && f.Code == CodeOtherCopy:
		c.endBegins(CauseOtherCopy)
		return
	case errors.As(err, &f) && f.Code == CodeProtocol:
		c.endBegins(CauseProtocol)
		return
	default:
		c.note("devices: %v", err)
		c.endBegins(CauseBadHello)
		return
	}
	w := got.(Welcome)
	if w.Protocol != protocol {
		c.endBegins(CauseProtocol)
		return
	}
	c.note("devices: version %q runs, with %q", w.Version, w.Families)
	r.enters(running, c.now)
	r.ping.asked, r.ping.heard = c.now, c.now
	c.becomes(Now{Phase: module.Running})
}

func (c *core) stopRun(why Why) {
	r := c.run
	if r.stop {
		return
	}
	r.stop, r.why = true, why
	switch {
	case r.stage == checking:
		r.enters(dropping, c.now)
		c.do(dropFile{inRun{r.n}})
		c.becomes(Now{Phase: module.Stopping})
		return
	case r.stage == starting:
		return
	}
	c.keys.stop("the program is told to stop")
	c.noMoreSaves()
	for _, u := range r.uses {
		c.usedStops(u)
	}
	if r.stage < ending {
		c.becomes(Now{Phase: module.Stopping})
		r.enters(freeing, c.now)
		c.asksReleases()
	}
}

func (c *core) noMoreSaves() {
	c.run.writes.noMore(c.run.line.last)
	c.dropSaves(failure(CodeStopping, "the program is told to stop"))
}

func (c *core) releases(int) {
	r := c.run
	r.enters(releasing, c.now)
	r.due = c.now.Add(releaseWait)
}

func (c *core) quiets(int) {
	r := c.run
	for _, u := range r.uses {
		c.note("devices: %s is still in use", u.of.Unit)
	}
	r.enters(quieting, c.now)
}

func (c *core) saysStop(int) {
	r := c.run
	r.enters(saying, c.now)
	r.due = c.now.Add(stopWait)
	if _, err := c.ask(ask{name: "stop", args: Stop{r.why}}); err != nil {
		c.note("devices: %v", err)
	}
	c.closesInput()
}

func (c *core) stopIsOver(int) { c.endBegins("") }

func (c *core) endBegins(cause Cause) {
	r := c.run
	if r.stop {
		cause = ""
	}
	r.cause = cause
	r.enters(ending, c.now)
	c.keys.end()
	c.asked++
	r.fence = c.asked
	c.do(tellWhenDone{r.fence})
	c.sleepersEnd(errEnded)
	c.noMoreSaves()
	c.becomes(Now{Phase: module.Stopping, Cause: cause})
	if r.sends() && !r.line.closing && r.until().After(c.now) {
		c.asksReleases()
	}
	c.saysThatItWaits()
}

func (c *core) saysThatItWaits() {
	if r := c.run; r.stage == ending && r.until().After(c.now) {
		c.isSlow()
	}
}

func (c *core) isSlow() {
	r := c.run
	if r.slow {
		return
	}
	r.slow = true
	c.becomes(Now{Phase: module.StillStopping, Cause: r.cause})
	for _, u := range r.uses {
		c.becomesIn(u, Status{State: StateStillStopping})
	}
}

func (c *core) sendsNoMore(err error) {
	r := c.run
	if !r.sends() {
		return
	}
	r.unsent, r.unsentAt = err, c.now
	c.note("devices: nothing can be written anymore: %v", err)
	c.keys.stop("nothing can be written anymore")
}

func (c *core) readsNoMore(int) { c.breaks(c.run.unsent) }

func (c *core) breaks(err error) {
	r := c.run
	if r.broken != nil {
		return
	}
	r.broken = err
	c.do(hangUp{inRun{r.n}})
	if r.stage < ending {
		c.endBegins(CauseEnded)
	}
	if r.stage == ending {
		c.note("devices: the connection ended: %v", err)
	}
	c.endCalls()
}

func (c *core) watches(int) {
	c.run.watched = true
	c.do(watchExit{inRun{c.run.n}})
}

func (c *core) ends(int) {
	r := c.run
	if !r.watched {
		c.watches(0)
	}
	r.enters(ended, c.now)
	r.due = c.now.Add(endWait)
	c.do(endProcess{inRun{r.n}})
}

func (c *core) endsAgain(int) {
	r := c.run
	if r.due.Equal(r.since.Add(endWait)) {
		c.note("devices: the program still runs %v after it was ended", endWait)
	}
	c.isSlow()
	r.due = c.now.Add(endAgain)
	c.do(endProcess{inRun{r.n}})
}

func (c *core) isGone(exit error) {
	r := c.run
	c.breaks(errEnded)
	c.note("devices: the program has ended: %v", exit)
	state := StateSilent
	if r.stop {
		state = StateClosed
	}
	for len(r.uses) > 0 {
		c.closesUse(r.uses[0], state)
	}
	r.enters(clearing, c.now)
	r.due = c.now.Add(endWait)
}

func (c *core) keysAreSlow(int) {
	c.isSlow()
	c.run.due = time.Time{}
}

func (c *core) frees(int) {
	c.run.freed = true
	c.do(freeProcess{inRun{c.run.n}})
}
