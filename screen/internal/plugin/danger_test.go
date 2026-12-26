// SPDX-License-Identifier: GPL-2.0-or-later

package plugin

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/action"
)

type memConfirms struct {
	kept    map[string][]string
	saves   int
	loadErr error
	saveErr error
}

func (s *memConfirms) LoadConfirms() (map[string][]string, error) {
	return maps.Clone(s.kept), s.loadErr
}

func (s *memConfirms) SaveConfirms(id string, actions []string) error {
	s.saves++
	if s.saveErr != nil {
		return s.saveErr
	}
	if s.kept == nil {
		s.kept = map[string][]string{}
	}
	s.kept[id] = slices.Clone(actions)
	return nil
}

const helloWithDanger = `{"hello":{"protocol":1,"actions":[{"id":"gear"},{"id":"eject","confirm":true,"warning":"You can lose your ship."}]}}`

func of(id string) action.Plugin { return action.Plugin{Plugin: "lim", Action: id} }

func wantDanger(t *testing.T, m *Manager, when, id string, dangerous bool, want error) {
	t.Helper()
	got, err := m.Danger(of(id))
	if got != dangerous || !errors.Is(err, want) || (want == nil) != (err == nil) {
		t.Errorf("%s: %s is dangerous %v, %v; want %v, %v", when, id, got, err, dangerous, want)
	}
}

func TestCommanderSaysThatItAsksToHold(t *testing.T) {
	if got, want := string(helloOut("v1")), `{"hello":{"commander":"v1","features":["confirm"],"protocol":1}}`+"\n"; got != want {
		t.Errorf("hello %s, want %s", got, want)
	}
}

func TestWhichActionsAreDangerous(t *testing.T) {
	m, p, _ := helloPlug(t)
	wantDanger(t, m, "before the hello", "eject", false, errNoHello)
	handled(t, m, p, helloWithDanger)
	wantDanger(t, m, "after the hello", "eject", true, nil)
	wantDanger(t, m, "after the hello", "gear", false, nil)
	wantDanger(t, m, "after the hello", "nothing", false, errNotOffered)
	out := p.out
	m.end(p, out)
	wantDanger(t, m, "after it stopped", "eject", true, ErrNotOn)
	wantDanger(t, m, "after it stopped", "gear", false, ErrNotOn)
	p.out = make(chan []byte, 4)
	wantDanger(t, m, "before the hello of its next run", "eject", true, errNoHello)
	handled(t, m, p, `{"hello":{"protocol":1,"actions":[{"id":"gear"},{"id":"eject"}]}}`)
	wantDanger(t, m, "after a version that no longer says confirm", "eject", true, nil)
	if a := info(m, "lim").Actions[1]; !a.Confirm {
		t.Errorf("the list no longer marks it: %+v", a)
	}
	if got, err := m.Danger(action.Plugin{Plugin: "gone", Action: "eject"}); got || !errors.Is(err, ErrUnknown) {
		t.Errorf("a plugin that is not there: %v, %v", got, err)
	}
}

func TestTheListSaysWhatHasToBeHeld(t *testing.T) {
	held := func(m *Manager, when string, want ...string) {
		t.Helper()
		if got := info(m, "lim").Held; !slices.Equal(got, want) {
			t.Errorf("%s: %q, want %q", when, got, want)
		}
	}
	m, p, _ := helloPlug(t)
	held(m, "before the hello")
	if raw, err := json.Marshal(info(m, "lim")); err != nil || strings.Contains(string(raw), "held") {
		t.Errorf("a plugin without them says %s, %v", raw, err)
	}
	handled(t, m, p, helloWithDanger)
	held(m, "after the hello", "eject")
	m.end(p, p.out)
	p.offers = nil
	held(m, "after it stopped", "eject")
	if raw, err := json.Marshal(info(m, "lim")); err != nil || !strings.Contains(string(raw), `"held":["eject"]`) {
		t.Errorf("it says %s, %v", raw, err)
	}
	d := m.dangersLocked("lim")
	for len(d.ids) < maxConfirms {
		d.add(fmt.Sprint("a", len(d.ids)))
	}
	held(m, "at the most it names", d.ids...)
	d.add("one more")
	held(m, "when there are more than it names", action.EveryID)
	m.dangersLocked("lim").endless = true
	held(m, "when every action counts", action.EveryID)
	m.dangerous = map[string]*dangers{action.EveryID: {endless: true}}
	held(m, "when every plugin counts", action.EveryID)
}

