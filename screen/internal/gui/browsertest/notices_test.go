// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"strings"
	"testing"
	"time"
)

const (
	restore       = "notice:putProfilesBack"
	keep          = "notice:keepAsIs"
	owedAgain     = "notice:saveToKB7"
	changedNotice = "The KB7 no longer has your Commander settings. Other software changed it, or it was reset. / Restore Commander settings / Keep the KB7 as it is"
	owedNotice    = "The KB7 doesn't have your changes yet. It will get them when it responds again. / Try again"
	replug        = " / Close the menu on the KB7's screen. If that doesn't help, unplug the KB7 and plug it back in. / Try again / Close"
)

func (p *page) busy(when string, want ...string) {
	p.t.Helper()
	same(p.t, "the busy controls "+when, p.seen().Busy, want)
}

func (p *page) notices(when string, want ...string) {
	p.t.Helper()
	same(p.t, "the notices "+when, p.seen().Notices, want)
}

func TestNoticeChoiceTaken(t *testing.T) {
	each(t, map[string]struct{ key, asks, state string }{
		"restore": {restore, `putProfilesBack {"device":"kb7"}`, "saved"},
		"keep":    {keep, `keepAsIs {"device":"kb7"}`, "rest as is"},
	}, func(t *testing.T, c struct{ key, asks, state string }) {
		p := open(t, screen{state: "changed"})
		p.notices("at first", changedNotice)
		p.fromNow()
		p.click(keyed(c.key))
		p.busy("right after the click", restore, keep)
		p.forward(time.Second)
		p.busy("while the state says nothing", restore, keep)
		p.click(keyed(c.key))
		p.become("changed, applying")
		p.forward(time.Second)
		p.dialog("during the work", atWork)
		p.busy("during the work", restore, keep)
		p.become(c.state)
		p.forward(time.Second)
		p.dialog("after the work", "")
		p.notices("after the work")
		p.focus("after the work", "tab:buttons")
		same(t, "the calls", p.asked("putProfilesBack", "keepAsIs"), []string{c.asks})
	})
}

func TestNoticeChoiceRefused(t *testing.T) {
	each(t, map[string]struct {
		key, call, lead, reason string
		plan                    object
	}{
		"restore": {restore, "putProfilesBack", "Could not restore the Commander settings. ", "The drive is full.", object{"file": "save.failed"}},
		"keep":    {keep, "keepAsIs", "Could not keep the KB7 as it is. ", "Something broke.", object{"error": "keepAsIs: something broke"}},
	}, func(t *testing.T, c struct {
		key, call, lead, reason string
		plan                    object
	}) {
		p := open(t, screen{state: "changed"})
		p.next(c.call, c.plan)
		p.next(c.call, c.plan)
		p.fromNow()
		p.click(keyed(c.key))
		p.forward(ms(10))
		p.dialog("after the refusal", c.lead+c.reason+replug)
		p.click(dialogGo)
		p.forward(ms(200))
		p.dialog("after the next refusal", c.lead+c.reason+replug)
		same(t, "the calls", len(p.asked(c.call)), 2)
		p.click(dialogCancel)
		p.dialog("after Close", "")
		p.busy("after Close")
		p.notices("after Close", changedNotice)
		p.focus("after Close", c.key)
	})
}

func TestNoticeChoiceNeverShown(t *testing.T) {
	p := open(t, screen{state: "changed"})
	p.click(keyed(restore))
	p.forward(ms(14900))
	p.busy("after 14.9 s", restore, keep)
	p.become("changed")
	p.busy("after a state without the work", restore, keep)
	p.forward(ms(200))
	p.busy("after 15.1 s")
	p.dialog("in the end", "")
	p.notices("in the end", changedNotice)
}

func TestNoticeChoiceEndsInAnError(t *testing.T) {
	const oldError = "Could not restore the Commander settings. Could not reload the configuration. Commander is still using the previous one." + replug
	const newError = "Could not restore the Commander settings. The KB7 isn't responding." + replug
	each(t, map[string]struct {
		states []string
		want   string
	}{
		"the old one, without work": {[]string{"changed, old error"}, ""},
		"the old one, after work":   {[]string{"changed, applying", "changed, old error"}, oldError},
		"a new one, without work":   {[]string{"changed, new error"}, newError},
		"a new one, after work":     {[]string{"changed, applying", "changed, new error"}, newError},
		"none, after work":          {[]string{"changed, applying", "changed"}, ""},
	}, func(t *testing.T, c struct {
		states []string
		want   string
	}) {
		p := open(t, screen{state: "changed, old error"})
		p.click(keyed(restore))
		p.forward(time.Second)
		for _, state := range c.states {
			p.become(state)
			p.forward(time.Second)
		}
		p.dialog("after the choice", c.want)
		p.forward(time.Minute)
		p.dialog("a minute later", c.want)
		p.busy("in the end")
		p.notices("in the end", changedNotice)
	})
}

func TestNoticeSaysTheSameErrorAgain(t *testing.T) {
	const newError = "Could not restore the Commander settings. The KB7 isn't responding." + replug
	p := open(t, screen{state: "changed"})
	p.click(keyed(restore))
	p.forward(time.Second)
	p.become("changed, new error")
	p.dialog("after the choice", newError)
	p.click(dialogGo)
	p.forward(time.Second)
	p.dialog("after Try again", "")
	p.busy("after Try again", restore, keep)
	p.forward(15 * time.Second)
	p.dialog("when the same error stays", newError)
}

