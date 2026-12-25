// SPDX-License-Identifier: GPL-2.0-or-later

package plugin

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
)

const helloOfToday = `{"hello": {"protocol": 1,
  "values":  [{"id": "shields", "name": "Shields"}, {"id": "quantum", "name": "Quantum fuel"}],
  "actions": [{"id": "gear", "name": "Landing gear"}],
  "signals": [{"id": "shields_low", "name": "Shields low"}]}}`

func helloPlug(t *testing.T) (*Manager, *plug, *logs) {
	t.Helper()
	clock := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	m, p, lg := limitPlug(t, &clock)
	p.man.Dir = t.TempDir()
	p.offers, p.greeted = nil, false
	m.plugins["lim"] = p
	m.entries["lim"] = Entry{On: true}
	m.allowed["lim"] = "yes"
	return m, p, lg
}

func handled(t *testing.T, m *Manager, p *plug, line string) {
	t.Helper()
	if _, bad := m.handle(p, []byte(line)); bad != "" {
		t.Fatalf("%.80s stops the plugin: %s", line, bad)
	}
}

func problems(lg *logs) []string {
	var out []string
	for _, s := range lg.lines {
		if !strings.Contains(s, "offers ") {
			out = append(out, s)
		}
	}
	return out
}

func TestTheHelloOfTodayIsTakenAsItIs(t *testing.T) {
	m, p, lg := helloPlug(t)
	handled(t, m, p, helloOfToday)
	in := info(m, "lim")
	if want := []Named{{ID: "shields", Name: "Shields"}, {ID: "quantum", Name: "Quantum fuel"}}; !reflect.DeepEqual(in.Values, want) {
		t.Errorf("values %+v, want %+v", in.Values, want)
	}
	if want := []Named{{ID: "gear", Name: "Landing gear"}}; !reflect.DeepEqual(in.Actions, want) {
		t.Errorf("actions %+v, want %+v", in.Actions, want)
	}
	if want := []Named{{ID: "shields_low", Name: "Shields low"}}; !reflect.DeepEqual(in.Signals, want) {
		t.Errorf("signals %+v, want %+v", in.Signals, want)
	}
	if got := problems(lg); len(got) != 0 {
		t.Errorf("logged %q", got)
	}
}

func TestHelloFieldsForTheMenu(t *testing.T) {
	m, p, lg := helloPlug(t)
	handled(t, m, p, `{"hello":{"protocol":1,
		"values":[
			{"id":"speed","name":"Speed","group":" Flight ","example":"163 m/s"},
			{"id":"drive","name":"Drive","group":"Quantum travel","example":["Off","Ready",""]}],
		"actions":[
			{"id":"guns","name":"Operator mode: guns","group":"Ship","set":"Operator mode","choice":"Guns"},
			{"id":"next","name":"Operator mode: next","group":"Ship","set":"Operator mode","choice":"Next","relative":true},
			{"id":"eject","name":"Eject","group":"Danger zone","confirm":true,"warning":"You can lose your ship."}],
		"signals":[{"id":"gear_down","name":"Gear down","group":"Ship","example":"On"}]}}`)
	in := info(m, "lim")
	if want := []Named{
		{ID: "speed", Name: "Speed", Group: "Flight", Example: []string{"163 m/s"}},
		{ID: "drive", Name: "Drive", Group: "Quantum travel", Example: []string{"Off", "Ready"}},
	}; !reflect.DeepEqual(in.Values, want) {
		t.Errorf("values %+v, want %+v", in.Values, want)
	}
	if want := []Named{
		{ID: "guns", Name: "Operator mode: guns", Group: "Ship", Set: "Operator mode", Choice: "Guns"},
		{ID: "next", Name: "Operator mode: next", Group: "Ship", Set: "Operator mode", Choice: "Next", Relative: true},
		{ID: "eject", Name: "Eject", Group: "Danger zone", Confirm: true, Warning: "You can lose your ship."},
	}; !reflect.DeepEqual(in.Actions, want) {
		t.Errorf("actions %+v, want %+v", in.Actions, want)
	}
	if want := []Named{{ID: "gear_down", Name: "Gear down", Group: "Ship", Example: []string{"On"}}}; !reflect.DeepEqual(in.Signals, want) {
		t.Errorf("signals %+v, want %+v", in.Signals, want)
	}
	if got := problems(lg); len(got) != 0 {
		t.Errorf("logged %q", got)
	}
}

