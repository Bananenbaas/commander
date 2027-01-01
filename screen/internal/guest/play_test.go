// SPDX-License-Identifier: GPL-2.0-or-later

package guest

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

var u3, u4 = Use{"u3", 1}, Use{"u4", 1}

const done = `"result":{}`

func fail(code Code) string { return fmt.Sprintf(`"error":{"code":"%s","detail":""}`, code) }

func alive(critical time.Duration) string {
	return fmt.Sprintf(`"result":{"units":1,"critical_ms":%d}`, critical.Milliseconds())
}

type play struct {
	*testing.T
	c     *core
	began time.Time
	now   time.Time
	wake  time.Time
	run   runNo

	did     []string
	lines   []writeLine
	written bool
	answers map[caller]reply

	blocked   bool
	slowKeys  bool
	keysAsked int
}

func newPlay(t *testing.T) *play {
	at := time.Unix(1000, 0)
	return &play{T: t, c: newCore(setup{level: LevelInfo, keeps: true, encode: write}), began: at, now: at, written: true, answers: map[caller]reply{}}
}

func (p *play) happens(what happened) {
	p.Helper()
	p.takes(p.c.step(p.now, what))
	for range 100 {
		switch {
		case !p.written && !p.blocked:
			p.written = true
			p.takes(p.c.step(p.now, lineWritten{inRun{p.run}, nil}))
		case p.keysAsked > p.c.told && !p.slowKeys:
			p.takes(p.c.step(p.now, keysTold{p.keysAsked}))
		case !p.wake.IsZero() && !p.wake.After(p.now):
			p.takes(p.c.step(p.now, tick{}))
		default:
			return
		}
	}
	p.Fatalf("it goes on without an end: %q", p.did)
}

func (p *play) passes(d time.Duration) {
	p.Helper()
	for end := p.now.Add(d); ; {
		if p.wake.IsZero() || p.wake.After(end) {
			p.now = end
			return
		}
		p.now = later(p.now, p.wake)
		p.happens(tick{})
	}
}

func (p *play) takes(deeds []deed) {
	p.Helper()
	for _, d := range deeds {
		text := ""
		switch d := d.(type) {
		case wakeAt:
			p.wake = d.at
		case answerTo:
			if _, twice := p.answers[d.who]; twice {
				p.Error("two answers to one caller")
			}
			p.answers[d.who] = d.reply
		case tellWhenDone:
			p.keysAsked = d.n
		case writeLine:
			if !p.written {
				p.Error("two lines at once")
			}
			p.written = false
			p.lines = append(p.lines, d)
			if m, ok := d.m.(call); ok {
				text = "send " + string(m.name)
			} else {
				text = "reply"
			}
		case checkFile:
			p.run = d.run
			text = "check"
		case startProcess:
			text = "start"
		case dropFile:
			text = "drop"
		case closeInput:
			text = "close"
		case endProcess:
			text = "end"
		case freeProcess:
			text = "free"
		case tellPress:
			text = fmt.Sprintf("%s %d %v", d.of.Unit, d.p.Index, d.p.Down)
		case tellRelease:
			text = "release " + string(d.unit)
		case tellNow:
			text = "now " + string(d.now.Phase)
		case tellStatus:
			text = "device " + string(d.s.State)
		case tellListed:
			text = fmt.Sprintf("listed in %d: %v", d.run, d.err)
		case tellBlamed:
			text = "blamed " + d.usb
		}
		if text != "" {
			p.did = append(p.did, text)
		}
	}
}

func (p *play) want(what string, want ...string) {
	p.Helper()
	if !slices.Equal(p.did, want) {
		p.Errorf("%s: %q, want %q", what, p.did, want)
	}
	p.did = nil
}

func (p *play) wantNo(what string, words ...string) {
	p.Helper()
	for _, word := range words {
		if slices.Contains(p.did, word) {
			p.Errorf("%s: %q, and that has %q", what, p.did, word)
		}
	}
	p.did = nil
}

