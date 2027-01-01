// SPDX-License-Identifier: GPL-2.0-or-later

package guest

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"time"
	"unicode/utf8"
)

const maxDetail = 300

var errTooLong = errors.New("the message is longer than a line may be")

type (
	Nothing struct{}

	Hello struct {
		Protocol uint32   `json:"protocol"`
		Log      Level    `json:"log"`
		Families []string `json:"families"`
		Skip     []string `json:"skip,omitzero"`
	}
	Changed struct {
		Skip []string `json:"skip,omitzero"`
	}
	Stop struct {
		Why Why `json:"why"`
	}
	Wanted struct {
		Rev   Count        `json:"rev"`
		Parts []PartWanted `json:"parts"`
	}
	Picture struct {
		Index uint16 `json:"index"`
		Data  Bytes  `json:"data"`
	}
	Key struct {
		Control Control `json:"control"`
		Index   uint16  `json:"index"`
	}
	Piece struct {
		Name  string `json:"name"`
		Piece uint8  `json:"piece"`
		Of    uint8  `json:"of"`
		Data  Bytes  `json:"data"`
	}

	Welcome struct {
		Protocol uint32   `json:"protocol"`
		Version  string   `json:"version"`
		Families []string `json:"families"`
	}
	Alive struct {
		Units      uint64 `json:"units"`
		CriticalMS uint32 `json:"critical_ms"`
	}
	Saved struct {
		Outcome Outcome `json:"outcome"`
	}
	Down struct {
		Down bool `json:"down"`
	}

	Log struct {
		Level Level  `json:"level"`
		Text  string `json:"text"`
	}
	Health struct {
		Memory  Number `json:"memory"`
		Handles uint32 `json:"handles"`
		Threads uint32 `json:"threads"`
	}
	Fault struct {
		Thread Thread `json:"thread"`
		Detail string `json:"detail"`
	}
	Found struct {
		Key      string    `json:"key"`
		Family   string    `json:"family"`
		Maker    string    `json:"maker"`
		Name     string    `json:"name"`
		Kind     Kind      `json:"kind"`
		USB      string    `json:"usb"`
		Access   Access    `json:"access"`
		Software *Software `json:"software,omitzero"`
		Parts    []Part    `json:"parts"`
	}
	Software struct {
		Name  string `json:"name"`
		Stays bool   `json:"stays"`
	}
	Status struct {
		State    State     `json:"state"`
		Reasons  []Reason  `json:"reasons"`
		Rev      Count     `json:"rev,omitzero"`
		Firmware *string   `json:"firmware,omitzero"`
		Parts    []PartNow `json:"parts"`
	}
	Reason struct {
		Reason ReasonName `json:"reason"`
		Name   *string    `json:"name,omitzero"`
	}
	Press struct {
		Control Control `json:"control"`
		Index   uint16  `json:"index"`
		Down    bool    `json:"down"`
		At      Number  `json:"at"`
	}
	Progress struct {
		Rev  Count  `json:"rev"`
		Done uint32 `json:"done"`
		Of   uint32 `json:"of"`
	}
)

func (p Piece) check() error {
	if p.Piece == 0 || p.Piece > p.Of || p.Of > maxPieces {
		return fmt.Errorf("piece %d of %d, with %d at most", p.Piece, p.Of, maxPieces)
	}
	return nil
}

func (r Reason) check() error {
	if (r.Reason == ReasonMakerSoftware) != (r.Name != nil) {
		return fmt.Errorf("only %s has a name, and always", ReasonMakerSoftware)
	}
	return nil
}

type callRule struct {
	from   side
	about  about
	within time.Duration
	args   reflect.Type
	result reflect.Type
}

type eventRule struct {
	abouts []about
	data   reflect.Type
}

func order[Args, Result any](from side, of about, within time.Duration) callRule {
	return callRule{from, of, within, reflect.TypeFor[Args](), reflect.TypeFor[Result]()}
}

func report[Data any](abouts ...about) eventRule {
	return eventRule{abouts, reflect.TypeFor[Data]()}
}

