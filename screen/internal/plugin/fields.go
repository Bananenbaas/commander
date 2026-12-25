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

type field struct {
	name string
	raw  json.RawMessage
}

func readObject(body json.RawMessage) ([]field, error) {
	dec := json.NewDecoder(bytes.NewReader(body))
	switch start, err := dec.Token(); {
	case err != nil:
		return nil, err
	case start == nil:
		return nil, nil
	case start != json.Delim('{'):
		return nil, errNotObject
	}
	var out []field
	for dec.More() {
		name, err := dec.Token()
		if err != nil {
			return nil, err
		}
		var f field
		if err := dec.Decode(&f.raw); err != nil {
			return nil, err
		}
		f.name, _ = name.(string)
		out = append(out, f)
	}
	return out, nil
}

type fields map[string][]json.RawMessage

func readFields(body json.RawMessage) (fields, error) {
	list, err := readObject(body)
	if err != nil {
		return nil, err
	}
	out := fields{}
	for _, f := range slices.Backward(list) {
		if strings.ToLower(f.name) == f.name {
			out[f.name] = append(out[f.name], f.raw)
		}
	}
	for _, f := range list {
		if key := strings.ToLower(f.name); key != f.name {
			out[key] = append(out[key], f.raw)
		}
	}
	return out, nil
}

func (f fields) entries(key string) (list []json.RawMessage, err error) {
	for _, raw := range f[key] {
		var some []json.RawMessage
		if json.Unmarshal(raw, &some) != nil {
			err = errNotList
			continue
		}
		list = append(list, some...)
	}
	return list, err
}

func (f fields) confirms() bool {
	return slices.ContainsFunc(f["confirm"], func(raw json.RawMessage) bool { return !isFalse(raw) })
}

func isFalse(raw json.RawMessage) bool { return bytes.Equal(bytes.TrimSpace(raw), []byte("false")) }

func (f fields) given(key string) bool {
	return len(f[key]) > 0 && !bytes.Equal(bytes.TrimSpace(f[key][0]), []byte("null"))
}

func (f fields) into(key string, to any) error {
	if !f.given(key) {
		return nil
	}
	return json.Unmarshal(f[key][0], to)
}

var (
	errNotObject = errors.New("is not an object")
	errNotText   = errors.New("is not a text")
	errNotList   = errors.New("is not a list")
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