func TestAHarmlessActionBesideManyDangerousOnes(t *testing.T) {
	m, p, _ := helloPlug(t)
	list := []string{`{"id":"gear"}`}
	for i := range maxConfirms + 50 {
		list = append(list, fmt.Sprintf(`{"id":"a%d","confirm":true}`, i))
	}
	handled(t, m, p, `{"hello":{"protocol":1,"actions":[`+strings.Join(list, ",")+`]}}`)
	in := info(m, "lim")
	for _, a := range in.Actions {
		says := a.Confirm || slices.Contains(in.Held, a.ID) || slices.Contains(in.Held, action.EveryID)
		if dangerous, _ := m.Danger(of(a.ID)); says != dangerous {
			t.Fatalf("the list says %v about %s, Commander %v", says, a.ID, dangerous)
		}
	}
	handled(t, m, p, `{"hello":{"protocol":1,"actions":[`+strings.Join(list[:40], ",")+`]}}`)
	if got := info(m, "lim").Held; !slices.Equal(got, []string{action.EveryID}) {
		t.Errorf("with too many that it no longer offers: %q", got)
	}
}

func TestAnActionGoesOutOnlyWhenItMay(t *testing.T) {
	m, p, _ := helloPlug(t)
	p.out = make(chan []byte, 8)
	for _, id := range []string{"gear", "eject"} {
		if err := m.Action(of(id), true, nil); !errors.Is(err, errNoHello) {
			t.Errorf("%s before the hello: %v", id, err)
		}
	}
	handled(t, m, p, helloWithDanger)
	for _, tt := range []struct {
		id        string
		confirmed bool
		want      error
	}{
		{"gear", false, nil}, {"gear", true, nil}, {"eject", true, nil},
		{"eject", false, errNotConfirmed}, {"nothing", true, errNotOffered},
	} {
		if err := m.Action(of(tt.id), tt.confirmed, nil); !errors.Is(err, tt.want) || (tt.want == nil) != (err == nil) {
			t.Errorf("%+v: %v", tt, err)
		}
	}
	gear, eject := `{"action":{"id":"gear"}}`+"\n", `{"action":{"id":"eject"}}`+"\n"
	wantSent(t, p, "in all", gear, gear, eject)
}

func TestDangerousActionsAreRemembered(t *testing.T) {
	dir := t.TempDir()
	kept := &memConfirms{kept: map[string][]string{"lim": {"destruct"}}}
	m := New(Options{Dir: dir, Consent: &memStore{}, Confirms: kept})
	m.Start()
	p := &plug{man: Manifest{ID: "lim", Dir: dir}, values: map[string]Value{}, signals: map[string]bool{}, logged: map[string]bool{}}
	m.plugins["lim"] = p
	wantDanger(t, m, "after a start with the plugin off", "destruct", true, ErrNotOn)
	p.out = make(chan []byte, 4)
	for range 5 {
		handled(t, m, p, helloWithDanger)
		handled(t, m, p, helloOfToday)
	}
	if want := map[string][]string{"lim": {"destruct", "eject"}}; !reflect.DeepEqual(kept.kept, want) || kept.saves != 1 {
		t.Errorf("kept %v in %d saves, want %v in one", kept.kept, kept.saves, want)
	}
}

