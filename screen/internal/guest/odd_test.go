// SPDX-License-Identifier: GPL-2.0-or-later

package guest

import (
	"bytes"
	"encoding/json"
	"encoding/json/jsontext"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const oddEnv = "COMMANDER_ODD_CASES"

type node struct {
	key   string
	kind  jsontext.Kind
	raw   string
	under []*node
}

type oddCase struct {
	Case       string   `json:"case"`
	From       string   `json:"from"`
	To         string   `json:"to,omitempty"`
	Text       []string `json:"text"`
	Code       Code     `json:"code,omitempty"`
	ID         Count    `json:"id,omitempty"`
	Unanswered bool     `json:"unanswered,omitempty"`
	Misfit     bool     `json:"misfit,omitempty"`
}

func treeOf(t *testing.T, d *jsontext.Decoder) *node {
	t.Helper()
	n := &node{kind: d.PeekKind()}
	end := map[jsontext.Kind]jsontext.Kind{'{': '}', '[': ']'}[n.kind]
	if end == 0 {
		raw, err := d.ReadValue()
		if err != nil {
			t.Fatal(err)
		}
		n.raw = string(raw)
		return n
	}
	d.ReadToken()
	for d.PeekKind() != end {
		key := ""
		if n.kind == '{' {
			raw, err := d.ReadValue()
			if err != nil {
				t.Fatal(err)
			}
			key = string(raw)
		}
		one := treeOf(t, d)
		one.key = key
		n.under = append(n.under, one)
	}
	d.ReadToken()
	return n
}

func (n *node) text(space string) string {
	var parts []string
	for _, one := range n.under {
		text := one.text(space)
		if one.key != "" {
			text = one.key + space + ":" + space + text
		}
		parts = append(parts, text)
	}
	inside := space + strings.Join(parts, space+","+space) + space
	switch n.kind {
	case '{':
		return "{" + inside + "}"
	case '[':
		return "[" + inside + "]"
	}
	return n.raw
}

type change struct{ name, text string }

func each(name, text string) change { return change{name, text} }

var once = []string{
	"with a space", "with half a letter", "with an escape", "with a zero byte", "with a real tab",
	"with a point", "with an exponent", "0 with a sign", "with a zero first", "with a plus", "2 to the power 64",
	"twice, once with an escape", "a key with an escape", "an empty key more", "half a letter as a key", "an empty text", "an empty object",
}

func otherValues(n *node) []change {
	was := n.text("")
	all := []change{
		{"null", "null"}, {"true", "true"}, {"a list of it", "[" + was + "]"}, {"an object of it", `{"a":` + was + `}`},
		{"an empty list", "[]"}, {"an empty object", "{}"}, {"an empty text", `""`}, {"0", "0"}, {"1", "1"},
	}
	switch n.kind {
	case '"':
		inner := was[1 : len(was)-1]
		all = append(all,
			each("a name for null", "{"+was+":null}"), each("in capitals", `"`+strings.ToUpper(inner)+`"`),
			each("with a space", `"`+inner+` "`), each("with half a letter", `"`+inner+`\ud800"`),
			each("with an escape", fmt.Sprintf(`"\u%04x%s"`, inner[0], inner[1:])), each("with a zero byte", `"`+inner+`\u0000"`),
			each("with a real tab", `"`+inner+"\t\""))
	case '0':
		all = append(all,
			each("as text", `"`+was+`"`), each("with a point", was+".0"), each("with an exponent", was+"e0"),
			each("below 0", "-1"), each("0 with a sign", "-0"), each("with a zero first", "0"+was), each("with a plus", "+"+was),
			each("256", "256"), each("65536", "65536"), each("4294967296", "4294967296"),
			each("2 to the power 53", "9007199254740992"), each("2 to the power 64", "18446744073709551616"))
	}
	return all
}

func oddLines(root *node, add func(where, what, text string)) {
	var visit func(where string, n *node)
	visit = func(where string, n *node) {
		for i := 0; i < len(n.under); i++ {
			one := n.under[i]
			at := where
			if one.key != "" {
				at = strings.Trim(one.key, `"`)
			}
			visit(at, one)
			if one.key == "" && i > 0 {
				continue
			}
			was := *one
			say := func(what string) { add(at, what, root.text("")) }
			for _, c := range otherValues(&was) {
				*one = node{key: was.key, raw: c.text}
				say(c.name)
			}
			*one = was
			before := n.under
			without := append(append([]*node{}, before[:i]...), before[i+1:]...)
			n.under = without
			say("missing")
			if one.key != "" {
				inner := was.key[1 : len(was.key)-1]
				n.under = append(append([]*node{}, before...), &was)
				say("twice")
				again := was
				again.key = fmt.Sprintf(`"\u%04x%s"`, inner[0], inner[1:])
				n.under = append(append([]*node{}, before...), &again)
				say("twice, once with an escape")
				n.under = append(append([]*node{}, without...), &again)
				say("a key with an escape")
				again.key = `"` + strings.ToUpper(inner[:1]) + inner[1:] + `"`
				n.under = append(append([]*node{}, without...), &again)
				say("a key in capitals")
			}
			n.under = before
		}
		if n.kind == '{' {
			before := n.under
			for _, c := range []change{{"one key more", `"more"`}, {"an empty key more", `""`}, {"half a letter as a key", `"\ud800"`}} {
				n.under = append(append([]*node{}, before...), &node{key: c.text, raw: "1"})
				add(where, c.name, root.text(""))
			}
			n.under = before
		}
	}
	visit("the line", root)
	line := root.text("")
	for _, c := range []change{
		{"spaces everywhere", root.text(" ")}, {"tabs everywhere", root.text("\t")}, {"line ends of old Macs inside", root.text("\r")},
		{"a form feed inside", root.text("\f")}, {"spaces around it", "  " + line + " \t"}, {"a no-break space first", "\u00a0" + line},
		{"a form feed first", "\f" + line}, {"a mark of the order of bytes first", "\ufeff" + line}, {"a comma behind it", line + ","},
		{"a second one behind it", line + line}, {"half of it", line[:len(line)/2]}, {"in a list", "[" + line + "]"},
		{"a comma too many", line[:len(line)-1] + ",}"},
	} {
		add("the line", c.name, c.text)
	}
}

func judged(t *testing.T, c oddCase) oddCase {
	t.Helper()
	m, wrong := read([]byte(c.Text[0]), sideOf(t, c.From))
	if wrong != nil {
		c.Code, c.ID, c.Unanswered = wrong.fail.Code, wrong.id, wrong.isError
		return c
	}
	if a, ok := m.(answer); ok && a.fail == nil && c.To != "" {
		_, err := a.to(callName(c.To))
		c.Misfit = err != nil
	}
	return c
}

func oddCases(t *testing.T, all bool) []oddCase {
	t.Helper()
	best := map[string]oddCase{}
	var order []string
	keep := func(id string, c oddCase) {
		old, there := best[id]
		if !there {
			order = append(order, id)
		}
		if !there || len(c.Text[0]) < len(old.Text[0]) {
			best[id] = c
		}
	}
	for i, good := range casesOf(t, "good.jsonl") {
		root := treeOf(t, jsontext.NewDecoder(bytes.NewReader(good.Line)))
		oddLines(root, func(where, what, text string) {
			id := where + ": " + what
			if slices.Contains(once, what) {
				id = "anything: " + what
			}
			if all {
				id = fmt.Sprintf("%d %s: %s", i, where, what)
			}
			if len(text) <= maxLine && !strings.Contains(text, "\n") {
				keep(id, oddCase{Case: id, From: good.From, To: good.To, Text: []string{text}})
			}
		})
	}
	nested := func(depth int) string {
		return `{"id":1,"result":` + strings.Repeat("[", depth-1) + strings.Repeat("]", depth-1) + `}`
	}
	keep("as deep as it may be", oddCase{Case: "as deep as it may be", From: "rust", To: "ping", Text: []string{nested(maxDepth)}})
	keep("one deeper", oddCase{Case: "one deeper", From: "rust", To: "ping", Text: []string{nested(maxDepth + 1)}})
	brackets := `{"event":"log","data":{"level":"info","text":"` + strings.Repeat(`\"[{`, maxDepth) + `"}}`
	keep("brackets in a text", oddCase{Case: "brackets in a text", From: "rust", Text: []string{brackets}})
	var out []oddCase
	for _, id := range order {
		out = append(out, judged(t, best[id]))
	}
	return out
}

func TestTheOddCasesFollowFromTheGoodOnes(t *testing.T) {
	mode := os.Getenv(oddEnv)
	text := bytes.NewBufferString("{\"license\":\"SPDX-License-Identifier: GPL-2.0-or-later\"}\r\n")
	for _, c := range oddCases(t, mode == "all") {
		line := &bytes.Buffer{}
		e := json.NewEncoder(line)
		e.SetEscapeHTML(false)
		if err := e.Encode(c); err != nil {
			t.Fatal(err)
		}
		text.Write(bytes.TrimSpace(line.Bytes()))
		text.WriteString("\r\n")
	}
	if mode != "" {
		if err := os.WriteFile(filepath.Join(casesDir, "odd.jsonl"), text.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
		return
	}
	plain := strings.ReplaceAll(text.String(), "\r\n", "\n")
	if file := strings.ReplaceAll(fileOfCases(t, "odd.jsonl"), "\r\n", "\n"); file != plain {
		was, is := strings.Split(file, "\n"), strings.Split(plain, "\n")
		for i := range min(len(was), len(is)) {
			if was[i] != is[i] {
				t.Fatalf("line %d of odd.jsonl is\n%s\nand it should be\n%s\nwith %s=1 this test writes the file", i+1, was[i], is[i], oddEnv)
			}
		}
		t.Fatalf("odd.jsonl has %d lines, and it should have %d", len(was), len(is))
	}
}