var calls = map[callName]callRule{
	"hello":           order[Hello, Welcome](fromGo, aboutProgram, 15*time.Second),
	"ping":            order[Nothing, Alive](fromGo, aboutProgram, time.Second),
	"stop":            order[Stop, Nothing](fromGo, aboutProgram, time.Second),
	"sleep":           order[Nothing, Nothing](fromGo, aboutProgram, 1500*time.Millisecond),
	"wake":            order[Nothing, Nothing](fromGo, aboutProgram, 5*time.Second),
	"devices_changed": order[Changed, Nothing](fromGo, aboutProgram, 5*time.Second),
	"use":             order[Nothing, Nothing](fromGo, aboutUse, 2*time.Second),
	"release":         order[Nothing, Nothing](fromGo, aboutUse, 5*time.Second),
	"apply":           order[Wanted, Nothing](fromGo, aboutUse, 10*time.Second),
	"picture":         order[Picture, Nothing](fromGo, aboutUse, 2*time.Second),
	"save":            order[Wanted, Saved](fromGo, aboutUse, 180*time.Second),
	"down":            order[Key, Down](fromGo, aboutUse, 100*time.Millisecond),
	"read":            order[Nothing, Nothing](fromGo, aboutUse, 5*time.Second),
	"pause":           order[Nothing, Nothing](fromGo, aboutUse, 5*time.Second),
	"resume":          order[Nothing, Nothing](fromGo, aboutUse, 5*time.Second),
	"blob":            order[Piece, Nothing](fromGo, aboutUse, 2*time.Second),
	"keep":            order[Piece, Nothing](fromRust, aboutUse, 5*time.Second),
}

var events = map[eventName]eventRule{
	"log":      report[Log](aboutProgram),
	"health":   report[Health](aboutProgram),
	"fault":    report[Fault](aboutProgram, aboutUse),
	"found":    report[Found](aboutUnit),
	"gone":     report[Nothing](aboutUnit),
	"status":   report[Status](aboutUse),
	"press":    report[Press](aboutUse),
	"progress": report[Progress](aboutUse),
}

type Fail struct {
	Code   Code   `json:"code"`
	Detail string `json:"detail"`
}

func (f Fail) Error() string { return string(f.Code) + ": " + f.Detail }

func failure(code Code, detail string) Fail {
	cut := min(len(detail), maxDetail)
	for cut < len(detail) && !utf8.RuneStart(detail[cut]) {
		cut--
	}
	return Fail{code, detail[:cut]}
}

type message any

type call struct {
	id     Count
	name   callName
	of     Use
	within within
	args   any
}

type answer struct {
	id     Count
	result jsontext.Value
	fail   *Fail
}

type Event struct {
	Name eventName
	Use
	N    Count
	Data any
	Run  int
}

const (
	EventFound eventName = "found"
	EventGone  eventName = "gone"
)

type Place struct {
	Run  int
	Unit Unit
}

func (e Event) Place() Place { return Place{e.Run, e.Unit} }

type refused struct {
	id      Count
	fail    Fail
	isError bool
}

func (r *refused) Error() string { return r.fail.Error() }

type keys struct {
	ID     Count          `json:"id,omitzero"`
	Call   *callName      `json:"call,omitzero"`
	Event  *eventName     `json:"event,omitzero"`
	Unit   Unit           `json:"unit,omitzero"`
	Gen    Count          `json:"gen,omitzero"`
	Within within         `json:"within,omitzero"`
	N      Count          `json:"n,omitzero"`
	Args   jsontext.Value `json:"args,omitzero"`
	Data   jsontext.Value `json:"data,omitzero"`
	Result jsontext.Value `json:"result,omitzero"`
	Error  *Fail          `json:"error,omitzero"`
}

func read(text []byte, from side) (message, *refused) {
	if !utf8.Valid(text) {
		return nil, &refused{fail: failure(CodeBadArgs, "the line isn't UTF-8")}
	}
	if tooDeep(text) {
		return nil, &refused{fail: failure(CodeBadArgs, fmt.Sprintf("the line goes deeper than %d", maxDepth))}
	}
	var k keys
	err := decodeInto(text, &k)
	var m message
	if err == nil {
		m, err = k.message(from)
	}
	if err == nil {
		return m, nil
	}
	var f Fail
	if !errors.As(err, &f) {
		f = failure(CodeBadArgs, err.Error())
	}
	r := &refused{fail: f}
	if list, err := members(text); err == nil {
		r.id = callNumber(list)
		_, isCall := only(list, "call")
		r.isError = !isCall && slices.ContainsFunc(list, func(m member) bool { return m.name == "error" })
	}
	return nil, r
}

func callNumber(list []member) Count {
	id, hasID := only(list, "id")
	_, isCall := only(list, "call")
	var n Count
	if !hasID || !isCall || decodeInto(id, &n) != nil {
		return 0
	}
	return n
}

func (k keys) only(may ...string) error {
	v := reflect.ValueOf(k)
	for i := range v.NumField() {
		if name, _ := keyOf(v.Type().Field(i)); !v.Field(i).IsZero() && !slices.Contains(may, name) {
			return fmt.Errorf("%s doesn't belong here", name)
		}
	}
	return nil
}

