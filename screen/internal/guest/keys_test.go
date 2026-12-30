// SPDX-License-Identifier: GPL-2.0-or-later

package guest

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

type handled struct {
	*holding
	did []string
}

func newHandled(t *testing.T) *handled {
	h := &handled{}
	h.holding = newHolding(
		func(of Use, p Press) {
			h.did = append(h.did, fmt.Sprintf("%s %d %v", of.Unit, p.Index, p.Down))
		},
		func(unit Unit, why string) {
			if why == "" {
				t.Error("a release without a reason")
			}
			h.did = append(h.did, "release "+string(unit))
		}, t.Logf)
	return h
}

func (h *handled) take() []string {
	did := h.did
	h.did = nil
	return did
}

func (h *handled) happens(t *testing.T, what string) {
	switch what {
	case "sleep_next":
		h.sleep()
	case "ping_late":
		h.pingLate()
	case "process_ended":
		h.end()
	case "thread_quiet":
	default:
		t.Fatalf("nothing is called %q", what)
	}
}

func (h *handled) says(t *testing.T, text string) (ignored bool) {
	t.Helper()
	m, wrong := read([]byte(text), fromRust)
	if wrong != nil {
		t.Fatalf("%s: %v", text, wrong)
	}
	return h.event(m.(Event))
}

func TestKeysNeverStayDown(t *testing.T) {
	for _, c := range casesOf(t, "keys.jsonl") {
		h := newHandled(t)
		for i, step := range c.Steps {
			ignored := false
			switch {
			case step["happens"] != nil:
				h.happens(t, step["happens"].(string))
			case step["go"] != nil:
				m, wrong := read(asJSON(t, step["go"]), fromGo)
				if wrong != nil {
					t.Fatalf("%s, step %d: %v", c.Case, i, wrong)
				}
				if o := m.(call); o.name == "use" {
					h.use(o.of)
				}
			default:
				ignored = h.says(t, string(asJSON(t, step["rust"])))
			}
			var want []string
			if units, ok := step["release"].([]any); ok {
				for _, u := range units {
					want = append(want, fmt.Sprintf("release %v", u))
				}
			}
			got := slices.DeleteFunc(h.take(), func(s string) bool { return !strings.HasPrefix(s, "release") })
			slices.Sort(got)
			if !slices.Equal(got, want) {
				t.Errorf("%s, step %d: %q, want %q", c.Case, i, got, want)
			}
			if ignored != (step["ignore"] == true) {
				t.Errorf("%s, step %d: ignored %v", c.Case, i, ignored)
			}
		}
	}
}

func eventLine(name string, unit Unit, gen, n int, data string) string {
	of := ""
	if gen > 0 {
		of = fmt.Sprintf(`"gen":%d,`, gen)
	}
	return fmt.Sprintf(`{"event":"%s","unit":"%s",%s"n":%d,"data":%s}`, name, unit, of, n, data)
}

func statusLine(unit Unit, gen, n int, state State) string {
	return eventLine("status", unit, gen, n, fmt.Sprintf(`{"state":"%s","reasons":[],"parts":[]}`, state))
}

func pressLine(unit Unit, gen, n, index int, down bool) string {
	return eventLine("press", unit, gen, n, fmt.Sprintf(`{"control":"key","index":%d,"down":%v,"at":1}`, index, down))
}

func foundLine(unit Unit, key string) string {
	text, _ := json.Marshal(key)
	return eventLine("found", unit, 0, 1, fmt.Sprintf(`{"key":%s,"family":"razer","name":"Basilisk V3","kind":"mouse","usb":"1532:0099","access":"write","parts":[]}`, text))
}

func ready(t *testing.T) *handled {
	h := newHandled(t)
	h.says(t, foundLine("u4", "a"))
	h.use(Use{"u4", 1})
	h.says(t, statusLine("u4", 1, 2, StateReady))
	return h
}

func (h *handled) want(t *testing.T, what string, want ...string) {
	t.Helper()
	if got := h.take(); !slices.Equal(got, want) {
		t.Errorf("%s: %q, want %q", what, got, want)
	}
}