func TestDangerousActionsThatCannotBeKept(t *testing.T) {
	kept := &memConfirms{saveErr: errors.New("disk full"), loadErr: errors.New("unreadable")}
	m, p, lg := helloPlug(t)
	m.o.Confirms, m.o.Consent, m.o.Dir = kept, &memStore{}, t.TempDir()
	m.loadConfirms()
	handled(t, m, p, helloWithDanger)
	wantDanger(t, m, "with a store that fails", "eject", true, nil)
	kept.saveErr = nil
	handled(t, m, p, helloWithDanger)
	if want := map[string][]string{"lim": {"eject"}}; !reflect.DeepEqual(kept.kept, want) {
		t.Errorf("after the store works again %v, want %v", kept.kept, want)
	}
	if lg.count("unreadable") != 1 || lg.count("disk full") != 1 {
		t.Errorf("logged:\n%s", lg)
	}
}

func TestOnlySoManyDangerousActionsAreRemembered(t *testing.T) {
	kept := &memConfirms{}
	m, p, lg := helloPlug(t)
	m.o.Confirms = kept
	for i := range 3 {
		var list []string
		for n := range 100 {
			list = append(list, fmt.Sprintf(`{"id":"a%d_%d","confirm":true}`, i, n))
		}
		handled(t, m, p, `{"hello":{"protocol":1,"actions":[`+strings.Join(list, ",")+`]}}`)
	}
	if n := len(kept.kept["lim"]); n != maxConfirms {
		t.Errorf("%d kept, want %d", n, maxConfirms)
	}
	wantDanger(t, m, "one that was not kept, in this run", "a2_99", true, nil)
	wantDanger(t, m, "one of the first", "a0_0", true, errNotOffered)
	handled(t, m, p, `{"hello":{"protocol":1,"actions":[{"id":"a2_99"}]}}`)
	wantDanger(t, m, "one that was not kept, after a hello without confirm", "a2_99", true, nil)
	if err := m.Action(of("a2_99"), false, nil); !errors.Is(err, errNotConfirmed) {
		t.Errorf("one tap: %v, want %v", err, errNotConfirmed)
	}
	if kept.saves != 3 {
		t.Errorf("%d saves, want 3", kept.saves)
	}
	if n := lg.count("more than 256 dangerous actions"); n != 1 {
		t.Errorf("%d lines about it:\n%s", n, lg)
	}
}

func TestAListOfActionsThatComesTwiceLosesNoDanger(t *testing.T) {
	const danger, harmless = `[{"id":"eject","confirm":true,"warning":"You can lose your ship."}]`, `[{"id":"gear"},{"id":"eject","name":"Eject"}]`
	for name, lists := range map[string]string{
		"the dangerous one first":     `"actions":` + danger + `,"actions":` + harmless,
		"the dangerous one last":      `"actions":` + harmless + `,"actions":` + danger,
		"in other letter case, first": `"Actions":` + danger + `,"actions":` + harmless,
		"in other letter case, last":  `"actions":` + harmless + `,"ACTIONS":` + danger,
		"then null":                   `"actions":` + danger + `,"actions":null`,
		"then no list":                `"actions":` + danger + `,"actions":"none"`,
		"no list first":               `"actions":7,"Actions":` + danger,
		"three times":                 `"actions":` + harmless + `,"actions":` + danger + `,"actions":` + harmless,
	} {
		m, p, _ := helloPlug(t)
		handled(t, m, p, `{"hello":{"protocol":1,`+lists+`}}`)
		wantDanger(t, m, name, "eject", true, nil)
		if err := m.Action(of("eject"), false, nil); !errors.Is(err, errNotConfirmed) {
			t.Errorf("%s: one tap: %v, want %v", name, err, errNotConfirmed)
		}
	}
}

