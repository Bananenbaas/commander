// SPDX-License-Identifier: GPL-2.0-or-later

package guest

import (
	"bytes"
	"encoding/base64"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strings"
)

const maxDepth = 100

type checked interface{ check() error }

type member struct {
	name  string
	value jsontext.Value
}

var (
	rawType   = reflect.TypeFor[jsontext.Value]()
	bytesType = reflect.TypeFor[Bytes]()
)

func decodeInto(text []byte, to any) error { return decode(text, reflect.ValueOf(to).Elem()) }

func decode(text jsontext.Value, to reflect.Value) error {
	t := to.Type()
	forms, isPart := formsOf[t]
	var err error
	switch {
	case t == rawType:
		to.SetBytes(text)
		return nil
	case isPart:
		return decodePart(text, to, forms)
	case t.Kind() == reflect.Pointer:
		to.Set(reflect.New(t.Elem()))
		return decode(text, to.Elem())
	case t == bytesType:
		err = decodeBytes(text, to)
	case t.Kind() == reflect.Slice:
		err = decodeList(text, to)
	case t.Kind() == reflect.Struct:
		err = decodeObject(text, to)
	case text.Kind() == jsontext.KindNull:
		err = errors.New("null is no value here")
	default:
		err = json.Unmarshal(text, to.Addr().Interface())
	}
	if err != nil {
		return err
	}
	if c, ok := to.Interface().(checked); ok {
		return c.check()
	}
	return nil
}

func decodeObject(text []byte, to reflect.Value) error {
	list, err := members(text)
	if err != nil {
		return err
	}
	t := to.Type()
	seen := map[string]bool{}
	for _, m := range list {
		i := fieldOf(t, m.name)
		if i < 0 {
			return fmt.Errorf("%.40q doesn't belong here", m.name)
		}
		if seen[m.name] {
			return fmt.Errorf("%q is there twice", m.name)
		}
		seen[m.name] = true
		if err := decode(m.value, to.Field(i)); err != nil {
			return fmt.Errorf("%s: %w", m.name, err)
		}
	}
	for i := range t.NumField() {
		if name, optional := keyOf(t.Field(i)); !optional && !seen[name] {
			return fmt.Errorf("%s is missing", name)
		}
	}
	return nil
}

func keyOf(f reflect.StructField) (name string, optional bool) {
	name, more, _ := strings.Cut(f.Tag.Get("json"), ",")
	return name, more == "omitzero"
}

func fieldOf(t reflect.Type, key string) int {
	for i := range t.NumField() {
		if name, _ := keyOf(t.Field(i)); name == key {
			return i
		}
	}
	return -1
}

func decodeList(text []byte, to reflect.Value) error {
	d := reader(text)
	if err := opens(d, jsontext.KindBeginArray, "a list"); err != nil {
		return err
	}
	list := reflect.MakeSlice(to.Type(), 0, 0)
	for d.PeekKind() != jsontext.KindEndArray {
		value, err := d.ReadValue()
		if err != nil {
			return err
		}
		one := reflect.New(to.Type().Elem()).Elem()
		if err := decode(bytes.Clone(value), one); err != nil {
			return err
		}
		list = reflect.Append(list, one)
	}
	to.Set(list)
	return ends(d)
}

func decodePart(text []byte, to reflect.Value, forms partForms) error {
	list, err := members(text)
	if err != nil {
		return err
	}
	raw, ok := only(list, "part")
	if !ok {
		return errors.New("a part has its name once")
	}
	var name PartName
	if err := decodeInto(raw, &name); err != nil {
		return err
	}
	form, err := forms.find(name)
	if err != nil {
		return err
	}
	one := reflect.New(form).Elem()
	if err := decode(text, one); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	to.Set(one)
	return nil
}

func decodeBytes(raw []byte, to reflect.Value) error {
	var text string
	if err := decodeInto(raw, &text); err != nil {
		return err
	}
	if strings.ContainsAny(text, "\r\n") {
		return errors.New("these bytes have a line end in them")
	}
	out, err := base64.StdEncoding.Strict().DecodeString(text)
	if err != nil {
		return err
	}
	if len(out) > maxPiece {
		return fmt.Errorf("%d bytes, and at most %d fit", len(out), maxPiece)
	}
	to.SetBytes(out)
	return nil
}

func reader(text []byte) *jsontext.Decoder {
	return jsontext.NewDecoder(bytes.NewReader(text), jsontext.AllowDuplicateNames(true), jsontext.AllowInvalidUTF8(true))
}

func opens(d *jsontext.Decoder, kind jsontext.Kind, what string) error {
	got, err := d.ReadToken()
	if err == nil && got.Kind() != kind {
		return fmt.Errorf("this isn't %s", what)
	}
	return err
}

func ends(d *jsontext.Decoder) error {
	if _, err := d.ReadToken(); err != nil {
		return err
	}
	if _, err := d.ReadToken(); err != io.EOF {
		return errors.New("there is more behind it")
	}
	return nil
}

func members(text []byte) ([]member, error) {
	d := reader(text)
	if err := opens(d, jsontext.KindBeginObject, "an object"); err != nil {
		return nil, err
	}
	var out []member
	for d.PeekKind() != jsontext.KindEndObject {
		name, err := d.ReadToken()
		if err != nil {
			return nil, err
		}
		m := member{name: name.String()}
		value, err := d.ReadValue()
		if err != nil {
			return nil, err
		}
		m.value = bytes.Clone(value)
		out = append(out, m)
	}
	return out, ends(d)
}

func only(list []member, name string) (value jsontext.Value, ok bool) {
	for _, m := range list {
		if m.name != name {
			continue
		}
		if ok {
			return nil, false
		}
		value, ok = m.value, true
	}
	return value, ok
}

func shallow(text []byte) []byte {
	if bytes.Count(text, []byte("["))+bytes.Count(text, []byte("{")) <= maxDepth {
		return text
	}
	out := make([]byte, 0, len(text))
	depth, inString, escaped := 0, false, false
	for _, b := range text {
		keep := depth <= maxDepth
		switch {
		case escaped:
			escaped = false
		case inString:
			escaped = b == '\\'
			inString = b != '"'
		case b == '"':
			inString = true
		case b == '[' || b == '{':
			depth++
			keep = depth <= maxDepth
			if depth == maxDepth+1 {
				out = append(out, '0')
			}
		case b == ']' || b == '}':
			depth--
		}
		if keep {
			out = append(out, b)
		}
	}
	return out
}