func TestOwedSave(t *testing.T) {
	each(t, map[string]struct {
		plan object
		then func(*page)
	}{
		"works": {nil, func(p *page) {
			p.busy("while the state says nothing", owedAgain)
			p.become("applying")
			p.forward(time.Second)
			p.dialog("during the work", atWork)
			p.become("saved")
			p.forward(time.Second)
			p.notices("after the work")
			p.focus("after the work", "tab:buttons")
		}},
		"is never shown": {nil, func(p *page) {
			p.forward(ms(13900))
			p.busy("after 14.9 s", owedAgain)
			p.forward(ms(200))
			p.busy("after 15.1 s")
			p.notices("after 15.1 s", owedNotice)
		}},
		"is refused": {object{"file": "save.failed"}, func(p *page) {
			p.busy("after the refusal")
			p.notices("after the refusal", owedNotice+" / Could not save to the KB7. The drive is full.")
			p.dialog("after the refusal", "")
			p.become("saved")
			p.notices("once the KB7 has it")
			p.become("owed")
			p.notices("with the next one", owedNotice)
		}},
		"fails": {object{"error": "saveToKB7: something broke"}, func(p *page) {
			p.notices("after the error", owedNotice+" / Could not save to the KB7. saveToKB7: something broke.")
		}},
	}, func(t *testing.T, c struct {
		plan object
		then func(*page)
	}) {
		p := open(t, screen{state: "owed"})
		p.notices("at first", owedNotice)
		if c.plan != nil {
			p.next("saveToKB7", c.plan)
		}
		p.fromNow()
		p.click(keyed(owedAgain))
		p.busy("right after the click", owedAgain)
		p.click(keyed(owedAgain))
		p.forward(time.Second)
		same(t, "the calls", p.asked("saveToKB7"), []string{`saveToKB7 {"device":"kb7"}`})
		c.then(p)
	})
}

func TestOneNoticeAtATime(t *testing.T) {
	p := open(t, screen{state: "owed"})
	p.notices("of a save not sent", owedNotice)
	p.become("changed")
	p.notices("of a changed KB7", changedNotice)
	p.become("rest")
	p.notices("at rest")
	p.become("not responding")
	p.notices("of a KB7 that does not respond", "The KB7 isn't responding. / Close the menu on the KB7's screen. / If that doesn't help, unplug the KB7 and plug it back in.")
	p.visitTab("kb7", "mixer")
	if got := p.seen().Notices; len(got) != 1 || !strings.HasPrefix(got[0], "The KB7 isn't responding.") {
		t.Errorf("the notices on another tab: %q", got)
	}
}

func TestNoticeAnsweredAfterWork(t *testing.T) {
	p := open(t, screen{state: "changed, old error"})
	p.next("putProfilesBack", object{"wait": true})
	p.fromNow()
	p.click(keyed(restore))
	p.click(keyed(keep))
	p.become("changed, applying")
	p.forward(time.Second)
	p.become("changed, old error")
	p.busy("while the call waits", restore, keep)
	p.release("putProfilesBack", 1)
	p.busy("until the wait ends", restore, keep)
	p.forward(16 * time.Second)
	p.dialog("after work before the answer", "Could not restore the Commander settings. Could not reload the configuration. Commander is still using the previous one."+replug)
	p.busy("after the answer")
	same(t, "the only choice", p.asked("putProfilesBack", "keepAsIs"), []string{`putProfilesBack {"device":"kb7"}`})
}

func TestChoiceWhileAnotherPageShows(t *testing.T) {
	p := open(t, screen{state: "changed"})
	p.click(keyed(restore))
	p.forward(time.Second)
	p.visitTab("updates", "")
	p.become("changed, new error")
	p.forward(time.Second)
	p.dialog("on Updates", "")
	p.visitTab("kb7", "")
	p.dialog("on the KB7 again", "Could not restore the Commander settings. The KB7 isn't responding."+replug)
	p.press("Escape", 0)
	p.become("changed, new error")
	p.dialog("after the same state", "")
	p.notices("after Escape", changedNotice)
}

func TestOwedSaveAnsweredWhileAway(t *testing.T) {
	p := open(t, screen{state: "owed"})
	p.next("saveToKB7", object{"wait": true, "file": "save.failed"})
	p.click(keyed(owedAgain))
	p.visitTab("updates", "")
	p.release("saveToKB7", 1)
	p.dialog("on Updates", "")
	p.visitTab("kb7", "")
	p.notices("after coming back", owedNotice+" / Could not save to the KB7. The drive is full.")
	p.click(keyed(owedAgain))
	p.forward(time.Second)
	p.notices("while waiting again", owedNotice)
	p.busy("while waiting again", owedAgain)
	p.become("changed")
	p.notices("once the profiles have changed", changedNotice)
	p.become("owed")
	p.busy("when the save is owed again")
	p.notices("when the save is owed again", owedNotice)
}

func TestOwedSaveAfterAnEarlyState(t *testing.T) {
	p := open(t, screen{state: "owed"})
	p.next("saveToKB7", object{"wait": true})
	p.click(keyed(owedAgain))
	p.become("saved")
	p.notices("before the answer")
	p.release("saveToKB7", 1)
	p.become("owed")
	p.busy("after the answer", owedAgain)
	p.become("changed")
	p.become("owed")
	p.busy("after the next change")
	p.notices("after the next change", owedNotice)
}