func TestWrongHelloFieldsAreLeftOut(t *testing.T) {
	long := strings.Repeat("x", 65)
	many := `["a"` + strings.Repeat(`,"a"`, maxExamples) + `]`
	for name, tt := range map[string]struct{ fields, log string }{
		"a group that is a number":       {`"group":5`, `"group" is not a text`},
		"a group that is too long":       {`"group":"` + long + `"`, `"group" is longer than 64 characters`},
		"an example that is a number":    {`"example":85`, `"example" is not a text or a list of texts`},
		"an example with a number in it": {`"example":["a",85]`, `"example" is not a text or a list of texts`},
		"an example that is too long":    {`"example":["a","` + long + `"]`, `"example" is longer than 64 characters`},
		"too many examples":              {`"example":` + many, `"example" has more than 20 texts`},
		"a set without a choice":         {`"set":"Lights"`, `"set" and "choice" go together`},
		"a choice without a set":         {`"choice":"On"`, `"set" and "choice" go together`},
		"a choice of the wrong type":     {`"set":"Lights","choice":true`, `"choice" is not a text`},
		"relative without a choice":      {`"relative":true`, `"relative" is for a choice of a set`},
		"relative that is a text":        {`"relative":"yes"`, `"relative" is not true or false`},
		"a warning that is too long":     {`"warning":"` + strings.Repeat("x", 201) + `"`, `"warning" is longer than 200 characters`},
		"a field nobody knows":           {`"colour":"red"`, `"colour" is not a field of an action`},
	} {
		t.Run(name, func(t *testing.T) {
			m, p, lg := helloPlug(t)
			handled(t, m, p, `{"hello":{"protocol":1,"actions":[{"id":"gear","name":"Gear",`+tt.fields+`},{"id":"lamp","name":"Lamp"}]}}`)
			if want, got := []Named{{ID: "gear", Name: "Gear"}, {ID: "lamp", Name: "Lamp"}}, info(m, "lim").Actions; !reflect.DeepEqual(got, want) {
				t.Errorf("actions %+v, want %+v", got, want)
			}
			if lg.count(tt.log) != 1 {
				t.Errorf("not one line with %q:\n%s", tt.log, lg)
			}
		})
	}
}

func TestAWrongFieldIsLoggedOnce(t *testing.T) {
	m, p, lg := helloPlug(t)
	var list []string
	for i := range 300 {
		list = append(list, fmt.Sprintf(`{"id":"a%d","name":"A","example":85}`, i))
	}
	handled(t, m, p, `{"hello":{"protocol":1,"actions":[`+strings.Join(list, ",")+`]}}`)
	if got := problems(lg); len(got) != 1 {
		t.Errorf("%d lines, want 1: %.500q", len(got), got)
	}
	if n := len(info(m, "lim").Actions); n != 300 {
		t.Errorf("%d actions, want 300", n)
	}
}

func TestFieldsOfAnotherList(t *testing.T) {
	m, p, lg := helloPlug(t)
	handled(t, m, p, `{"hello":{"protocol":1,"values":[{"id":"v","name":"V","confirm":true}],"signals":[{"id":"s","name":"S","set":"Lights","choice":"On"}]}}`)
	in := info(m, "lim")
	if want := []Named{{ID: "v", Name: "V"}}; !reflect.DeepEqual(in.Values, want) {
		t.Errorf("values %+v, want %+v", in.Values, want)
	}
	if want := []Named{{ID: "s", Name: "S"}}; !reflect.DeepEqual(in.Signals, want) {
		t.Errorf("signals %+v, want %+v", in.Signals, want)
	}
	if got := problems(lg); len(got) != 3 {
		t.Errorf("%d lines, want 3: %q", len(got), got)
	}
}

func TestWrongPartsOfAHelloLeaveTheRest(t *testing.T) {
	m, p, _ := helloPlug(t)
	handled(t, m, p, `{"hello":{"protocol":1,"values":"none","view":"often","mood":1,"actions":[5,{"id":7,"name":"Seven"},{"id":"gear","name":9},{"id":"lamp","name":"Lamp"}],"signals":null}}`)
	in := info(m, "lim")
	if want := []Named{{ID: "gear", Name: "gear"}, {ID: "lamp", Name: "Lamp"}}; !reflect.DeepEqual(in.Actions, want) {
		t.Errorf("actions %+v, want %+v", in.Actions, want)
	}
	if len(in.Values) != 0 || len(in.Signals) != 0 {
		t.Errorf("values %+v, signals %+v", in.Values, in.Signals)
	}
}

