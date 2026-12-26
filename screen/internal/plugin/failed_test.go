// SPDX-License-Identifier: GPL-2.0-or-later

package plugin

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/action"
)

const helloWithTwo = `{"hello":{"protocol":1,"actions":[{"id":"gear"},{"id":"eject"}]}}`

type pressLog []string

func (l *pressLog) press(name string) func(error) {
	return func(err error) {
		if err != nil {
			*l = append(*l, name)
		}
	}
}

func (l *pressLog) want(t *testing.T, when string, want ...string) {
	t.Helper()
	if got := strings.Join(*l, ", "); got != strings.Join(want, ", ") {
		t.Errorf("%s: told %q, want %q", when, got, want)
	}
}

func ranPlug(t *testing.T) (*Manager, *plug, *logs, *time.Time, func(id string, report func(error))) {
	t.Helper()
	m, p, lg := helloPlug(t)
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	m.o.Now = func() time.Time { return now }
	p.out = make(chan []byte, 64)
	handled(t, m, p, helloWithTwo)
	return m, p, lg, &now, func(id string, report func(error)) {
		t.Helper()
		if err := m.Action(of(id), true, report); err != nil {
			t.Fatal(err)
		}
	}
}

func TestAPluginSaysThatAnActionFailed(t *testing.T) {
	m, p, lg, now, run := ranPlug(t)
	var told pressLog
	run("gear", told.press("gear"))
	run("eject", told.press("first eject"))
	run("eject", told.press("second eject"))
	told.want(t, "before the plugin says anything")
	*now = now.Add(10 * time.Second)
	handled(t, m, p, `{"failed":{"id":"eject","reason":"You are\u0007 not in a ship."}}`)
	told.want(t, "after ten seconds", "second eject")
	if lg.count(`plugin lim: action "eject" failed: You are not in a ship.`) != 1 || len(problems(lg)) != 1 {
		t.Errorf("logged %q", problems(lg))
	}
	handled(t, m, p, `{"failed":{"id":"eject"}}`)
	told.want(t, "a second time for one press", "second eject")
	run("eject", told.press("third eject"))
	handled(t, m, p, `{"failed":{"id":"eject"}}`)
	told.want(t, "without a reason", "second eject", "third eject")
	if lines := problems(lg); len(lines) != 3 || lines[2] != `plugin lim: action "eject" failed` {
		t.Errorf("logged %q", problems(lg))
	}
}

func TestAFailedLineThatComesTooLate(t *testing.T) {
	m, p, lg, now, run := ranPlug(t)
	var told pressLog
	run("eject", told.press("eject"))
	*now = now.Add(10*time.Second + time.Millisecond)
	for range 500 {
		handled(t, m, p, `{"failed":{"id":"eject","reason":"late"}}`)
	}
	told.want(t, "too late")
	if lg.count(`action "eject" failed, but no press of the last 10s waits for that; ignored`) != 1 || len(problems(lg)) != 1 {
		t.Errorf("logged %q", problems(lg))
	}
}

func TestAFailedActionOfADeviceThatShowsNothing(t *testing.T) {
	m, p, lg, _, run := ranPlug(t)
	var told pressLog
	run("eject", told.press("the DisplayPad"))
	run("eject", nil)
	handled(t, m, p, `{"failed":{"id":"eject","reason":"no ship"}}`)
	told.want(t, "after a press on another device")
	if lg.count(`action "eject" failed: no ship`) != 1 {
		t.Errorf("logged %q", problems(lg))
	}
}

func TestAnActionThatWasNotSentIsNotThePressThatFailed(t *testing.T) {
	m, p, _, _, run := ranPlug(t)
	var told pressLog
	run("eject", told.press("sent"))
	p.deaf = true
	if err := m.Action(of("eject"), true, told.press("not sent")); err == nil {
		t.Fatal("it was sent")
	}
	handled(t, m, p, `{"failed":{"id":"eject"}}`)
	told.want(t, "after a press that did not go out", "sent")
}

func TestAFailedLineAfterTheNextStartOfThePlugin(t *testing.T) {
	m, p, _, _, run := ranPlug(t)
	var told pressLog
	run("eject", told.press("eject"))
	m.clear(p)
	p.out = make(chan []byte, 4)
	handled(t, m, p, `{"failed":{"id":"eject"}}`)
	told.want(t, "in the next run")
}

func TestFailedLinesThatAreWrong(t *testing.T) {
	for name, tt := range map[string]struct {
		line, log string
		fails     bool
	}{
		"not an object":     {`{"failed":"eject"}`, "a failed action that cannot be read; ignored", false},
		"an id of a number": {`{"failed":{"id":5}}`, "a failed action that cannot be read; ignored", false},
		"nothing":           {`{"failed":null}`, `action "" is not in its hello; ignored`, false},
		"no id":             {`{"failed":{"reason":"x"}}`, `action "" is not in its hello; ignored`, false},
		"an unknown id":     {`{"failed":{"id":"jump"}}`, `action "jump" is not in its hello; ignored`, false},
		"two keys":          {`{"failed":{"id":"eject"},"log":"x"}`, "a message is one object with one key; ignored", false},
		"a reason of a number": {`{"failed":{"id":"eject","reason":5}}`,
			`failed action "eject": "reason" is not a text; the field is left out`, true},
		"a reason too long": {`{"failed":{"id":"eject","reason":"` + strings.Repeat("x", 201) + `"}}`,
			`failed action "eject": "reason" is longer than 200 characters; the field is left out`, true},
		"another field": {`{"failed":{"id":"eject","code":5}}`,
			`failed action "eject": "code" is not a field of a failed action; the field is left out`, true},
	} {
		t.Run(name, func(t *testing.T) {
			m, p, lg, _, run := ranPlug(t)
			var told pressLog
			var want []string
			lines := 1
			if tt.fails {
				want, lines = []string{"eject"}, 2
			}
			run("eject", told.press("eject"))
			for range 300 {
				handled(t, m, p, tt.line)
			}
			told.want(t, "after 300 of them", want...)
			if tt.fails {
				lines++
			}
			if lg.count(tt.log) != 1 || len(problems(lg)) != lines {
				t.Errorf("logged %q, want %q", problems(lg), tt.log)
			}
		})
	}
}

func TestManyUnknownFailedActionsDoNotFillTheLog(t *testing.T) {
	m, p, lg, _, _ := ranPlug(t)
	for i := range 5000 {
		handled(t, m, p, fmt.Sprintf(`{"failed":{"id":"jump%d"}}`, i))
	}
	if n := len(problems(lg)); n != logOnceMax+1 {
		t.Errorf("%d lines, want %d", n, logOnceMax+1)
	}
}

func TestADangerousActionThatWasNotHeldSaysSo(t *testing.T) {
	m, p, _ := helloPlug(t)
	p.out = make(chan []byte, 4)
	handled(t, m, p, helloWithDanger)
	if err := m.Action(of("eject"), false, nil); !errors.Is(err, errNotConfirmed) || !errors.Is(err, action.ErrNotHeld) {
		t.Errorf("one tap: %v", err)
	}
	if err := m.Action(of("nothing"), false, nil); errors.Is(err, action.ErrNotHeld) {
		t.Errorf("an unknown action: %v", err)
	}
}
