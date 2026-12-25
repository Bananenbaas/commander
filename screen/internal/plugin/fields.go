// SPDX-License-Identifier: GPL-2.0-or-later

package plugin

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

type fields map[string]json.RawMessage

func readFields(body json.RawMessage) (fields, error) {
	out := fields{}
	dec := json.NewDecoder(bytes.NewReader(body))
	switch start, err := dec.Token(); {
	case err != nil:
		return nil, err
	case start == nil:
		return out, nil
	case start != json.Delim('{'):
		return nil, errNotObject
	}
	for dec.More() {
		name, err := dec.Token()
		if err != nil {
			return nil, err
		}
		var v json.RawMessage
		if err := dec.Decode(&v); err != nil {
			return nil, err
		}
		k, _ := name.(string)
		key := strings.ToLower(k)
		old, taken := out[key]
		if key == "confirm" && taken {
			if isFalse(old) {
				out[key] = v
			}
			continue
		}
		switch {
		case !taken:
			out[key] = v
		case key == "actions" && k == key:
			out[key] = bothLists(v, old)
		case key == "actions":
			out[key] = bothLists(old, v)
		case k == key:
			out[key] = v
		}
	}
	return out, nil
}

func bothLists(first, second json.RawMessage) json.RawMessage {
	var a, b []json.RawMessage
	if json.Unmarshal(first, &a) != nil {
		return second
	}
	if json.Unmarshal(second, &b) != nil || len(b) == 0 {
		return first
	}
	both, err := json.Marshal(append(a, b...))
	if err != nil {
		return first
	}
	return both
}

func isFalse(raw json.RawMessage) bool { return bytes.Equal(bytes.TrimSpace(raw), []byte("false")) }

func (f fields) given(key string) bool {
	raw, ok := f[key]
	return ok && !bytes.Equal(bytes.TrimSpace(raw), []byte("null"))
}

func (f fields) into(key string, to any) error {
	if !f.given(key) {
		return nil
	}
	return json.Unmarshal(f[key], to)
}

var (
	errNotObject = errors.New("is not an object")
	errNotText   = errors.New("is not a text")
)

type tooLong int

func (n tooLong) Error() string { return fmt.Sprintf("is longer than %d characters", int(n)) }

func shortEnough(s string, most int) (string, error) {
	s = cleanText(s, most+1)
	if utf8.RuneCountInString(s) > most {
		return "", tooLong(most)
	}
	return s, nil
}

type reader struct {
	m    *Manager
	p    *plug
	kind string
	id   string
	f    fields
}

func (r reader) skip(key, why string) {
	name := r.kind
	if r.id != "" {
		name += fmt.Sprintf(" %q", short(r.id))
	}
	r.m.logOnce(r.p, "field "+r.kind+" "+key+" "+why, fmt.Sprintf("%s: %q %s; the field is left out", name, short(key), why))
}

func (r reader) text(key string, most int) string {
	var s string
	if r.f.into(key, &s) != nil {
		r.skip(key, errNotText.Error())
		return ""
	}
	s, err := shortEnough(s, most)
	if err != nil {
		r.skip(key, err.Error())
	}
	return s
}

func (r reader) flag(key string) bool {
	on := false
	if r.f.into(key, &on) != nil {
		r.skip(key, "is not true or false")
		return false
	}
	return on
}

func (r reader) texts(key string, most, each int) []string {
	var list []string
	var one string
	if r.f.into(key, &one) == nil {
		list = []string{one}
	} else if r.f.into(key, &list) != nil {
		r.skip(key, "is not a text or a list of texts")
		return nil
	}
	if len(list) > most {
		r.skip(key, fmt.Sprintf("has more than %d texts", most))
		return nil
	}
	var out []string
	for _, s := range list {
		s, err := shortEnough(s, each)
		if err != nil {
			r.skip(key, err.Error())
			return nil
		}
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

func (r reader) onlyKnows(known ...string) {
	for key := range r.f {
		if !slices.Contains(known, key) {
			r.skip(key, "is not a field of "+withArticle(r.kind))
		}
	}
}

func withArticle(kind string) string {
	if strings.HasPrefix(kind, "a") {
		return "an " + kind
	}
	return "a " + kind
}