func (p *play) has(what, word string) {
	p.Helper()
	if !slices.Contains(p.did, word) {
		p.Errorf("%s: %q, and %q isn't there", what, p.did, word)
	}
	p.did = nil
}

func (p *play) says(text string) {
	p.Helper()
	m, wrong := read([]byte(text), fromRust)
	p.happens(lineRead{inRun{p.run}, m, wrong})
}

func (p *play) breaks() { p.happens(outputEnded{inRun{p.run}, errEnded}) }

func (p *play) dies() {
	p.happens(outputEnded{inRun{p.run}, errEnded})
	p.happens(errorsEnded{inRun{p.run}})
	p.happens(processEnded{inRun{p.run}, nil})
}

func (p *play) last(name callName) Count {
	p.Helper()
	for _, l := range slices.Backward(p.lines) {
		if m, ok := l.m.(call); ok && m.name == name {
			return m.id
		}
	}
	p.Fatalf("no %s was sent", name)
	return 0
}

func (p *play) sent(name callName) (n int) {
	for _, l := range p.lines {
		if m, ok := l.m.(call); ok && m.name == name {
			n++
		}
	}
	return n
}

func (p *play) reply(name callName, rest string) {
	p.Helper()
	p.says(fmt.Sprintf(`{"id":%d,%s}`, p.last(name), rest))
}

func (p *play) checks() {
	p.Helper()
	p.happens(startAsked{})
	p.happens(fileChecked{inRun{p.run}})
}

func (p *play) runs() {
	p.Helper()
	p.happens(startedUp{inRun: inRun{p.run}})
	p.reply("hello", `"result":{"protocol":1,"version":"dev","families":[]}`)
}

func (p *play) asksCall(name callName, of Use, args any, wait time.Duration) caller {
	p.Helper()
	who := make(caller, 1)
	p.happens(callAsked{who, name, of, args, wait})
	return who
}

func (p *play) stops(wait time.Duration) caller {
	p.Helper()
	who := make(caller, 1)
	p.happens(stopAsked{who, WhyQuit, wait})
	return who
}

func (p *play) letsGo(of Use, wait time.Duration) caller {
	p.Helper()
	who := make(caller, 1)
	p.happens(letGoAsked{who, of, wait})
	return who
}

func (p *play) asksUse(unit Unit) caller {
	p.Helper()
	who := make(caller, 1)
	p.happens(useAsked{who, Place{int(p.run), unit}, &Instance{}})
	return who
}

func (p *play) answer(who caller) string {
	r, ok := p.answers[who]
	switch {
	case !ok:
		return "nothing yet"
	case r.err == nil:
		return "yes"
	case codeIn(r.err) != "":
		return string(codeIn(r.err))
	}
	return r.err.Error()
}

func (p *play) wantAnswer(who caller, want string) {
	p.Helper()
	if got := p.answer(who); got != want {
		p.Errorf("the caller got %q, want %q", got, want)
	}
}

func inPlay(t *testing.T) *play {
	t.Helper()
	p := newPlay(t)
	p.checks()
	p.runs()
	p.says(foundLine("u4", "a"))
	p.asksUse("u4")
	p.reply("use", done)
	p.says(statusLine("u4", 1, 2, StateReady))
	p.did = nil
	return p
}

func (p *play) at() time.Duration { return p.now.Sub(p.began) }

func (p *play) endedAt(most time.Duration) time.Duration {
	p.Helper()
	p.did = nil
	for end := p.now.Add(most); p.now.Before(end) && !p.wake.IsZero(); {
		p.passes(max(p.wake.Sub(p.now), 0))
		if slices.Contains(p.did, "end") {
			return p.at()
		}
	}
	p.Errorf("not ended within %v: %q", most, strings.Join(p.did, ", "))
	return 0
}