func TestPressesArriveOnceAndInOrder(t *testing.T) {
	h := ready(t)
	h.want(t, "without a press")
	h.says(t, pressLine("u4", 1, 3, 5, true))
	h.says(t, pressLine("u4", 1, 4, 6, true))
	h.says(t, pressLine("u4", 1, 5, 5, false))
	h.want(t, "three presses", "u4 5 true", "u4 6 true", "u4 5 false")
	if !h.anyDown() {
		t.Error("6 is still down")
	}
	h.says(t, pressLine("u4", 1, 6, 6, false))
	if h.anyDown() {
		t.Error("nothing is down anymore")
	}
	h.take()
	h.says(t, pressLine("u4", 1, 6, 6, true))
	h.want(t, "the same event again", "release u4")
}

func TestAPressAfterAGapComesAfterTheRelease(t *testing.T) {
	h := ready(t)
	h.says(t, pressLine("u4", 1, 3, 5, true))
	h.says(t, pressLine("u4", 1, 5, 6, true))
	h.want(t, "a gap", "u4 5 true", "release u4", "u4 6 true")
	h.pingLate()
	h.want(t, "a late ping", "release u4")
}

func TestAPressOfADeviceThatIsNotReadyDoesNothing(t *testing.T) {
	h := newHandled(t)
	h.says(t, foundLine("u4", "a"))
	h.use(Use{"u4", 1})
	h.says(t, pressLine("u4", 1, 2, 5, true))
	h.want(t, "before the first status")
	h.says(t, statusLine("u4", 1, 3, StateHeld))
	h.says(t, pressLine("u4", 1, 4, 5, true))
	h.want(t, "while others hold it", "release u4")
	h.says(t, statusLine("u4", 1, 5, StateReady))
	h.says(t, pressLine("u4", 1, 6, 5, true))
	h.want(t, "ready", "u4 5 true")
}

func TestANewUseLetsGoOfTheKeysOfTheOldOne(t *testing.T) {
	h := ready(t)
	h.says(t, pressLine("u4", 1, 3, 5, true))
	h.take()
	h.use(Use{"u4", 2})
	h.want(t, "a new use", "release u4")
	h.use(Use{"u4", 3})
	h.want(t, "without a key down")
}

func TestALineThatCannotBeReadLetsGoOfWhatIsDown(t *testing.T) {
	h := ready(t)
	h.lost()
	h.want(t, "nothing down")
	h.says(t, pressLine("u4", 1, 3, 5, true))
	h.take()
	h.lost()
	h.want(t, "5 down", "release u4")
}

func TestADeviceNobodyUsesHasNothingToRelease(t *testing.T) {
	h := newHandled(t)
	if !h.says(t, pressLine("u9", 1, 3, 5, true)) || !h.says(t, statusLine("u9", 1, 4, StateReady)) {
		t.Error("an unknown device counts")
	}
	h.says(t, foundLine("u4", "a"))
	h.sleep()
	h.end()
	h.want(t, "nothing in use")
}

func TestTheFirstKeyThatGoesDownIsTold(t *testing.T) {
	h := ready(t)
	told := func() bool {
		select {
		case <-h.first:
			return true
		default:
			return false
		}
	}
	if told() {
		t.Error("told without a key")
	}
	h.says(t, pressLine("u4", 1, 3, 5, true))
	if !told() {
		t.Error("not told")
	}
	h.says(t, pressLine("u4", 1, 4, 6, true))
	if told() {
		t.Error("told of the second key")
	}
}

func TestADeviceThatIsLetGoGivesNoPressesAnymore(t *testing.T) {
	h := ready(t)
	h.says(t, pressLine("u4", 1, 3, 5, true))
	h.take()
	h.leave(Use{"u4", 1})
	h.want(t, "let go", "release u4")
	h.says(t, statusLine("u4", 1, 4, StateReady))
	h.take()
	h.says(t, pressLine("u4", 1, 5, 6, true))
	h.want(t, "after it")
	h.use(Use{"u4", 2})
	h.says(t, statusLine("u4", 2, 6, StateReady))
	h.says(t, pressLine("u4", 2, 7, 6, true))
	h.want(t, "taken again", "u4 6 true")
}

func TestThereAreAtMost256Devices(t *testing.T) {
	h := newHandled(t)
	for n := range maxUnits {
		if h.says(t, foundLine(Unit(fmt.Sprintf("u%d", n+1)), "a")) {
			t.Fatalf("device %d is left out", n+1)
		}
	}
	if !h.says(t, foundLine("u257", "a")) {
		t.Error("one more is taken")
	}
	h.says(t, eventLine("gone", "u7", 0, 2, "{}"))
	if h.says(t, foundLine("u258", "a")) {
		t.Error("there is room again")
	}
}