func TestSetsOfChoices(t *testing.T) {
	entry := func(id, group, set, choice string) string {
		return fmt.Sprintf(`{"id":%q,"name":%q,"group":%q,"set":%q,"choice":%q}`, id, "N "+id, group, set, choice)
	}
	m, p, lg := helloPlug(t)
	handled(t, m, p, `{"hello":{"protocol":1,"actions":[`+strings.Join([]string{
		entry("on", "Ship", "Lights", "On"),
		entry("on2", "Ship", "Lights", "On"),
		entry("off", "Ship", "Lights", "Off"),
		entry("alone", "Ship", "Doors", "Open"),
		entry("other", "Base", "Lights", "On"),
	}, ",")+`]}}`)
	got := map[string]string{}
	for _, a := range info(m, "lim").Actions {
		got[a.ID] = a.Set + "/" + a.Choice
	}
	if want := map[string]string{"on": "Lights/On", "on2": "/", "off": "Lights/Off", "alone": "/", "other": "/"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if n := lg.count(`"On" is already a choice of the set "Lights"`); n != 1 || len(problems(lg)) != 1 {
		t.Errorf("logged:\n%s", lg)
	}
}

func TestOrderOfTheMenu(t *testing.T) {
	m, p, _ := helloPlug(t)
	handled(t, m, p, `{"hello":{"protocol":1,"actions":[
		{"id":"a","name":"A","group":"Ship","set":"Lights","choice":"On"},
		{"id":"b","name":"B","group":"Flight"},
		{"id":"c","name":"C"},
		{"id":"d","name":"D","group":"Ship"},
		{"id":"e","name":"E","group":"Ship","set":"Lights","choice":"Off"},
		{"id":"f","name":"F"},
		{"id":"g","name":"G","group":"Flight"}]}}`)
	var got []string
	for _, a := range info(m, "lim").Actions {
		got = append(got, a.ID)
	}
	if want := []string{"c", "f", "a", "e", "d", "b", "g"}; !reflect.DeepEqual(got, want) {
		t.Errorf("order %v, want %v", got, want)
	}
}

func TestWhatCountsAsConfirm(t *testing.T) {
	for raw, want := range map[string]bool{
		`"confirm":true`: true, `"confirm":false`: false, `"confirm":"yes"`: true, `"confirm":"no"`: true,
		`"confirm":0`: true, `"confirm":null`: true, `"confirm":[]`: true, `"name":"x"`: false, `"Confirm":true`: true,
	} {
		m, p, _ := helloPlug(t)
		handled(t, m, p, `{"hello":{"protocol":1,"actions":[{"id":"eject",`+raw+`}]}}`)
		if got := info(m, "lim").Actions[0].Confirm; got != want {
			t.Errorf("%s: %v, want %v", raw, got, want)
		}
	}
	for _, raw := range []string{
		`"Confirm":true,"CONFIRM":false`, `"CONFIRM":false,"Confirm":true`, `"confirm":false,"Confirm":true`, `"Confirm":true,"confirm":false`,
		`"confirm":true,"confirm":false`, `"confirm":false,"confirm":null`, `"CONFIRM":"no","confirm":false,"Confirm":false`,
	} {
		for range 20 {
			m, p, _ := helloPlug(t)
			handled(t, m, p, `{"hello":{"protocol":1,"actions":[{"id":"eject",`+raw+`}]}}`)
			if !info(m, "lim").Actions[0].Confirm {
				t.Errorf("%s: harmless, want dangerous", raw)
				break
			}
		}
	}
	m, p, _ := helloPlug(t)
	handled(t, m, p, `{"hello":{"protocol":1,"actions":[{"id":"eject","name":"Eject"},{"id":"eject","name":"Again","confirm":true,"warning":"Gone."}]}}`)
	if want, got := []Named{{ID: "eject", Name: "Eject", Confirm: true, Warning: "Gone."}}, info(m, "lim").Actions; !reflect.DeepEqual(got, want) {
		t.Errorf("an id that comes twice: %+v, want %+v", got, want)
	}
}

func TestAFieldThatComesTwice(t *testing.T) {
	for raw, want := range map[string]string{
		`"name":"a","Name":"b"`: "a", `"Name":"b","name":"a"`: "a", `"Name":"a","NAME":"b"`: "a", `"NAME":"a","Name":"b"`: "a", `"name":"b","name":"a"`: "a",
	} {
		for range 20 {
			m, p, _ := helloPlug(t)
			handled(t, m, p, `{"hello":{"protocol":1,"actions":[{"id":"gear",`+raw+`}]}}`)
			if got := info(m, "lim").Actions[0].Name; got != want {
				t.Errorf("%s: %q, want %q", raw, got, want)
				break
			}
		}
	}
}

func TestAHelloHasALimit(t *testing.T) {
	m, p, lg := helloPlug(t)
	var list []string
	for i := range maxOffers + 50 {
		list = append(list, fmt.Sprintf(`{"id":"a%d"}`, i))
	}
	handled(t, m, p, `{"hello":{"protocol":1,"actions":[`+strings.Join(list, ",")+`]}}`)
	if n := len(info(m, "lim").Actions); n != maxOffers {
		t.Errorf("%d actions, want %d", n, maxOffers)
	}
	if n := lg.count("more than 1000 actions; the rest is left out"); n != 1 {
		t.Errorf("%d lines about it:\n%s", n, lg)
	}
}

func TestALaterHelloOffersMore(t *testing.T) {
	m, p, _ := helloPlug(t)
	told := 0
	m.o.OnChange = func() { told++ }
	handled(t, m, p, helloOfToday)
	handled(t, m, p, `{"value":{"id":"shields","text":"74"}}`)
	before := told
	handled(t, m, p, `{"hello":{"protocol":1,"values":[{"id":"shields","name":"Shields"},{"id":"speed","name":"Speed"}],"actions":[{"id":"gear","name":"Landing gear"},{"id":"eject","name":"Eject"}]}}`)
	in := info(m, "lim")
	if len(in.Values) != 2 || len(in.Actions) != 2 || in.Actions[1].Name != "Eject" {
		t.Errorf("after the second hello %+v", in)
	}
	if told != before+1 {
		t.Errorf("told %d times about the new offers, want once", told-before)
	}
	if p.values["shields"].Text != "74" {
		t.Error("the value it still offers is gone")
	}
}