func (k keys) message(from side) (message, error) {
	switch {
	case k.Call != nil && k.Event != nil:
		return nil, errors.New("a call and an event in one line")
	case k.Call != nil:
		return k.call(from)
	case k.Event != nil:
		return k.event(from)
	}
	return k.answer()
}

func (k keys) about() about {
	switch {
	case k.Unit == "" && k.Gen == 0:
		return aboutProgram
	case k.Unit != "" && k.Gen == 0:
		return aboutUnit
	case k.Unit != "":
		return aboutUse
	}
	return ""
}

func (k keys) call(from side) (message, error) {
	name := *k.Call
	rule, known := calls[name]
	if !known || rule.from != from {
		return nil, failure(CodeNotAllowed, fmt.Sprintf("no call %.40q", string(name)))
	}
	switch {
	case k.ID == 0:
		return nil, errors.New("id is missing")
	case k.Within == 0:
		return nil, errors.New("within is missing")
	case k.about() != rule.about:
		return nil, fmt.Errorf("%s has the wrong keys out of unit and gen", name)
	case k.Args == nil:
		return nil, errors.New("args is missing")
	}
	if err := k.only("call", "id", "unit", "gen", "within", "args"); err != nil {
		return nil, err
	}
	if name == "hello" {
		if other := otherProtocol(k.Args); other != nil {
			return nil, other
		}
	}
	args, err := decodeAs(rule.args, k.Args)
	if err != nil {
		return nil, fmt.Errorf("args: %w", err)
	}
	return call{k.ID, name, Use{k.Unit, k.Gen}, k.Within, args}, nil
}

func otherProtocol(args jsontext.Value) error {
	list, err := members(args)
	if err != nil {
		return nil
	}
	raw, _ := only(list, "protocol")
	var n uint32
	if raw == nil || decodeInto(raw, &n) != nil || n == protocol {
		return nil
	}
	return failure(CodeProtocol, fmt.Sprintf("protocol %d, and this is %d", n, protocol))
}

func (k keys) event(from side) (message, error) {
	name := *k.Event
	if from == fromGo {
		return nil, failure(CodeNotAllowed, "events come from Rust only")
	}
	rule, known := events[name]
	if !known {
		return nil, fmt.Errorf("no event %.40q", string(name))
	}
	if of := k.about(); !slices.Contains(rule.abouts, of) || (of == aboutProgram) != (k.N == 0) {
		return nil, fmt.Errorf("%s has the wrong keys out of unit, gen, and n", name)
	}
	if k.Data == nil {
		return nil, errors.New("data is missing")
	}
	if err := k.only("event", "unit", "gen", "n", "data"); err != nil {
		return nil, err
	}
	data, err := decodeAs(rule.data, k.Data)
	if err != nil {
		return nil, fmt.Errorf("data: %w", err)
	}
	return Event{Name: name, Use: Use{k.Unit, k.Gen}, N: k.N, Data: data}, nil
}

func (k keys) answer() (message, error) {
	switch {
	case k.Result != nil && k.Error != nil:
		return nil, errors.New("a result and an error in one line")
	case k.Result == nil && k.Error == nil:
		return nil, errors.New("no call, event, result, or error")
	case k.Result != nil && k.ID == 0:
		return nil, errors.New("id is missing")
	}
	return answer{k.ID, k.Result, k.Error}, k.only("id", "result", "error")
}

func decodeAs(t reflect.Type, raw jsontext.Value) (any, error) {
	v := reflect.New(t).Elem()
	if err := decode(raw, v); err != nil {
		return nil, err
	}
	return v.Interface(), nil
}

func (a answer) to(name callName) (any, error) {
	if a.fail != nil {
		return nil, *a.fail
	}
	got, err := decodeAs(calls[name].result, a.result)
	if err != nil {
		return nil, failure(CodeBadArgs, fmt.Sprintf("the answer to %s: %v", name, err))
	}
	return got, nil
}

func write(m message, from side) ([]byte, error) {
	var k keys
	var body any
	var into *jsontext.Value
	switch m := m.(type) {
	case call:
		k = keys{ID: m.id, Call: &m.name, Unit: m.of.Unit, Gen: m.of.Gen, Within: m.within}
		body, into = m.args, &k.Args
	case Event:
		k = keys{Event: &m.Name, Unit: m.Unit, Gen: m.Gen, N: m.N}
		body, into = m.Data, &k.Data
	case answer:
		k = keys{ID: m.id, Result: m.result, Error: m.fail}
	}
	if into != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		*into = raw
	}
	line, err := json.Marshal(k)
	if err != nil {
		return nil, err
	}
	if len(line) > maxLine {
		return nil, errTooLong
	}
	if _, wrong := read(line, from); wrong != nil {
		return nil, wrong
	}
	return append(line, '\n'), nil
}