func TestAPluginWithoutEndToItsDangerousActionsHasToBeHeld(t *testing.T) {
	m, p, lg := helloPlug(t)
	hello := func(run, n int, confirm string) {
		var list []string
		for i := range n {
			list = append(list, fmt.Sprintf(`{"id":"a%d_%d"%s}`, run, i, confirm))
		}
		handled(t, m, p, `{"hello":{"protocol":1,"actions":[{"id":"gear"},`+strings.Join(list, ",")+`]}}`)
	}
	const each = 500
	for run := range maxDangers / each {
		hello(run, each, `,"confirm":true`)
	}
	wantDanger(t, m, "at the limit", "gear", false, nil)
	hello(1000, each, `,"confirm":true`)
	wantDanger(t, m, "past the limit", "gear", true, nil)
	hello(1000, each, "")
	wantDanger(t, m, "one past the limit, without confirm", "a1000_499", true, nil)
	if err := m.Action(of("a1000_499"), false, nil); !errors.Is(err, errNotConfirmed) {
		t.Errorf("one tap: %v, want %v", err, errNotConfirmed)
	}
	for _, a := range info(m, "lim").Actions {
		if !a.Confirm {
			t.Fatalf("the list does not mark %s", a.ID)
		}
	}
	for run := range 100 {
		hello(2000+run, each, `,"confirm":true`)
	}
	if n := len(m.dangerous["lim"].ids); n != maxDangers {
		t.Errorf("%d ids kept, want %d", n, maxDangers)
	}
	if n := lg.count("every action of it has to be held"); n != 1 {
		t.Errorf("%d lines about it, want 1", n)
	}
}

func TestAMessageThatIsRefusedLosesNoDanger(t *testing.T) {
	const danger, harmless = `{"protocol":1,"actions":[{"id":"gear"},{"id":"eject","confirm":true}]}`, `{"protocol":1,"actions":[{"id":"gear"},{"id":"eject"}]}`
	for name, message := range map[string]string{
		"two hellos, the dangerous one first": `{"hello":` + danger + `,"hello":` + harmless + `}`,
		"two hellos, the dangerous one last":  `{"hello":` + harmless + `,"hello":` + danger + `}`,
		"a hello beside another message":      `{"hello":` + danger + `,"log":"ready"}`,
		"a hello that cannot be read":         `{"hello":{"protocol":"1","actions":[{"id":"eject","confirm":true}]}}`,
	} {
		m, p, lg := helloPlug(t)
		handled(t, m, p, `{"hello":`+harmless+`}`)
		wantDanger(t, m, name+", before it", "eject", false, nil)
		handled(t, m, p, message)
		wantDanger(t, m, name, "eject", true, nil)
		if a := info(m, "lim").Actions; len(a) != 2 || a[0].Confirm || !a[1].Confirm {
			t.Errorf("%s: the list says %+v", name, a)
		}
		handled(t, m, p, `{"hello":`+harmless+`}`)
		wantDanger(t, m, name+", then a harmless hello", "eject", true, nil)
		if err := m.Action(of("eject"), false, nil); !errors.Is(err, errNotConfirmed) {
			t.Errorf("%s: one tap: %v, want %v", name, err, errNotConfirmed)
		}
		if n := lg.count("ignored"); n != 1 {
			t.Errorf("%s: %d lines about it, want 1:\n%s", name, n, lg)
		}
	}
}

func TestTwoHellosInOneMessageOfferNothing(t *testing.T) {
	m, p, _ := helloPlug(t)
	handled(t, m, p, `{"hello":{"protocol":1,"actions":[{"id":"eject","confirm":true}]},"hello":{"protocol":1,"actions":[{"id":"eject"}]}}`)
	wantDanger(t, m, "without another hello", "eject", true, errNoHello)
}

func TestAMessageWithTheSameKeyTwiceIsIgnored(t *testing.T) {
	m, p, lg := helloPlug(t)
	handled(t, m, p, `{"log":"first","log":"second"}`)
	if n := lg.count("a message is one object with one key; ignored"); n != 1 || len(lg.lines) != 1 {
		t.Errorf("%d lines about it, want only that one:\n%s", n, lg)
	}
}

