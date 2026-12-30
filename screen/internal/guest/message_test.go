// SPDX-License-Identifier: GPL-2.0-or-later

package guest

import (
	"bytes"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestAGoodLineComesOutAsItWentIn(t *testing.T) {
	for _, c := range casesOf(t, "good.jsonl") {
		m, wrong := read(c.Line, sideOf(t, c.From))
		if wrong != nil {
			t.Errorf("%s: %v", c.Case, wrong)
			continue
		}
		line, err := write(m, sideOf(t, c.From))
		if err != nil {
			t.Errorf("%s: %v", c.Case, err)
			continue
		}
		if !bytes.HasSuffix(line, []byte("\n")) || bytes.Count(line, []byte("\n")) != 1 {
			t.Errorf("%s: %q isn't one line", c.Case, line)
		}
		if !sameJSON(t, line, c.Line) {
			t.Errorf("%s: %s, want %s", c.Case, line, c.Line)
		}
		if a, ok := m.(answer); ok && c.To != "" && a.fail == nil {
			if _, err := a.to(callName(c.To)); err != nil {
				t.Errorf("%s: %v", c.Case, err)
			}
		}
	}
}

func TestAWrongLineIsRefusedWithItsCodeAndItsNumber(t *testing.T) {
	for _, c := range casesOf(t, "wrong.jsonl") {
		text := piecesOf(t, c.Text)
		if len(text) > maxLine {
			t.Fatalf("%s: %d bytes", c.Case, len(text))
		}
		m, wrong := read(text, sideOf(t, c.From))
		if wrong == nil {
			t.Errorf("%s: read as %+v", c.Case, m)
			continue
		}
		if wrong.fail.Code != c.Code || wrong.id != c.ID {
			t.Errorf("%s: %s for call %d, want %s for %d (%s)", c.Case, wrong.fail.Code, wrong.id, c.Code, c.ID, wrong.fail.Detail)
		}
		if n := len(wrong.fail.Detail); n == 0 || n > maxDetail {
			t.Errorf("%s: a detail of %d bytes", c.Case, n)
		}
	}
}

func TestTheLinesOfTheOtherCasesAreReadAndWritten(t *testing.T) {
	for _, name := range []string{"keys.jsonl", "paper.jsonl", "talk.jsonl"} {
		n := 0
		for _, c := range casesOf(t, name) {
			for i, step := range c.Steps {
				for _, from := range []string{"go", "rust"} {
					if step[from] == nil {
						continue
					}
					text := asJSON(t, step[from])
					m, wrong := read(text, sideOf(t, from))
					if other := bytes.Contains(text, []byte(`"protocol":2`)); other {
						if wrong == nil || wrong.fail.Code != CodeProtocol {
							t.Errorf("%s, step %d: another protocol gives %v", c.Case, i, wrong)
						}
						continue
					}
					if wrong != nil {
						t.Errorf("%s, step %d: %v", c.Case, i, wrong)
						continue
					}
					line, err := write(m, sideOf(t, from))
					if err != nil || !sameJSON(t, line, text) {
						t.Errorf("%s, step %d: %s, %v, want %s", c.Case, i, line, err, text)
					}
					n++
				}
				if name == "talk.jsonl" && step["happens"] != nil {
					if known := []any{"plugged_in", "unplugged", "maker_software_starts", "maker_software_ends"}; !slices.Contains(known, step["happens"]) {
						t.Errorf("%s, step %d: nothing at the computer is called %v", c.Case, i, step["happens"])
					}
					continue
				}
				if step["go_text"] != nil {
					text := piecesOf(t, step["go_text"])
					if _, wrong := read(text, fromGo); wrong == nil {
						t.Errorf("%s, step %d: %.80s is read", c.Case, i, text)
					}
				}
			}
		}
		if n == 0 {
			t.Errorf("%s has no line", name)
		}
	}
}

func TestALineThatWasCutOrChangedAnywhereNeverCrashes(t *testing.T) {
	good := []byte(`{"id":9,"call":"apply","unit":"u3","gen":2,"within":1,"args":{"rev":7,"parts":[{"part":"lighting","zones":[{"id":"\u00e9","effect":"color","colors":["#ff8800"],"brightness":80}]}]}}`)
	if _, wrong := read(good, fromGo); wrong != nil {
		t.Fatal(wrong)
	}
	for end := range good {
		if m, wrong := read(good[:end], fromGo); wrong == nil {
			t.Errorf("cut at %d it is read as %+v", end, m)
		}
	}
	for at := range good {
		for _, b := range []byte{0, '"', '{', '[', '9', 0xff} {
			changed := bytes.Clone(good)
			changed[at] = b
			read(changed, fromGo)
		}
	}
}

func TestNullIsNeverTheSameAsAMissingKey(t *testing.T) {
	for _, text := range []string{
		`{"event":"status","unit":"u1","gen":1,"n":2,"data":{"state":"ready","reasons":[],"rev":null,"parts":[]}}`,
		`{"event":"status","unit":"u1","gen":1,"n":2,"data":{"state":"ready","reasons":null,"parts":[]}}`,
		`{"event":"status","unit":"u1","gen":1,"n":2,"data":{"state":null,"reasons":[],"parts":[]}}`,
		`{"event":"press","unit":"u1","gen":1,"n":2,"data":{"control":"key","index":null,"down":true,"at":1}}`,
		`{"event":"press","unit":"u1","gen":1,"n":2,"data":{"control":"key","index":1,"down":null,"at":1}}`,
		`{"event":"found","unit":"u1","n":1,"data":{"key":"a","family":"a","name":"a","kind":"mouse","usb":"1","access":"read","parts":[null]}}`,
		`{"event":"gone","unit":"u1","n":1,"data":null}`,
		`{"id":1,"result":{},"error":null}`,
		`null`,
	} {
		if m, wrong := read([]byte(text), fromRust); wrong == nil {
			t.Errorf("%s is read as %+v", text, m)
		}
	}
}

func TestBytesHaveOneForm(t *testing.T) {
	for data, good := range map[string]bool{
		"": true, "Zg==": true, "Zm8=": true, "Zm9v": true,
		"Zh==": false, "Zm9=": false, "Zg": false, "Zg==Zg==": false, `Zm9v\n`: false, `Zm\r9v`: false, "Zm-_": false,
	} {
		_, wrong := read([]byte(`{"id":7,"call":"picture","unit":"u1","gen":1,"within":1000,"args":{"index":1,"data":"`+data+`"}}`), fromGo)
		if (wrong == nil) != good {
			t.Errorf("%q: %v", data, wrong)
		}
	}
}

func TestAKeyThatIsMissingOrTwiceInAPartIsRefused(t *testing.T) {
	event := func(data string) string {
		return `{"event":"status","unit":"u1","gen":1,"n":2,"data":` + data + `}`
	}
	if _, wrong := read([]byte(event(`{"state":"ready","reasons":[],"parts":[{"part":"battery","percent":80,"charging":false}]}`)), fromRust); wrong != nil {
		t.Fatal(wrong)
	}
	for _, data := range []string{
		`{"state":"ready","reasons":[]}`,
		`{"reasons":[],"parts":[]}`,
		`{"state":"ready","state":"ready","reasons":[],"parts":[]}`,
		`{"state":"ready","\u0073tate":"ready","reasons":[],"parts":[]}`,
		`{"State":"ready","reasons":[],"parts":[]}`,
		`{"state":"ready","reasons":[],"parts":[{"part":"battery","percent":80}]}`,
		`{"state":"ready","reasons":[],"parts":[{"percent":80,"charging":false}]}`,
		`{"state":"ready","reasons":[],"parts":[{"part":"battery","part":"battery","percent":80,"charging":false}]}`,
		`{"state":"ready","reasons":[],"parts":[{"part":"battery","percent":101,"charging":false}]}`,
		`{"state":"ready","reasons":[{"reason":"firmware","name":"a"}],"parts":[]}`,
	} {
		if m, wrong := read([]byte(event(data)), fromRust); wrong == nil {
			t.Errorf("%s is read as %+v", data, m)
		}
	}
}

func TestAnAnswerWithAnotherResultDoesNotFit(t *testing.T) {
	for text, fits := range map[string]bool{
		`{"id":1,"result":{"units":3,"critical_ms":0}}`:          true,
		`{"id":1,"result":{"units":3,"critical_ms":0,"more":1}}`: false,
		`{"id":1,"result":{"units":3}}`:                          false,
		`{"id":1,"result":{}}`:                                   false,
		`{"id":1,"result":[3,0]}`:                                false,
	} {
		m, wrong := read([]byte(text), fromRust)
		if wrong != nil {
			t.Fatal(wrong)
		}
		got, err := m.(answer).to("ping")
		if (err == nil) != fits {
			t.Errorf("%s: %v, %v", text, got, err)
		}
		if fits && got != (Alive{Units: 3}) {
			t.Errorf("%s: %+v", text, got)
		}
	}
}

func TestWhatTheOtherSideWouldRefuseIsNotWritten(t *testing.T) {
	ping := call{id: 1, name: "ping", within: 1000, args: Nothing{}}
	of := Use{Unit: "u3", Gen: 2}
	good := []message{ping, call{id: 1, name: "use", of: of, within: 1000, args: Nothing{}}}
	for _, m := range good {
		if _, err := write(m, fromGo); err != nil {
			t.Errorf("%+v: %v", m, err)
		}
	}
	about, late, small, keep := ping, ping, ping, ping
	about.of = of
	late.within = maxWithin + 1
	small.id = 0
	keep.name = "keep"
	for _, m := range []message{
		about, late, small, keep,
		call{id: 1, name: "use", within: 1000, args: Nothing{}},
		call{id: 1, name: "stop", within: 1000, args: Stop{Why: "tired"}},
		call{id: 1, name: "ping", within: 1000},
		call{id: 1, name: "apply", of: of, within: 1000, args: Wanted{Rev: 1, Parts: []PartWanted{ScreenWanted{Brightness: 5}}}},
		call{id: 1, name: "picture", of: of, within: 1000, args: Picture{Data: make(Bytes, maxPiece+1)}},
		Event{Name: "log", Data: Log{Level: LevelInfo}},
	} {
		if line, err := write(m, fromGo); err == nil {
			t.Errorf("written: %s", line)
		}
	}
}

func TestAListWithNothingInItIsWrittenAsAList(t *testing.T) {
	line, err := write(call{id: 1, name: "apply", of: Use{Unit: "u3", Gen: 2}, within: 1000, args: Wanted{Rev: 1}}, fromGo)
	if err != nil || !strings.Contains(string(line), `"parts":[]`) {
		t.Errorf("%s, %v", line, err)
	}
}

func TestTheLongestMessageIsWrittenAndALongerOneIsNot(t *testing.T) {
	log := func(n int) message {
		return Event{Name: "log", Data: Log{Level: LevelInfo, Text: strings.Repeat("a", n)}}
	}
	empty, err := write(log(0), fromRust)
	if err != nil {
		t.Fatal(err)
	}
	most := maxLine - (len(empty) - 1)
	line, err := write(log(most), fromRust)
	if err != nil || len(line) != maxLine+1 {
		t.Errorf("%d bytes, %v", len(line), err)
	}
	if _, err := write(log(most+1), fromRust); err == nil {
		t.Error("a longer one is written")
	}
}

func TestALongDetailIsCutBetweenTwoLetters(t *testing.T) {
	f := failure(CodeFailed, "a"+strings.Repeat("\u00e9", 1000))
	if len(f.Detail) > maxDetail || len(f.Detail) < maxDetail-1 || !utf8.ValidString(f.Detail) {
		t.Errorf("%d bytes: %q", len(f.Detail), f.Detail)
	}
}

func TestALineAboutAnErrorIsKnownAsOne(t *testing.T) {
	for text, want := range map[string]bool{
		`{"id":7,"error":"nope"}`:                        true,
		`{"id":7,"error":{"code":"tired","detail":""}}`:  true,
		`{"id":7,"call":"keep","error":{},"more":[[[]]}`: false,
		`not json`: false,
		`{"id":7,"call":"boom","within":1,"args":{}}`: false,
	} {
		_, wrong := read([]byte(text), fromRust)
		if wrong == nil || wrong.isError != want {
			t.Errorf("%s: %+v, want %v", text, wrong, want)
		}
	}
}
