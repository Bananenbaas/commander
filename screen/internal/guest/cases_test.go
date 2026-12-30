// SPDX-License-Identifier: GPL-2.0-or-later

package guest

import (
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

var casesDir = filepath.Join("..", "..", "..", "crates", "wire", "cases")

type wireCase struct {
	Case  string           `json:"case"`
	From  string           `json:"from"`
	To    string           `json:"to"`
	Line  json.RawMessage  `json:"line"`
	Text  json.RawMessage  `json:"text"`
	Code  Code             `json:"code"`
	ID    Count            `json:"id"`
	Input json.RawMessage  `json:"input"`
	Out   []any            `json:"out"`
	End   string           `json:"end"`
	Ends  string           `json:"ends"`
	Fits  bool             `json:"fits"`
	Steps []map[string]any `json:"steps"`
}

func fileOfCases(t *testing.T, name string) string {
	t.Helper()
	text, err := os.ReadFile(filepath.Join(casesDir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

func casesOf(t *testing.T, name string) []wireCase {
	t.Helper()
	var out []wireCase
	for i, line := range strings.Split(strings.TrimSpace(fileOfCases(t, name)), "\n") {
		if i == 0 {
			if !strings.Contains(line, "SPDX-License-Identifier") {
				t.Fatalf("%s starts without its license", name)
			}
			continue
		}
		d := json.NewDecoder(strings.NewReader(line))
		d.UseNumber()
		d.DisallowUnknownFields()
		var c wireCase
		if err := d.Decode(&c); err != nil {
			t.Fatalf("%s, line %d: %v", name, i+1, err)
		}
		out = append(out, c)
	}
	if len(out) == 0 {
		t.Fatalf("%s has no cases", name)
	}
	return out
}

func piecesOf(t *testing.T, v any) []byte {
	t.Helper()
	switch v := v.(type) {
	case json.RawMessage:
		d := json.NewDecoder(strings.NewReader(string(v)))
		d.UseNumber()
		var pieces any
		if err := d.Decode(&pieces); err != nil {
			t.Fatal(err)
		}
		return piecesOf(t, pieces)
	case string:
		return []byte(v)
	case []any:
		var out []byte
		for _, piece := range v {
			out = append(out, piecesOf(t, piece)...)
		}
		return out
	case map[string]any:
		if text, ok := v["hex"].(string); ok {
			out, err := hex.DecodeString(text)
			if err != nil {
				t.Fatal(err)
			}
			return out
		}
		times, err := v["times"].(json.Number).Int64()
		if err != nil {
			t.Fatal(err)
		}
		return []byte(strings.Repeat(v["repeat"].(string), int(times)))
	}
	t.Fatalf("no piece of a text: %v", v)
	return nil
}

func sideOf(t *testing.T, name string) side {
	t.Helper()
	switch name {
	case "go":
		return fromGo
	case "rust":
		return fromRust
	}
	t.Fatalf("no side %q", name)
	return ""
}

func asJSON(t *testing.T, v any) []byte {
	t.Helper()
	text, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return text
}

func sameJSON(t *testing.T, a, b []byte) bool {
	t.Helper()
	values := make([]any, 2)
	for i, text := range [][]byte{a, b} {
		d := json.NewDecoder(strings.NewReader(string(text)))
		d.UseNumber()
		if err := d.Decode(&values[i]); err != nil {
			t.Fatalf("%s: %v", text, err)
		}
	}
	return reflect.DeepEqual(values[0], values[1])
}

func TestEveryFileOfCasesIsReadHere(t *testing.T) {
	list, err := os.ReadDir(casesDir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range list {
		names = append(names, f.Name())
	}
	want := []string{"good.jsonl", "keys.jsonl", "kinds.json", "odd.jsonl", "paper.jsonl", "reader.jsonl", "talk.jsonl", "wrong.jsonl"}
	if !slices.Equal(names, want) {
		t.Errorf("the cases are in %q, and the tests here read %q", names, want)
	}
}