func TestAnActionWithTwoIDsIsDangerousUnderBoth(t *testing.T) {
	for _, ids := range []string{`"id":"gear","id":"eject"`, `"id":"eject","id":"gear"`, `"id":"gear","ID":"eject"`, `"id":7,"id":"eject"`} {
		m, p, _ := helloPlug(t)
		handled(t, m, p, `{"hello":{"protocol":1,"actions":[{`+ids+`,"confirm":true},{"id":"eject"}]}}`)
		wantDanger(t, m, ids, "eject", true, nil)
	}
}

func TestADangerousActionPastTheFirstThousandKeepsItsFlag(t *testing.T) {
	m, p, _ := helloPlug(t)
	list := make([]string, maxOffers)
	for i := range list {
		list[i] = fmt.Sprintf(`{"id":"a%d"}`, i)
	}
	handled(t, m, p, `{"hello":{"protocol":1,"actions":[`+strings.Join(list, ",")+`,{"id":"eject","confirm":true}]}}`)
	wantDanger(t, m, "left out", "eject", true, errNotOffered)
	handled(t, m, p, `{"hello":{"protocol":1,"actions":[{"id":"eject"}]}}`)
	wantDanger(t, m, "offered later without confirm", "eject", true, nil)
}

func TestALineFullOfRepeatedKeysTakesLittleWork(t *testing.T) {
	fill := func(start, part, end string) string {
		return start + strings.Repeat(part, (MaxLine-len(start)-len(end))/len(part)) + end
	}
	for name, line := range map[string]string{
		"lists of actions": fill(`{"hello":{"protocol":1`, `,"actions":[{}]`, `}}`),
		"hellos":           fill(`{"log":"x"`, `,"hello":{"actions":[{}]}`, `}`),
		"ids":              fill(`{"hello":{"protocol":1,"actions":[{"confirm":true`, `,"id":"a"`, `}]}}`),
		"flags":            fill(`{"hello":{"protocol":1,"actions":[{"id":"a"`, `,"confirm":false`, `}]}}`),
	} {
		m, p, _ := helloPlug(t)
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		handled(t, m, p, line)
		runtime.ReadMemStats(&after)
		if mb := (after.TotalAlloc - before.TotalAlloc) >> 20; mb > 20 {
			t.Errorf("%s: %d MB for a line of %d bytes, want at most 20", name, mb, len(line))
		}
	}
}

func TestAPluginWithMoreDangerThanIsKeptHasToBeHeld(t *testing.T) {
	for name, tt := range map[string]struct {
		kept  map[string][]string
		saved map[string][]string
		log   string
	}{
		"this plugin": {
			map[string][]string{"lim": {"destruct", "*"}}, map[string][]string{"lim": {"destruct", "*"}},
			"plugins: more dangerous actions than Commander keeps for lim; every action of it has to be held",
		},
		"every plugin": {
			map[string][]string{"*": {"*"}}, map[string][]string{"*": {"*"}, "lim": {"eject"}},
			"plugins: more plugins with dangerous actions than Commander keeps; every action of every plugin has to be held",
		},
	} {
		kept := &memConfirms{kept: tt.kept}
		m, p, lg := helloPlug(t)
		m.o.Confirms = kept
		m.loadConfirms()
		handled(t, m, p, helloWithDanger)
		handled(t, m, p, `{"hello":{"protocol":1,"actions":[{"id":"gear"}]}}`)
		wantDanger(t, m, name, "gear", true, nil)
		if err := m.Action(of("gear"), false, nil); !errors.Is(err, errNotConfirmed) {
			t.Errorf("%s: one tap: %v, want %v", name, err, errNotConfirmed)
		}
		if a := info(m, "lim").Actions; !a[0].Confirm {
			t.Errorf("%s: the list does not mark it: %+v", name, a)
		}
		if !reflect.DeepEqual(kept.kept, tt.saved) {
			t.Errorf("%s: kept %v, want %v", name, kept.kept, tt.saved)
		}
		if got := problems(lg); !reflect.DeepEqual(got, []string{tt.log}) {
			t.Errorf("%s: logged %q, want %q", name, got, tt.log)
		}
	}
}
